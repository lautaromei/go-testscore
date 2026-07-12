package classify

import (
	"go/ast"
	"go/token"
	"go/types"
	"reflect"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// SinkProfile describes how a function can end the enclosing test. The class
// bits separate the three testing.TB outcomes (non-aborting failure, aborting
// failure, skip) and record whether any failure is a behavioral assertion — a
// failure guarded by a comparison of values — rather than the propagation of a
// preparation error (`if err != nil { t.Fatal(err) }`). Skips are classified by
// the guard that triggers them: testing.Short(), a runtime.GOOS/GOARCH check,
// or anything else (infrastructure or an unclassifiable condition).
type SinkProfile struct {
	Errors     bool // reaches Error/Errorf/Fail: a non-aborting failure
	Aborts     bool // reaches Fatal/Fatalf/FailNow: an aborting failure
	Behavioral bool // a failure is guarded by a value comparison, not error propagation
	SkipShort  bool // skips under a testing.Short() guard
	SkipPlat   bool // skips under a runtime.GOOS/GOARCH guard
	SkipInfra  bool // skips under any other condition (infrastructure probe)
	SkipAlways bool // contains an unconditional skip path

	// CallsHelper records whether the function's OWN body directly calls its
	// handle's Helper() method. Unlike the other fields it never propagates
	// through delegation (calling a sink that itself calls Helper says
	// nothing about whether THIS function does), so it is set once, directly,
	// and left out of or()'s merge.
	CallsHelper bool

	// IsEntrypoint marks a Test/Benchmark/Fuzz runner itself, as opposed to a
	// named helper the entrypoint calls. An entrypoint failing points at the
	// right place already: there is no caller line for Helper() to redirect
	// to, so L8 exempts it. Set once at Fact-export time, not merged by or().
	IsEntrypoint bool
}

// CanFail reports whether the function can fail (not merely skip) the test.
func (p SinkProfile) CanFail() bool { return p.Errors || p.Aborts }

// CanSkipConditionally reports whether the function can skip the test under
// some condition (an unconditional skip is a disabled test, not a conditional one).
func (p SinkProfile) CanSkipConditionally() bool { return p.SkipShort || p.SkipPlat || p.SkipInfra }

func (p SinkProfile) isSink() bool {
	return p.CanFail() || p.CanSkipConditionally() || p.SkipAlways
}

func (p SinkProfile) or(q SinkProfile) SinkProfile {
	return SinkProfile{
		Errors:     p.Errors || q.Errors,
		Aborts:     p.Aborts || q.Aborts,
		Behavioral: p.Behavioral || q.Behavioral,
		SkipShort:  p.SkipShort || q.SkipShort,
		SkipPlat:   p.SkipPlat || q.SkipPlat,
		SkipInfra:  p.SkipInfra || q.SkipInfra,
		SkipAlways: p.SkipAlways || q.SkipAlways,
		// CallsHelper is only ever set by the direct-call path in call() for
		// this same function's own body, never by the delegation-merge path,
		// so folding it in here just makes it survive the fixed-point re-OR
		// of a function's profile with itself across iterations.
		CallsHelper: p.CallsHelper || q.CallsHelper,
	}
}

// IsAssertSink marks a *types.Func that can fail or skip the enclosing test: it
// either calls a testing.TB failure method directly or transitively delegates to
// another assert sink. It crosses package boundaries as a serializable Fact,
// exactly like the printf analyzer's wrapper detection.
type IsAssertSink struct{ Profile SinkProfile }

func (*IsAssertSink) AFact() {}

func (f *IsAssertSink) String() string {
	var flags []string
	p := f.Profile
	for _, e := range []struct {
		on   bool
		name string
	}{
		{p.Errors, "errors"}, {p.Aborts, "aborts"}, {p.Behavioral, "behavioral"},
		{p.SkipShort, "skip-short"}, {p.SkipPlat, "skip-platform"},
		{p.SkipInfra, "skip-infra"}, {p.SkipAlways, "skip-always"},
	} {
		if e.on {
			flags = append(flags, e.name)
		}
	}
	return "assertsink(" + strings.Join(flags, "+") + ")"
}

// AssertSink classifies assertion sinks by capability, without naming any
// assertion library. The only a-priori knowledge is the stdlib testing package.
var AssertSink = &analysis.Analyzer{
	Name:       "assertsink",
	Doc:        "classifies functions that can fail or skip a test (assert sinks) via transitive Facts",
	Run:        runAssertSink,
	FactTypes:  []analysis.Fact{new(IsAssertSink)},
	ResultType: reflect.TypeOf(map[*types.Func]SinkProfile(nil)),
}

// Root testing.TB method classes. They are the axiom set: every way to fail or
// skip a Go test bottoms out in one of these.
var rootMethods = map[string]rune{
	"Error": 'e', "Errorf": 'e', "Fail": 'e',
	"Fatal": 'a', "Fatalf": 'a', "FailNow": 'a',
	"Skip": 's', "Skipf": 's', "SkipNow": 's',
}

func runAssertSink(pass *analysis.Pass) (any, error) {
	localFuncs := map[*types.Func]*ast.FuncDecl{}
	var order []*types.Func
	for _, file := range pass.Files {
		for _, decl := range file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			fn, ok := pass.TypesInfo.Defs[fd.Name].(*types.Func)
			if !ok || fn == nil {
				continue
			}
			localFuncs[fn] = fd
			order = append(order, fn)
		}
	}

	profiles := map[*types.Func]SinkProfile{}
	for changed := true; changed; {
		changed = false
		for _, fn := range order {
			sig, ok := fn.Type().(*types.Signature)
			if !ok || !hasTestingHandle(sig) {
				continue
			}
			got := profiles[fn].or(bodyProfile(pass, localFuncs[fn].Body, profiles))
			if got != profiles[fn] {
				profiles[fn] = got
				changed = true
			}
		}
	}

	sinks := map[*types.Func]SinkProfile{}
	for _, fn := range order {
		if p := profiles[fn]; p.isSink() {
			p.IsEntrypoint = isTestEntrypoint(localFuncs[fn], fn)
			sinks[fn] = p
			pass.ExportObjectFact(fn, &IsAssertSink{Profile: p})
		}
	}
	return sinks, nil
}

// isTestEntrypoint reports whether fd/fn is a Test/Benchmark/Fuzz runner
// itself (its name matches the runner's naming convention and its only
// parameter is the corresponding handle), as opposed to a named helper that
// merely takes a testing handle among possibly other parameters. A failure
// inside the entrypoint itself already points at the right place, so L8
// (missing t.Helper()) does not apply to it.
func isTestEntrypoint(fd *ast.FuncDecl, fn *types.Func) bool {
	if fd.Recv != nil {
		return false
	}
	name := fd.Name.Name
	var prefix string
	switch {
	case strings.HasPrefix(name, "Test"):
		prefix = "Test"
	case strings.HasPrefix(name, "Benchmark"):
		prefix = "Benchmark"
	case strings.HasPrefix(name, "Fuzz"):
		prefix = "Fuzz"
	default:
		return false
	}
	if rest := name[len(prefix):]; rest != "" {
		if r := rune(rest[0]); r >= 'a' && r <= 'z' {
			return false
		}
	}
	sig, ok := fn.Type().(*types.Signature)
	return ok && sig.Params().Len() == 1 && isTestingHandleType(sig.Params().At(0).Type())
}

// guard is the innermost condition that dominates a statement: the cond of the
// enclosing if, or the tag/case expressions of the enclosing switch case. A
// zero guard means the statement executes unconditionally within the function.
type guard struct {
	conds      []ast.Expr
	typeSwitch bool
	// defaultCase marks the default clause of a switch: failing there is an
	// exhaustiveness guard over unexpected input ("unsupported network"), not a
	// behavioral assertion. The collected conds still classify a skip's reason.
	defaultCase bool
}

func (g guard) active() bool { return len(g.conds) > 0 || g.typeSwitch }

// behavioral reports whether the guard compares values rather than merely
// propagating a preparation error. A guard is propagation only when every atom
// of its condition is an `err != nil` check on an error-typed operand; any
// other comparison — including `err == nil`, which asserts an expected failure —
// or any non-error atom makes the guarded failure a behavioral assertion.
func (g guard) behavioral(info *types.Info) bool {
	if g.defaultCase {
		return false
	}
	if g.typeSwitch {
		return true
	}
	for _, cond := range g.conds {
		if condBehavioral(info, cond) {
			return true
		}
	}
	return false
}

// skipKindBits returns the skip class of a skip call dominated by this guard.
func (g guard) skipKindBits(info *types.Info) SinkProfile {
	if !g.active() {
		return SinkProfile{SkipAlways: true}
	}
	short, plat := false, false
	for _, cond := range g.conds {
		s, p := condEnvKind(info, cond)
		short = short || s
		plat = plat || p
	}
	switch {
	case short:
		return SinkProfile{SkipShort: true}
	case plat:
		return SinkProfile{SkipPlat: true}
	default:
		return SinkProfile{SkipInfra: true}
	}
}

// condBehavioral decomposes cond over && / || / ! and reports whether any atom
// is something other than an `err != nil` propagation check.
func condBehavioral(info *types.Info, cond ast.Expr) bool {
	switch x := unparen(cond).(type) {
	case *ast.BinaryExpr:
		switch x.Op {
		case token.LAND, token.LOR:
			return condBehavioral(info, x.X) || condBehavioral(info, x.Y)
		case token.NEQ:
			return !isErrNilCheck(info, x)
		default:
			return true // ==, <, >, <=, >= over values: an assertion
		}
	case *ast.UnaryExpr:
		if x.Op == token.NOT {
			return true // !ok, !reflect.DeepEqual(...): asserts a value
		}
	}
	return true // a bool var, a probe call, anything unclassified: not propagation
}

// isErrNilCheck reports whether b is `err != nil` (or `nil != err`) with an
// error-typed operand: the canonical propagation guard of a setup helper.
func isErrNilCheck(info *types.Info, b *ast.BinaryExpr) bool {
	isNil := func(e ast.Expr) bool {
		id, ok := unparen(e).(*ast.Ident)
		return ok && id.Name == "nil" && info.ObjectOf(id) == types.Universe.Lookup("nil")
	}
	other := b.X
	switch {
	case isNil(b.X):
		other = b.Y
	case isNil(b.Y):
		other = b.X
	default:
		return false
	}
	return implementsError(info.TypeOf(other))
}

// condEnvKind reports whether cond mentions testing.Short() (short) or
// runtime.GOOS/GOARCH (plat) anywhere in its expression tree.
func condEnvKind(info *types.Info, cond ast.Expr) (short, plat bool) {
	ast.Inspect(cond, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			if fn, ok := calleeObject(info, x).(*types.Func); ok &&
				fn.Name() == "Short" && fn.Pkg() != nil && fn.Pkg().Path() == "testing" {
				short = true
			}
		case *ast.SelectorExpr:
			if x.Sel.Name != "GOOS" && x.Sel.Name != "GOARCH" {
				return true
			}
			if id, ok := unparen(x.X).(*ast.Ident); ok {
				if pn, ok := info.ObjectOf(id).(*types.PkgName); ok && pn.Imported().Path() == "runtime" {
					plat = true
				}
			}
		}
		return true
	})
	return short, plat
}

// bodyProfile computes the sink profile contributed by one function body in one
// propagation step: root testing.TB calls classified under their dominating
// guard, plus the accumulated profiles of callees known locally or via Facts.
func bodyProfile(pass *analysis.Pass, body *ast.BlockStmt, local map[*types.Func]SinkProfile) SinkProfile {
	w := &profileWalker{pass: pass, local: local}
	w.stmts(body.List, guard{})
	return w.prof
}

type profileWalker struct {
	pass  *analysis.Pass
	local map[*types.Func]SinkProfile
	prof  SinkProfile
}

func (w *profileWalker) stmts(list []ast.Stmt, g guard) {
	for _, s := range list {
		w.stmt(s, g)
	}
}

func (w *profileWalker) stmt(s ast.Stmt, g guard) {
	switch x := s.(type) {
	case nil:
	case *ast.BlockStmt:
		w.stmts(x.List, g)
	case *ast.IfStmt:
		w.stmt(x.Init, g)
		w.expr(x.Cond, g)
		inner := guard{conds: []ast.Expr{x.Cond}}
		w.stmt(x.Body, inner)
		w.stmt(x.Else, inner)
	case *ast.SwitchStmt:
		w.stmt(x.Init, g)
		if x.Tag != nil {
			w.expr(x.Tag, g)
		}
		for _, c := range x.Body.List {
			cc, ok := c.(*ast.CaseClause)
			if !ok {
				continue
			}
			isDefault := len(cc.List) == 0
			conds := append([]ast.Expr{}, cc.List...)
			if x.Tag != nil {
				conds = append(conds, x.Tag)
			}
			if isDefault {
				// The default arm decides on its siblings' conditions; collect
				// them so a skip's reason can still be classified.
				for _, o := range x.Body.List {
					if oc, ok := o.(*ast.CaseClause); ok {
						conds = append(conds, oc.List...)
					}
				}
			}
			for _, e := range cc.List {
				w.expr(e, g)
			}
			inner := g
			if len(conds) > 0 || isDefault {
				inner = guard{conds: conds, defaultCase: isDefault}
			}
			w.stmts(cc.Body, inner)
		}
	case *ast.TypeSwitchStmt:
		w.stmt(x.Init, g)
		w.stmt(x.Assign, g)
		for _, c := range x.Body.List {
			if cc, ok := c.(*ast.CaseClause); ok {
				w.stmts(cc.Body, guard{typeSwitch: true})
			}
		}
	case *ast.SelectStmt:
		for _, c := range x.Body.List {
			if cc, ok := c.(*ast.CommClause); ok {
				w.stmt(cc.Comm, g)
				w.stmts(cc.Body, g)
			}
		}
	case *ast.ForStmt:
		w.stmt(x.Init, g)
		w.expr(x.Cond, g)
		w.stmt(x.Post, g)
		w.stmt(x.Body, g)
	case *ast.RangeStmt:
		w.expr(x.X, g)
		w.stmt(x.Body, g)
	case *ast.LabeledStmt:
		w.stmt(x.Stmt, g)
	case *ast.ExprStmt:
		w.expr(x.X, g)
	case *ast.AssignStmt:
		for _, e := range x.Rhs {
			w.expr(e, g)
		}
		for _, e := range x.Lhs {
			w.expr(e, g)
		}
	case *ast.ReturnStmt:
		for _, e := range x.Results {
			w.expr(e, g)
		}
	case *ast.DeferStmt:
		w.expr(x.Call, g)
	case *ast.GoStmt:
		w.expr(x.Call, g)
	case *ast.SendStmt:
		w.expr(x.Chan, g)
		w.expr(x.Value, g)
	case *ast.IncDecStmt:
		w.expr(x.X, g)
	case *ast.DeclStmt:
		gd, ok := x.Decl.(*ast.GenDecl)
		if !ok {
			return
		}
		for _, spec := range gd.Specs {
			if vs, ok := spec.(*ast.ValueSpec); ok {
				for _, v := range vs.Values {
					w.expr(v, g)
				}
			}
		}
	}
}

// expr scans e for calls, keeping g as the dominating guard. A func literal
// resets the guard: its body runs whenever the closure is invoked, not under
// the condition that surrounded its definition.
func (w *profileWalker) expr(e ast.Expr, g guard) {
	if e == nil {
		return
	}
	ast.Inspect(e, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			w.stmts(x.Body.List, guard{})
			return false
		case *ast.CallExpr:
			w.call(x, g)
		}
		return true
	})
}

func (w *profileWalker) call(call *ast.CallExpr, g guard) {
	info := w.pass.TypesInfo
	if isHelperCall(info, call) {
		w.prof.CallsHelper = true
		return
	}
	if class, ok := rootFailureClass(info, call); ok {
		switch class {
		case 'e':
			w.prof.Errors = true
		case 'a':
			w.prof.Aborts = true
		case 's':
			w.prof = w.prof.or(g.skipKindBits(info))
			return
		}
		if g.behavioral(info) {
			w.prof.Behavioral = true
		}
		return
	}
	callee := calleeFunc(info, call)
	if callee == nil || isTestingInfra(callee) {
		// The testing package's own functions (t.Run, t.Cleanup, ...) are
		// harness plumbing: the only testing axioms are the root methods above.
		// Without this, T.Run's internals make every function that starts a
		// subtest look like an assert sink.
		return
	}
	p, ok := w.local[callee]
	if !ok {
		var fact IsAssertSink
		if !w.pass.ImportObjectFact(callee, &fact) {
			return
		}
		p = fact.Profile
	}
	w.prof.Errors = w.prof.Errors || p.Errors
	w.prof.Aborts = w.prof.Aborts || p.Aborts
	// A delegated assertion is behavioral only when the site verifies values:
	// NoError(t, err) and friends propagate an error and stay setup-shaped even
	// if the assert function's own internals compare something.
	if p.Behavioral && siteVerifiesValues(info, call) {
		w.prof.Behavioral = true
	}
	w.prof.SkipShort = w.prof.SkipShort || p.SkipShort
	w.prof.SkipPlat = w.prof.SkipPlat || p.SkipPlat
	w.prof.SkipInfra = w.prof.SkipInfra || p.SkipInfra
	if p.SkipAlways {
		// The callee skips unconditionally; the call site's own guard decides
		// the class of the resulting conditional skip.
		w.prof = w.prof.or(g.skipKindBits(info))
	}
}

// siteVerifiesValues reports whether a call to an assert sink passes it any
// value to verify beyond error results: a non-handle, non-error argument. A
// site whose only payload is errors (or nothing) delegates error propagation,
// not a behavioral assertion.
func siteVerifiesValues(info *types.Info, call *ast.CallExpr) bool {
	sawPayload := false
	for _, a := range call.Args {
		t := info.TypeOf(a)
		if t == nil || isAssertHandleType(t) {
			continue
		}
		sawPayload = true
		if b, ok := t.(*types.Basic); ok && b.Kind() == types.UntypedNil {
			continue
		}
		if !implementsError(t) {
			return true
		}
	}
	return !sawPayload // a payload-free delegation keeps the callee's class
}

// rootFailureClass reports whether call is a testing.TB failure/skip method
// (axiom) and its class: 'e' (Error/Errorf/Fail), 'a' (Fatal/Fatalf/FailNow) or
// 's' (Skip/Skipf/SkipNow). The check uses the selection's receiver type at the
// call site, not the method's declared receiver: methods like Fatalf are
// promoted from the unexported testing.common, so the declared receiver is
// *testing.common.
func rootFailureClass(info *types.Info, call *ast.CallExpr) (rune, bool) {
	sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return 0, false
	}
	seln := info.Selections[sel]
	if seln == nil || seln.Kind() != types.MethodVal {
		return 0, false
	}
	m, ok := seln.Obj().(*types.Func)
	if !ok {
		return 0, false
	}
	class, ok := rootMethods[m.Name()]
	if !ok || !isAssertHandleType(seln.Recv()) {
		return 0, false
	}
	return class, true
}

// isHelperCall reports whether call is a zero-argument call to a method named
// "Helper" on a testing handle receiver (t.Helper() marking the caller as a
// test helper, so failure messages attribute to its caller's line).
//
// Two shapes count. The direct one, t.Helper(), where t is a full testing
// handle. And the guarded idiom used when the handle is a narrow interface that
// does not itself expose Helper() — testify's TestingT, gomock's TestReporter,
// and hand-rolled equivalents all take this shape:
//
//	if h, ok := t.(interface{ Helper() }); ok {
//		h.Helper()
//	}
//
// Here the Helper() call lands on the asserted interface (interface{ Helper() }),
// which is not itself an assert handle, so the receiver-type check alone misses
// it. Recognise a zero-parameter, zero-result Helper method on any interface
// receiver as the same marker.
func isHelperCall(info *types.Info, call *ast.CallExpr) bool {
	sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	seln := info.Selections[sel]
	if seln == nil || seln.Kind() != types.MethodVal {
		return false
	}
	m, ok := seln.Obj().(*types.Func)
	if !ok || m.Name() != "Helper" || len(call.Args) != 0 {
		return false
	}
	if isAssertHandleType(seln.Recv()) {
		return true
	}
	// Guarded idiom: handle.(interface{ Helper() }).Helper(). The receiver is a
	// narrow interface, not a full handle, so match on the Helper() shape.
	if _, ok := seln.Recv().Underlying().(*types.Interface); ok {
		if sig, ok := m.Type().(*types.Signature); ok &&
			sig.Params().Len() == 0 && sig.Results().Len() == 0 {
			return true
		}
	}
	return false
}

// isRootFailureCall reports whether call is a testing.TB failure method (axiom).
func isRootFailureCall(info *types.Info, call *ast.CallExpr) bool {
	_, ok := rootFailureClass(info, call)
	return ok
}

// hasTestingHandle reports whether sig receives a testing handle (*testing.T/B/F,
// testing.TB, or a duck-typed equivalent) as its receiver or any parameter.
func hasTestingHandle(sig *types.Signature) bool {
	if recv := sig.Recv(); recv != nil && isAssertHandleType(recv.Type()) {
		return true
	}
	params := sig.Params()
	for i := 0; i < params.Len(); i++ {
		if isAssertHandleType(params.At(i).Type()) {
			return true
		}
	}
	return false
}

// isTestingHandleType reports whether t is one of *testing.{T,B,F} or testing.TB,
// compared by resolved type identity (defining package + name), never by the
// textual name a user wrote for the type.
func isTestingHandleType(t types.Type) bool {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	if obj.Pkg() == nil || obj.Pkg().Path() != "testing" {
		return false
	}
	switch obj.Name() {
	case "T", "B", "F", "TB":
		return true
	}
	return false
}

// isAssertHandleType extends isTestingHandleType with structural duck typing,
// for assert-sink classification only (never for test/subtest discovery, which
// must stay exact since only *testing.T is a runnable Go test signature). A
// type also counts as a testing handle here if it is an interface with at
// least one method whose name and shape (parameter count, variadic-ness, zero
// results) match one of testing.T's own root failure/skip methods, per
// rootMethodShapes below. This is checked structurally against a fixed shape
// table rather than via types.Implements against a live *testing.T, since an
// assertion library's own TestingT-shaped interface (testify's
// require.TestingT, gocheck, gomega, or any future/internal one) routinely
// avoids importing "testing" at all, precisely to not couple to it — so the
// analyzed package may have no live testing.T type to compare against.
func isAssertHandleType(t types.Type) bool {
	if isTestingHandleType(t) {
		return true
	}
	iface, ok := t.Underlying().(*types.Interface)
	if !ok {
		return false
	}
	for i := 0; i < iface.NumMethods(); i++ {
		m := iface.Method(i)
		sig, ok := m.Type().(*types.Signature)
		if ok && matchesRootMethodShape(m.Name(), sig) {
			return true
		}
	}
	return false
}

// rootMethodShape is the parameter shape of one testing.T root method, enough
// to distinguish it from an unrelated method that happens to share its name
// (e.g. a domain type's own `Fail() error`, which testing.T's zero-result,
// zero-param Fail does not match).
type rootMethodShape struct {
	numParams int
	variadic  bool
}

// rootMethodShapes mirrors testing.T's own signatures for its root methods:
// Error/Fatal/Skip(args ...any), Errorf/Fatalf/Skipf(format string, args
// ...any), Fail/FailNow/SkipNow(). All return nothing.
var rootMethodShapes = map[string]rootMethodShape{
	"Error":   {numParams: 1, variadic: true},
	"Errorf":  {numParams: 2, variadic: true},
	"Fail":    {numParams: 0, variadic: false},
	"Fatal":   {numParams: 1, variadic: true},
	"Fatalf":  {numParams: 2, variadic: true},
	"FailNow": {numParams: 0, variadic: false},
	"Skip":    {numParams: 1, variadic: true},
	"Skipf":   {numParams: 2, variadic: true},
	"SkipNow": {numParams: 0, variadic: false},
}

func matchesRootMethodShape(name string, sig *types.Signature) bool {
	shape, ok := rootMethodShapes[name]
	if !ok {
		return false
	}
	return sig.Results().Len() == 0 && sig.Variadic() == shape.variadic && sig.Params().Len() == shape.numParams
}

// calleeFunc returns the *types.Func invoked by call, or nil if the callee is
// not a statically known function/method. Explicit generic instantiations
// (doJSON[T](...)) are unwrapped to their origin function.
func calleeFunc(info *types.Info, call *ast.CallExpr) *types.Func {
	fun := unparen(call.Fun)
	for {
		switch f := fun.(type) {
		case *ast.IndexExpr:
			fun = unparen(f.X)
			continue
		case *ast.IndexListExpr:
			fun = unparen(f.X)
			continue
		}
		break
	}
	var id *ast.Ident
	switch f := fun.(type) {
	case *ast.Ident:
		id = f
	case *ast.SelectorExpr:
		id = f.Sel
	default:
		return nil
	}
	if fn, ok := info.Uses[id].(*types.Func); ok {
		return fn
	}
	return nil
}

func unparen(e ast.Expr) ast.Expr {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			return e
		}
		e = p.X
	}
}
