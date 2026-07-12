package classify

import (
	"go/ast"
	"go/token"
	"go/types"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/lautaromei/testscore/internal/model"
)

// TestModel is the layer-1 analyzer that builds the per-package IR consumed by
// every detector. It re-uses the four classifiers through Requires: assertsink
// (which asserts are sinks), sut (what belongs to the code under test),
// capability (I/O reachability) and double (which types are test doubles).
//
// Its result is a *model.PkgModel for a test package, or a nil *model.PkgModel
// for any package that is not a test package (SUT is nil).
var TestModel = &analysis.Analyzer{
	Name:       "testmodel",
	Doc:        "builds the per-package TestModel IR from the layer-1 classifiers",
	Run:        runTestModel,
	Requires:   []*analysis.Analyzer{AssertSink, SUT, Capability, Double},
	ResultType: reflect.TypeOf((*model.PkgModel)(nil)),
}

func runTestModel(pass *analysis.Pass) (any, error) {
	sut := pass.ResultOf[SUT].(*SUTInfo)
	if sut.SUTPkg == nil {
		return (*model.PkgModel)(nil), nil
	}
	tc := &tmContext{
		pass:       pass,
		sut:        sut.SUTPkg,
		sinks:      pass.ResultOf[AssertSink].(map[*types.Func]SinkProfile),
		caps:       pass.ResultOf[Capability].(map[*types.Func]CapSet),
		doubles:    pass.ResultOf[Double].(map[*types.TypeName]bool),
		modulePath: modulePathOf(pass),
		localFuncs: map[*types.Func]*ast.FuncDecl{},
	}
	for _, file := range pass.Files {
		for _, decl := range file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			if fn, ok := pass.TypesInfo.Defs[fd.Name].(*types.Func); ok && fn != nil {
				tc.localFuncs[fn] = fd
			}
		}
	}

	var tests []model.TestFunc
	for _, file := range pass.Files {
		if !isTestFile(pass, file) {
			continue
		}
		for _, decl := range file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Recv != nil || fd.Body == nil || !tc.isTestFuncDecl(fd) {
				continue
			}
			tests = append(tests, tc.buildTestFuncs(fd)...)
		}
	}
	sort.Slice(tests, func(i, j int) bool { return tests[i].Name < tests[j].Name })

	return &model.PkgModel{
		PkgPath:  pass.Pkg.Path(),
		SUT:      sut.SUTPkg.Path(),
		WhiteBox: sut.WhiteBox,
		Tests:    tests,
	}, nil
}

type tmContext struct {
	pass       *analysis.Pass
	sut        *types.Package
	sinks      map[*types.Func]SinkProfile
	caps       map[*types.Func]CapSet
	doubles    map[*types.TypeName]bool
	modulePath string
	localFuncs map[*types.Func]*ast.FuncDecl
}

// sinkProfile resolves the sink profile of a function: the local classification
// first, then the Fact exported by the function's own package. The testing
// package itself is never a sink: its root methods are matched directly and
// the rest (t.Run, t.Cleanup, ...) is harness plumbing.
func (tc *tmContext) sinkProfile(fn *types.Func) (SinkProfile, bool) {
	if isTestingInfra(fn) {
		return SinkProfile{}, false
	}
	if p, ok := tc.sinks[fn]; ok {
		return p, true
	}
	var fact IsAssertSink
	if tc.pass.ImportObjectFact(fn, &fact) {
		return fact.Profile, true
	}
	return SinkProfile{}, false
}

func modulePathOf(pass *analysis.Pass) string {
	if pass.Module != nil {
		return pass.Module.Path
	}
	return ""
}

// isTestFuncDecl reports whether fd is a runnable test: a TestXxx function whose
// first parameter is a *testing.T. This excludes TestMain (which takes *testing.M).
func (tc *tmContext) isTestFuncDecl(fd *ast.FuncDecl) bool {
	if !isTestName(fd.Name.Name) {
		return false
	}
	fn, ok := tc.pass.TypesInfo.Defs[fd.Name].(*types.Func)
	if !ok || fn == nil {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Params().Len() < 1 {
		return false
	}
	return isTestingHandleType(sig.Params().At(0).Type())
}

// buildTestFuncs expands a test function into one TestFunc per runnable scope: a
// leaf test with no subtests yields one entry named TestXxx; a test with subtests
// yields one entry per top-level subtest named TestXxx/subname, each analyzed over
// the shared setup plus its own closure body.
func (tc *tmContext) buildTestFuncs(fd *ast.FuncDecl) []model.TestFunc {
	subs, litSet := tc.collectSubtests(fd.Body)
	if len(subs) == 0 {
		return []model.TestFunc{tc.buildOne(fd, fd.Name.Name, fd.Name.Pos(), nil, litSet)}
	}
	var out []model.TestFunc
	for _, s := range subs {
		name := fd.Name.Name + "/" + s.name
		out = append(out, tc.buildOne(fd, name, s.call.Pos(), s.lit, litSet))
	}
	return out
}

type subtest struct {
	call *ast.CallExpr
	lit  *ast.FuncLit
	name string
}

// collectSubtests finds the top-level subtest calls in a test body. A subtest is
// any call taking both a string argument (the name) and a func(*testing.T) literal
// (the body) — this matches t.Run and any library's equivalent (e.g. testigo.Run)
// without naming one. litSet holds every such closure so region walks can skip the
// sibling subtests of the one being analyzed.
func (tc *tmContext) collectSubtests(body *ast.BlockStmt) (subs []subtest, litSet map[*ast.FuncLit]bool) {
	litSet = map[*ast.FuncLit]bool{}
	var all []subtest
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if lit, name, ok := tc.subtestArgs(call); ok {
			all = append(all, subtest{call, lit, name})
			litSet[lit] = true
		}
		return true
	})
	// Keep only top-level subtests: those whose call is not nested inside another
	// subtest's closure body.
	for _, s := range all {
		if !nestedInAny(s, all) {
			subs = append(subs, s)
		}
	}
	return subs, litSet
}

func nestedInAny(s subtest, all []subtest) bool {
	for _, o := range all {
		if o.lit == s.lit {
			continue
		}
		if o.lit.Body.Pos() < s.call.Pos() && s.call.Pos() < o.lit.Body.End() {
			return true
		}
	}
	return false
}

func (tc *tmContext) subtestArgs(call *ast.CallExpr) (lit *ast.FuncLit, name string, ok bool) {
	for _, a := range call.Args {
		l, isLit := a.(*ast.FuncLit)
		if isLit && tc.isSubtestFuncLit(l) {
			lit = l
			break
		}
	}
	if lit == nil {
		return nil, "", false
	}
	name = "<dynamic>"
	for _, a := range call.Args {
		if a == ast.Expr(lit) {
			continue
		}
		t := tc.pass.TypesInfo.TypeOf(a)
		if t == nil || !isStringType(t) {
			continue
		}
		if bl, ok := a.(*ast.BasicLit); ok && bl.Kind == token.STRING {
			if s, err := strconv.Unquote(bl.Value); err == nil {
				name = s
			}
		}
		break
	}
	return lit, name, true
}

func (tc *tmContext) isSubtestFuncLit(l *ast.FuncLit) bool {
	sig, ok := tc.pass.TypesInfo.TypeOf(l).(*types.Signature)
	if !ok || sig.Params().Len() < 1 {
		return false
	}
	return isTestingHandleType(sig.Params().At(0).Type())
}

// buildOne assembles a single TestFunc over a region: for a leaf test (targetLit
// nil) the region is the whole body; for a subtest it is the enclosing body with
// sibling subtest closures skipped but the target closure included.
func (tc *tmContext) buildOne(fd *ast.FuncDecl, name string, linePos token.Pos, targetLit *ast.FuncLit, litSet map[*ast.FuncLit]bool) model.TestFunc {
	assigns := tc.collectAssigns(fd.Body, targetLit, litSet)

	var sutCalls []model.SUTCall
	var asserts []model.Assert
	var deepEqualLines []int
	mockExpectations := 0
	mockLogicBlocks := 0
	var mockLogicPos []token.Pos
	var caps CapSet
	doubleSet := map[*types.TypeName]bool{}
	realPkgs := map[string]bool{}
	httpEntry := false
	skipKind := ""

	recordDouble := func(e ast.Expr) {
		if t := tc.pass.TypesInfo.TypeOf(e); t != nil {
			if tn, spy, ok := tc.doubleType(t); ok {
				doubleSet[tn] = spy
			}
		}
	}
	guards := tc.collectGuards(fd.Body, targetLit, litSet)
	tc.walkRegion(fd.Body, targetLit, litSet, func(n ast.Node) {
		switch x := n.(type) {
		case *ast.IfStmt:
			// A testing.TB Skip call (or a call to a helper that skips
			// unconditionally) guarded by this if: classify by the condition.
			skipKind = worstSkipKind(skipKind, tc.ifSkipKind(x, targetLit, litSet))
		case *ast.CallExpr:
			if _, _, isSub := tc.subtestArgs(x); isSub {
				return // a subtest runner is structure, not an assertion or SUT call
			}
			if isReflectDeepEqualCall(tc.pass.TypesInfo, x) {
				deepEqualLines = append(deepEqualLines, tc.line(x.Pos()))
			}
			if tc.isMockExpectationChain(x) {
				mockExpectations++
			}
			if tc.isMockLogicBlock(x) {
				mockLogicBlocks++
				mockLogicPos = append(mockLogicPos, x.Pos())
			}
			if IsSUTCall(tc.pass.TypesInfo, x, tc.sut) {
				sutCalls = append(sutCalls, model.SUTCall{Line: tc.line(x.Pos()), Func: calleeName(x)})
				tc.collectRealImplPkgs(x, realPkgs)
			}
			if tc.isServeHTTPCall(x) {
				httpEntry = true // entry through the module's HTTP adapter
			}
			// A helper that skips under its own internal condition contributes
			// its skip class wherever it is called (guarded or not).
			if callee := calleeFunc(tc.pass.TypesInfo, x); callee != nil {
				if p, ok := tc.sinkProfile(callee); ok {
					skipKind = worstSkipKind(skipKind, profileSkipKind(p))
				}
			}
			if tc.isAssertCall(x) {
				// An assert sink's own I/O (e.g. an assert library reading the
				// test source to render a failure message) is assertion
				// infrastructure, not a capability the test exercises. Skip it,
				// the same way capability skips the stdlib testing package.
				origin := tc.assertOrigin(x, assigns)
				if isRootFailureCall(tc.pass.TypesInfo, x) {
					// A root failure call verifies whatever its guard compared;
					// its arguments merely render the message. Classify from
					// the dominating condition when there is one, so an
					// err.Error() used only for reporting is not read as an
					// error-string assertion.
					if cond := innermostGuard(guards, x.Pos()); cond != nil {
						origin = tc.assertOrigin(&ast.CallExpr{Args: []ast.Expr{cond}}, assigns)
					}
				}
				asserts = append(asserts, model.Assert{Line: tc.line(x.Pos()), Origin: origin, Pos: x.Pos()})
			} else {
				// Capabilities are only attributed through non-assert calls. A
				// helper that can fail the test keeps its I/O to itself: runner
				// helpers routinely hold statically-reachable-but-mode-gated
				// infrastructure (crypto/tls's openssl write mode), and
				// attributing it would classify every replay-driven test as
				// infrastructure-bound. The cost is under-attribution when a
				// fail-capable helper is the only place infrastructure is
				// created; that limitation is documented in the calibration.
				caps |= tc.callCaps(x)
			}
			recordDouble(x) // a constructor whose result is a double, even inline
		case *ast.CompositeLit:
			recordDouble(x) // a double built inline as a struct literal
		case *ast.Ident:
			if _, ok := tc.pass.TypesInfo.ObjectOf(x).(*types.Var); ok {
				recordDouble(x)
			}
		}
	})

	tf := model.TestFunc{
		Name:             name,
		Pos:              linePos,
		File:             tc.pass.Fset.Position(linePos).Filename,
		Line:             tc.line(linePos),
		Caps:             nonNilStrings(caps.Names()),
		Size:             sizeOf(caps),
		Scope:            scopeOf(len(realPkgs), httpEntry, caps),
		CondSkip:         skipKind != "",
		SkipKind:         skipKind,
		SUTCalls:         sutCalls,
		Asserts:          asserts,
		Doubles:          doublesSlice(doubleSet),
		DeepEqualLines:   deepEqualLines,
		MockExpectations: mockExpectations,
		MockLogicBlocks:  mockLogicBlocks,
		MockLogicPos:     mockLogicPos,
	}
	if tf.SUTCalls == nil {
		tf.SUTCalls = []model.SUTCall{}
	}
	if tf.Asserts == nil {
		tf.Asserts = []model.Assert{}
	}
	if tf.DeepEqualLines == nil {
		tf.DeepEqualLines = []int{}
	}
	sort.Ints(tf.DeepEqualLines)
	tf.SetupLOC = tc.setupLOC(testBody(fd, targetLit), sutCalls)

	sort.Slice(tf.SUTCalls, func(i, j int) bool {
		if tf.SUTCalls[i].Line != tf.SUTCalls[j].Line {
			return tf.SUTCalls[i].Line < tf.SUTCalls[j].Line
		}
		return tf.SUTCalls[i].Func < tf.SUTCalls[j].Func
	})
	sort.Slice(tf.Asserts, func(i, j int) bool {
		if tf.Asserts[i].Line != tf.Asserts[j].Line {
			return tf.Asserts[i].Line < tf.Asserts[j].Line
		}
		return tf.Asserts[i].Origin < tf.Asserts[j].Origin
	})
	return tf
}

// callCaps returns the I/O capabilities a non-assert call contributes to a test:
// a stdlib root matched directly, plus the classified capabilities of the callee
// (locally, via imported Fact, or via a configured override).
func (tc *tmContext) callCaps(call *ast.CallExpr) CapSet {
	var c CapSet
	if rc, ok := matchRoot(tc.pass.TypesInfo, call); ok {
		c |= rc
	}
	callee := calleeFunc(tc.pass.TypesInfo, call)
	if callee == nil || isTestingInfra(callee) {
		return c
	}
	if _, ok := tc.sinkProfile(callee); ok {
		// This specific callee can itself fail or skip the test (it is an
		// assert sink), so its own I/O is assertion infrastructure, not a
		// capability the test exercises: a runner that execs a subprocess in a
		// mode-gated path and then compares its output is exec-shaped by
		// design, not a smell. Scoped to the callee itself (not its whole
		// package, as it used to be via AssertionPackages) so an unrelated,
		// non-sink helper living in the same package still attributes its own
		// capabilities normally.
		return 0
	}
	c |= tc.caps[callee]
	var f HasCapability
	if tc.pass.ImportObjectFact(callee, &f) {
		c |= stripForeignSleep(f.Caps, callee, tc.modulePath)
	}
	if callee.Pkg() != nil {
		c |= Overrides[callee.Pkg().Path()]
	}
	return c
}

// testBody returns the block whose braces bound one test's own code: the
// subtest literal's body when buildOne is walking a t.Run subtest, or the
// enclosing function's body for a top-level test. Using the outer function's
// body for a subtest would count everything since the top of the file --
// sibling subtests included -- as this subtest's setup.
func testBody(fd *ast.FuncDecl, targetLit *ast.FuncLit) *ast.BlockStmt {
	if targetLit != nil {
		return targetLit.Body
	}
	return fd.Body
}

// setupLOC counts the setup lines from the start of the enclosing function body
// up to (but excluding) the first SUT call. With no SUT call the whole body is
// setup. "Setup" means fixture/mock plumbing, not the case table of a
// table-driven test: when the first SUT call is reached only inside a for-range
// over a local slice/array-of-struct literal, the cut point moves up to the
// table declaration, since the table plus its dispatch loop are the test's
// parametrized body, not obscuring setup.
func (tc *tmContext) setupLOC(body *ast.BlockStmt, sutCalls []model.SUTCall) int {
	start := tc.line(body.Lbrace)
	end := tc.line(body.Rbrace)
	first := end
	for _, c := range sutCalls {
		if c.Line < first {
			first = c.Line
		}
	}
	if tableStart, ok := tc.tableDrivenBound(body, first); ok {
		first = tableStart
	}
	loc := first - start - 1
	if loc < 0 {
		return 0
	}
	return loc
}

// tableDrivenBound reports the line where a table-driven test's case table
// begins, when the earliest SUT call (sutFirstLine) is reached only inside a
// for-range over a local slice/array-of-struct literal declared via := or var.
func (tc *tmContext) tableDrivenBound(body *ast.BlockStmt, sutFirstLine int) (int, bool) {
	var tableLine int
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		rs, ok := n.(*ast.RangeStmt)
		if !ok {
			return true
		}
		bodyStart, bodyEnd := tc.line(rs.Body.Lbrace), tc.line(rs.Body.Rbrace)
		if sutFirstLine < bodyStart || sutFirstLine > bodyEnd {
			return true // this loop does not contain the first SUT call
		}
		var lit *ast.CompositeLit
		var pos token.Pos
		switch x := rs.X.(type) {
		case *ast.CompositeLit:
			// Inline table: for _, tt := range []struct{...}{...}. The cut point
			// is the range statement itself; the setup is what precedes it.
			lit, pos = x, rs.Pos()
		case *ast.Ident:
			// Table bound to a local variable via := or var.
			if x.Obj == nil {
				return true
			}
			switch decl := x.Obj.Decl.(type) {
			case *ast.AssignStmt:
				if len(decl.Rhs) == 1 {
					lit, _ = decl.Rhs[0].(*ast.CompositeLit)
				}
				pos = decl.Pos()
			case *ast.ValueSpec:
				if len(decl.Values) == 1 {
					lit, _ = decl.Values[0].(*ast.CompositeLit)
					pos = decl.Pos()
				}
			}
		}
		if lit == nil {
			return true
		}
		if _, ok := lit.Type.(*ast.ArrayType); !ok {
			return true
		}
		tableLine, found = tc.line(pos), true
		return false
	})
	return tableLine, found
}

// guardEntry records one if statement of a test region: its condition and the
// range its branches cover.
type guardEntry struct {
	cond       ast.Expr
	start, end token.Pos
}

// collectGuards gathers every if of the region so a root failure call can be
// attributed to its innermost dominating condition.
func (tc *tmContext) collectGuards(body *ast.BlockStmt, targetLit *ast.FuncLit, litSet map[*ast.FuncLit]bool) []guardEntry {
	var out []guardEntry
	tc.walkRegion(body, targetLit, litSet, func(n ast.Node) {
		ifs, ok := n.(*ast.IfStmt)
		if !ok {
			return
		}
		end := ifs.Body.End()
		if ifs.Else != nil {
			end = ifs.Else.End()
		}
		out = append(out, guardEntry{cond: ifs.Cond, start: ifs.Body.Pos(), end: end})
	})
	return out
}

// innermostGuard returns the condition of the smallest if range containing pos,
// or nil when the position is unguarded.
func innermostGuard(guards []guardEntry, pos token.Pos) ast.Expr {
	var best *guardEntry
	for i := range guards {
		g := &guards[i]
		if pos < g.start || pos >= g.end {
			continue
		}
		if best == nil || g.end-g.start < best.end-best.start {
			best = g
		}
	}
	if best == nil {
		return nil
	}
	return best.cond
}

// walkRegion visits the nodes of a test scope: for a leaf test it visits the whole
// body; for a subtest it visits the shared setup and the target closure, skipping
// the bodies of sibling subtests.
func (tc *tmContext) walkRegion(body *ast.BlockStmt, targetLit *ast.FuncLit, litSet map[*ast.FuncLit]bool, visit func(ast.Node)) {
	ast.Inspect(body, func(n ast.Node) bool {
		if n == nil {
			return false
		}
		if fl, ok := n.(*ast.FuncLit); ok && litSet[fl] && fl != targetLit {
			visit(n)
			return false // sibling subtest: do not descend into its body
		}
		visit(n)
		return true
	})
}

func (tc *tmContext) line(pos token.Pos) int {
	return tc.pass.Fset.Position(pos).Line
}

// doubleType reports whether t (or its pointer element) is a classified test
// double, returning the double's TypeName and its Spy flag. It consults the local
// double result first, then imported Facts for doubles owned by other packages.
// A double must belong to the analyzed module: an httptest.ResponseRecorder is
// an output-capturing utility of a dependency, not an interaction double the
// test author wired between the SUT and its collaborators.
func (tc *tmContext) doubleType(t types.Type) (*types.TypeName, bool, bool) {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok {
		return nil, false, false
	}
	obj := named.Obj()
	if tc.modulePath != "" && obj.Pkg() != nil {
		if p := obj.Pkg().Path(); p != tc.modulePath && !strings.HasPrefix(p, tc.modulePath+"/") {
			return nil, false, false
		}
	}
	if spy, ok := tc.doubles[obj]; ok {
		return obj, spy, true
	}
	var fact IsDouble
	if tc.pass.ImportObjectFact(obj, &fact) {
		return obj, fact.Spy, true
	}
	return nil, false, false
}

// isMockExpectationChain reports whether call sets up one interaction
// expectation on a mock. It counts each expectation exactly once, feeding the
// informational mock-usage dimension.
//
// Two shapes. First, the two dominant frameworks by method name — gomock's
// `mock.EXPECT()` (zero args) and testify's `mock.On("Method")` (string first
// arg). Naming these two is a deliberate, isolated exception to the project's
// "detectors never name a library" rule: it applies ONLY to this informational
// proxy (never a scored category), and it is unavoidable because gomock's
// generated mocks routinely live in a dedicated non-test `mocks` package, so
// the structural IsDouble classifier — which only inspects test code — never
// sees them, and there is no double type at the call site to key on.
//
// Second, for a hand-rolled builder-style double whose method is NOT EXPECT/On,
// the structural shape: an outer call whose receiver is a chained call rooted on
// a module double (spy.when(x).thenReturn(y)). This keeps library-agnostic
// coverage for doubles declared in test code, without double-counting the
// framework shapes (their inner method is EXPECT/On, excluded here).
func (tc *tmContext) isMockExpectationChain(call *ast.CallExpr) bool {
	sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	switch sel.Sel.Name {
	case "EXPECT":
		if len(call.Args) == 0 {
			return true
		}
	case "On":
		if len(call.Args) >= 1 {
			if t := tc.pass.TypesInfo.TypeOf(call.Args[0]); isStringType(t) {
				return true
			}
		}
	}
	inner, ok := unparen(sel.X).(*ast.CallExpr)
	if !ok {
		return false
	}
	innerSel, ok := unparen(inner.Fun).(*ast.SelectorExpr)
	if !ok || innerSel.Sel.Name == "EXPECT" || innerSel.Sel.Name == "On" {
		return false
	}
	t := tc.pass.TypesInfo.TypeOf(innerSel.X)
	if t == nil {
		return false
	}
	_, _, isDouble := tc.doubleType(t)
	return isDouble
}

// isMockLogicBlock reports whether call injects behavior into a mock through a
// func literal that carries real logic: call is C.M(funcLit, ...) whose receiver
// chain C roots in a mock (an EXPECT()/On() call, or a module double), and the
// func literal's body branches, loops, or runs several statements rather than
// returning a canned value. This is the .Do / .DoAndReturn / .Return(func...)
// shape where a mock reimplements the code under test. A trivial stub closure
// (func() T { return canned }) is not logic and does not count.
func (tc *tmContext) isMockLogicBlock(call *ast.CallExpr) bool {
	sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	// The closure must be injected into a builder CHAIN — the receiver of this
	// call is itself a call (mock.EXPECT().Get(), mock.On("M")), not a bare
	// double. This excludes a direct callback method on a value that merely
	// happens to be a double (reporter.Cleanup(func...), reporter.assertFatal(
	// func...)), which is not an expectation at all — the source of the observed
	// false positives in gomock's own controller tests.
	if _, ok := unparen(sel.X).(*ast.CallExpr); !ok {
		return false
	}
	if !tc.rootsInMock(sel.X) {
		return false
	}
	for _, a := range call.Args {
		if lit, ok := unparen(a).(*ast.FuncLit); ok && hasRealLogic(lit.Body) {
			return true
		}
	}
	return false
}

// rootsInMock follows a receiver chain down and reports whether it bottoms out
// in a mock: a call to EXPECT() (zero args) or On("...") (string first arg), or
// any receiver whose type is a module double. It keys on the same two framework
// method names as isMockExpectationChain (the sanctioned mock-usage exception)
// plus the structural double type.
func (tc *tmContext) rootsInMock(e ast.Expr) bool {
	for {
		switch x := unparen(e).(type) {
		case *ast.CallExpr:
			if sel, ok := unparen(x.Fun).(*ast.SelectorExpr); ok {
				if sel.Sel.Name == "EXPECT" && len(x.Args) == 0 {
					return true
				}
				if sel.Sel.Name == "On" && len(x.Args) >= 1 {
					if t := tc.pass.TypesInfo.TypeOf(x.Args[0]); isStringType(t) {
						return true
					}
				}
				e = sel.X
				continue
			}
			return false
		case *ast.SelectorExpr:
			if t := tc.pass.TypesInfo.TypeOf(x.X); t != nil {
				if _, _, ok := tc.doubleType(t); ok {
					return true
				}
			}
			e = x.X
			continue
		default:
			if t := tc.pass.TypesInfo.TypeOf(e); t != nil {
				_, _, ok := tc.doubleType(t)
				return ok
			}
			return false
		}
	}
}

// hasRealLogic reports whether a func literal body does more than return a canned
// value: it contains control flow (a branch, loop, switch or select) or runs more
// than two statements. A single- or double-statement straight-line body (assign
// then return) is treated as a stub, not reimplemented behavior.
func hasRealLogic(body *ast.BlockStmt) bool {
	if body == nil {
		return false
	}
	if len(body.List) > 2 {
		return true
	}
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
			found = true
			return false
		}
		return true
	})
	return found
}

func doublesSlice(set map[*types.TypeName]bool) []model.DoubleUse {
	out := make([]model.DoubleUse, 0, len(set))
	for tn, spy := range set {
		pkg := ""
		if tn.Pkg() != nil {
			pkg = tn.Pkg().Path()
		}
		out = append(out, model.DoubleUse{Pkg: pkg, Type: tn.Name(), Spy: spy})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Pkg != out[j].Pkg {
			return out[i].Pkg < out[j].Pkg
		}
		return out[i].Type < out[j].Type
	})
	return out
}

func calleeName(call *ast.CallExpr) string {
	switch f := unparen(call.Fun).(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return f.Sel.Name
	}
	return ""
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func isStringType(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsString != 0
}
