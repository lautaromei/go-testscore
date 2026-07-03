package classify

import (
	"go/ast"
	"go/types"
	"strings"

	"github.com/lautaromei/testscore/internal/model"
)

// sizeOf derives a test's size band from the I/O capabilities it reaches. Non
// loopback network is large; a local server, database or child process is medium;
// anything else is small. (The CapEnv-feeding-an-HTTP-client refinement of "large"
// needs dataflow and is left to a later version.)
func sizeOf(c CapSet) string {
	switch {
	case c&CapNet != 0:
		return model.SizeLarge
	case c&(CapLoopback|CapDB|CapProc) != 0:
		return model.SizeMedium
	default:
		return model.SizeSmall
	}
}

// scopeOf derives a test's scope band from its fixture composition: the number of
// real (non-double) module packages wired into the SUT, plus whether the test
// enters through the module's outer HTTP adapter (a ServeHTTP call or an
// httptest.Server). Zero real packages and no adapter entry is narrow; one or two
// is medium; three or more, or adapter entry, is broad.
//
// Scope deliberately does not fold in the network/db/process capabilities that
// drive size: a narrow unit test that nonetheless reaches the network must stay
// narrow so the narrow x large quadrant (P2) can catch it.
func scopeOf(realPkgs int, httpEntry bool, c CapSet) string {
	switch {
	case realPkgs >= 3 || httpEntry || c&CapLoopback != 0:
		return model.ScopeBroad
	case realPkgs >= 1:
		return model.ScopeMedium
	default:
		return model.ScopeNarrow
	}
}

// collectRealImplPkgs records the module-internal, non-double, stateful
// implementation packages passed as arguments to a SUT call (typically its
// constructor). These are the real layers the test wires into the system.
func (tc *tmContext) collectRealImplPkgs(call *ast.CallExpr, out map[string]bool) {
	for _, arg := range call.Args {
		if p, ok := tc.realImplPkg(tc.pass.TypesInfo.TypeOf(arg)); ok {
			out[p] = true
		}
	}
}

// realImplPkg reports the owning package path of t when t is a real (non-double)
// implementation instance from another module package wired into the SUT. A real
// layer is a stateful instance — a pointer to a named module type. Values passed
// by value (domain data such as an Auction, a stateless strategy such as an ID
// generator) and the SUT's own types are not wired layers and return false.
func (tc *tmContext) realImplPkg(t types.Type) (string, bool) {
	p, ok := t.(*types.Pointer)
	if !ok {
		return "", false // only stateful (pointer) instances are real layers
	}
	named, ok := p.Elem().(*types.Named)
	if !ok {
		return "", false
	}
	obj := named.Obj()
	if obj.Pkg() == nil {
		return "", false
	}
	if tc.modulePath == "" || !strings.HasPrefix(obj.Pkg().Path(), tc.modulePath) {
		return "", false // not a module-internal package
	}
	if obj.Pkg() == tc.sut {
		return "", false // the SUT's own types are not wired external layers
	}
	if _, _, isDouble := tc.doubleType(named); isDouble {
		return "", false
	}
	return obj.Pkg().Path(), true
}

// isServeHTTPCall reports whether call drives an http.Handler's ServeHTTP method,
// i.e. the test enters through the HTTP boundary. It is matched by the stdlib
// net/http.Handler contract (method name plus http.ResponseWriter parameter), an
// axiom, never by a framework name.
func (tc *tmContext) isServeHTTPCall(call *ast.CallExpr) bool {
	sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "ServeHTTP" {
		return false
	}
	seln := tc.pass.TypesInfo.Selections[sel]
	if seln == nil || seln.Kind() != types.MethodVal {
		return false
	}
	sig, ok := seln.Obj().Type().(*types.Signature)
	if !ok || sig.Params().Len() != 2 {
		return false
	}
	named, ok := sig.Params().At(0).Type().(*types.Named)
	if !ok {
		return false
	}
	o := named.Obj()
	return o.Pkg() != nil && o.Pkg().Path() == "net/http" && o.Name() == "ResponseWriter"
}

// skipMethods are the testing.TB methods that skip a test.
var skipMethods = map[string]bool{"Skip": true, "Skipf": true, "SkipNow": true}

// isTBSkipCall reports whether call is a testing.TB Skip method (t.Skip*).
func (tc *tmContext) isTBSkipCall(call *ast.CallExpr) bool {
	sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	seln := tc.pass.TypesInfo.Selections[sel]
	if seln == nil || seln.Kind() != types.MethodVal {
		return false
	}
	m, ok := seln.Obj().(*types.Func)
	if !ok || !skipMethods[m.Name()] {
		return false
	}
	return isTestingHandleType(seln.Recv())
}

// isSkipNamedCall reports whether call invokes a free function named Skip* that
// takes a testing handle — a conditional-skip helper such as
// SkipIfProviderIsNotHealthy(t). Direct t.Skip methods are excluded here (they are
// handled only when guarded by a condition, via ifGuardsSkip) so that an
// unconditional t.Skip that disables a test is not counted as a conditional skip.
func (tc *tmContext) isSkipNamedCall(call *ast.CallExpr) bool {
	fn := calleeFunc(tc.pass.TypesInfo, call)
	if fn == nil || !strings.HasPrefix(fn.Name(), "Skip") {
		return false
	}
	if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
		return false // a method (e.g. t.Skip); handled by ifGuardsSkip instead
	}
	for _, arg := range call.Args {
		if t := tc.pass.TypesInfo.TypeOf(arg); t != nil && isTestingHandleType(t) {
			return true
		}
	}
	return false
}

// funcCanSkip reports whether a local (same-package) function transitively skips
// the test: its body guards a testing.TB Skip with a condition, calls a Skip*
// helper, or calls another local function that can skip. This follows the skip
// through the setup helpers a test calls (e.g. newPostgresHarness ->
// newPostgresPool -> SkipIfProviderIsNotHealthy) without a whole new classifier.
func (tc *tmContext) funcCanSkip(fn *types.Func, inProgress map[*types.Func]bool) bool {
	decl, ok := tc.localFuncs[fn]
	if !ok || decl.Body == nil {
		return false
	}
	if v, done := tc.skipCache[fn]; done {
		return v
	}
	if inProgress[fn] {
		return false // recursion guard
	}
	inProgress[fn] = true

	found := false
	ast.Inspect(decl.Body, func(n ast.Node) bool {
		if found {
			return false
		}
		switch x := n.(type) {
		case *ast.IfStmt:
			if tc.ifGuardsSkip(x) {
				found = true
				return false
			}
		case *ast.CallExpr:
			if tc.isSkipNamedCall(x) {
				found = true
				return false
			}
			if callee := calleeFunc(tc.pass.TypesInfo, x); callee != nil && tc.funcCanSkip(callee, inProgress) {
				found = true
				return false
			}
		}
		return true
	})

	delete(inProgress, fn)
	tc.skipCache[fn] = found
	return found
}

// ifGuardsSkip reports whether the if statement conditionally skips the test:
// its then/else branch contains a testing.TB Skip call.
func (tc *tmContext) ifGuardsSkip(ifs *ast.IfStmt) bool {
	found := false
	inspect := func(n ast.Node) {
		if n == nil {
			return
		}
		ast.Inspect(n, func(m ast.Node) bool {
			if found {
				return false
			}
			if c, ok := m.(*ast.CallExpr); ok && tc.isTBSkipCall(c) {
				found = true
				return false
			}
			return true
		})
	}
	inspect(ifs.Body)
	inspect(ifs.Else)
	return found
}
