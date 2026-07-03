package classify

import (
	"go/ast"
	"go/token"
	"go/types"
	"reflect"
	"sort"
	"strconv"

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

// AssertionPackages holds the packages that define at least one assert sink. The
// driver primes it (from a first assertsink pass) before the testmodel run, the
// same way it primes Overrides and ConsumedInterfaces. callCaps treats a call
// into one of these packages as assertion infrastructure: an assert library that
// reads the test's own source to render a failure message reaches the filesystem,
// but that is not a capability the test itself exercises. When nil, no package is
// treated as infrastructure and such incidental I/O is attributed to the test.
var AssertionPackages map[*types.Package]bool

func runTestModel(pass *analysis.Pass) (any, error) {
	sut := pass.ResultOf[SUT].(*SUTInfo)
	if sut.SUTPkg == nil {
		return (*model.PkgModel)(nil), nil
	}
	tc := &tmContext{
		pass:       pass,
		sut:        sut.SUTPkg,
		sinks:      pass.ResultOf[AssertSink].(map[*types.Func]bool),
		caps:       pass.ResultOf[Capability].(map[*types.Func]CapSet),
		doubles:    pass.ResultOf[Double].(map[*types.TypeName]bool),
		modulePath: modulePathOf(pass),
		localFuncs: map[*types.Func]*ast.FuncDecl{},
		skipCache:  map[*types.Func]bool{},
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
	sinks      map[*types.Func]bool
	caps       map[*types.Func]CapSet
	doubles    map[*types.TypeName]bool
	modulePath string
	localFuncs map[*types.Func]*ast.FuncDecl
	skipCache  map[*types.Func]bool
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
	var caps CapSet
	doubleSet := map[*types.TypeName]bool{}
	realPkgs := map[string]bool{}
	httpEntry := false
	condSkip := false

	recordDouble := func(e ast.Expr) {
		if t := tc.pass.TypesInfo.TypeOf(e); t != nil {
			if tn, spy, ok := tc.doubleType(t); ok {
				doubleSet[tn] = spy
			}
		}
	}
	tc.walkRegion(fd.Body, targetLit, litSet, func(n ast.Node) {
		switch x := n.(type) {
		case *ast.IfStmt:
			if tc.ifGuardsSkip(x) {
				condSkip = true // a testing.TB Skip call guarded by a condition
			}
		case *ast.CallExpr:
			if _, _, isSub := tc.subtestArgs(x); isSub {
				return // a subtest runner is structure, not an assertion or SUT call
			}
			if IsSUTCall(tc.pass.TypesInfo, x, tc.sut) {
				sutCalls = append(sutCalls, model.SUTCall{Line: tc.line(x.Pos()), Func: calleeName(x)})
				tc.collectRealImplPkgs(x, realPkgs)
			}
			if tc.isServeHTTPCall(x) {
				httpEntry = true // entry through the module's HTTP adapter
			}
			if tc.isSkipNamedCall(x) {
				condSkip = true // a Skip*(t) helper conditionally skips the test
			} else if callee := calleeFunc(tc.pass.TypesInfo, x); callee != nil && tc.funcCanSkip(callee, map[*types.Func]bool{}) {
				condSkip = true // a local helper transitively skips the test
			}
			if tc.isAssertCall(x) {
				// An assert sink's own I/O (e.g. an assert library reading the
				// test source to render a failure message) is assertion
				// infrastructure, not a capability the test exercises. Skip it,
				// the same way capability skips the stdlib testing package.
				asserts = append(asserts, model.Assert{Line: tc.line(x.Pos()), Origin: tc.assertOrigin(x, assigns), Pos: x.Pos()})
			} else {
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
		Name:     name,
		Pos:      linePos,
		File:     tc.pass.Fset.Position(linePos).Filename,
		Line:     tc.line(linePos),
		Caps:     nonNilStrings(caps.Names()),
		Size:     sizeOf(caps),
		Scope:    scopeOf(len(realPkgs), httpEntry, caps),
		CondSkip: condSkip,
		SUTCalls: sutCalls,
		Asserts:  asserts,
		Doubles:  doublesSlice(doubleSet),
	}
	if tf.SUTCalls == nil {
		tf.SUTCalls = []model.SUTCall{}
	}
	if tf.Asserts == nil {
		tf.Asserts = []model.Assert{}
	}
	tf.SetupLOC = tc.setupLOC(fd, sutCalls)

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
	if callee.Pkg() != nil && AssertionPackages[callee.Pkg()] {
		return 0 // assertion infrastructure, not a capability under test
	}
	c |= tc.caps[callee]
	var f HasCapability
	if tc.pass.ImportObjectFact(callee, &f) {
		c |= f.Caps
	}
	if callee.Pkg() != nil {
		c |= Overrides[callee.Pkg().Path()]
	}
	return c
}

// setupLOC counts the setup lines from the start of the enclosing function body
// up to (but excluding) the first SUT call. With no SUT call the whole body is
// setup.
func (tc *tmContext) setupLOC(fd *ast.FuncDecl, sutCalls []model.SUTCall) int {
	start := tc.line(fd.Body.Lbrace)
	end := tc.line(fd.Body.Rbrace)
	first := end
	for _, c := range sutCalls {
		if c.Line < first {
			first = c.Line
		}
	}
	loc := first - start - 1
	if loc < 0 {
		return 0
	}
	return loc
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
func (tc *tmContext) doubleType(t types.Type) (*types.TypeName, bool, bool) {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok {
		return nil, false, false
	}
	obj := named.Obj()
	if spy, ok := tc.doubles[obj]; ok {
		return obj, spy, true
	}
	var fact IsDouble
	if tc.pass.ImportObjectFact(obj, &fact) {
		return obj, fact.Spy, true
	}
	return nil, false, false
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
