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

// skipKindRank orders skip classes from benign to suspect so a test with mixed
// guards reports its worst one.
var skipKindRank = map[string]int{"": 0, model.SkipShort: 1, model.SkipPlatform: 2, model.SkipInfra: 3}

func worstSkipKind(a, b string) string {
	if skipKindRank[b] > skipKindRank[a] {
		return b
	}
	return a
}

// profileSkipKind maps a sink profile's conditional-skip bits to the worst skip
// class. An unconditional skip path (SkipAlways) is deliberately excluded: with
// no guard at the call site it disables the test rather than skipping it
// conditionally, and with a guard the call site's condition decides the class
// (see ifSkipKind).
func profileSkipKind(p SinkProfile) string {
	switch {
	case p.SkipInfra:
		return model.SkipInfra
	case p.SkipPlat:
		return model.SkipPlatform
	case p.SkipShort:
		return model.SkipShort
	default:
		return ""
	}
}

// condSkipKind classifies the condition guarding a skip: a testing.Short()
// probe is a declared suite profile, a runtime.GOOS/GOARCH check is a platform
// restriction, anything else is treated as an infrastructure probe.
func (tc *tmContext) condSkipKind(cond ast.Expr) string {
	short, plat := condEnvKind(tc.pass.TypesInfo, cond)
	switch {
	case short:
		return model.SkipShort
	case plat:
		return model.SkipPlatform
	default:
		return model.SkipInfra
	}
}

// isTestSkipCall reports whether call skips the test itself: a Skip method on a
// *testing.T or testing.TB handle. Skips on a *testing.B or *testing.F are the
// domain of closures handed to testing.Benchmark or fuzz targets — aborting
// those does not skip the enclosing test (the testing package's own tests
// exercise exactly that), so they never count as the test's conditional skip.
func (tc *tmContext) isTestSkipCall(call *ast.CallExpr) bool {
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
	t := seln.Recv()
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
	return obj.Name() == "T" || obj.Name() == "TB"
}

// ifSkipKind classifies the conditional skip guarded by this if, if any: a
// direct testing.TB Skip call, or a call to a helper that skips unconditionally
// (the guard makes it conditional). Only skips whose nearest enclosing if is
// this one are counted — nested ifs classify themselves when the region walk
// visits them — and sibling subtest closures are excluded like everywhere else.
func (tc *tmContext) ifSkipKind(ifs *ast.IfStmt, targetLit *ast.FuncLit, litSet map[*ast.FuncLit]bool) string {
	kind := ""
	scan := func(n ast.Node) {
		if n == nil {
			return
		}
		ast.Inspect(n, func(m ast.Node) bool {
			switch y := m.(type) {
			case *ast.IfStmt:
				return false // nested if: its own visit classifies its skips
			case *ast.FuncLit:
				if litSet[y] && y != targetLit {
					return false
				}
			case *ast.CallExpr:
				direct := tc.isTestSkipCall(y)
				always := false
				if !direct {
					if callee := calleeFunc(tc.pass.TypesInfo, y); callee != nil {
						if p, ok := tc.sinkProfile(callee); ok {
							always = p.SkipAlways
						}
					}
				}
				if direct || always {
					kind = worstSkipKind(kind, tc.condSkipKind(ifs.Cond))
				}
			}
			return true
		})
	}
	scan(ifs.Body)
	scan(ifs.Else)
	return kind
}
