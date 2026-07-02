package classify

import (
	"go/ast"
	"go/types"
	"reflect"

	"golang.org/x/tools/go/analysis"
)

// IsAssertSink marks a *types.Func that can fail the enclosing test: it either
// calls a testing.TB failure method directly or transitively delegates to
// another assert sink. It crosses package boundaries as a serializable Fact,
// exactly like the printf analyzer's wrapper detection.
type IsAssertSink struct{}

func (*IsAssertSink) AFact() {}

func (*IsAssertSink) String() string { return "assertsink" }

// AssertSink classifies assertion sinks by capability, without naming any
// assertion library. The only a-priori knowledge is the stdlib testing package.
var AssertSink = &analysis.Analyzer{
	Name:       "assertsink",
	Doc:        "classifies functions that can fail a test (assert sinks) via transitive Facts",
	Run:        runAssertSink,
	FactTypes:  []analysis.Fact{new(IsAssertSink)},
	ResultType: reflect.TypeOf(map[*types.Func]bool(nil)),
}

// rootMethods are the testing.TB methods that fail or abort a test. They are
// the axiom set: every way to fail a Go test bottoms out in one of these.
var rootMethods = map[string]bool{
	"Error": true, "Errorf": true,
	"Fatal": true, "Fatalf": true,
	"Fail": true, "FailNow": true,
	"Skip": true, "Skipf": true, "SkipNow": true,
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

	sinks := map[*types.Func]bool{}
	for changed := true; changed; {
		changed = false
		for _, fn := range order {
			if sinks[fn] {
				continue
			}
			sig, ok := fn.Type().(*types.Signature)
			if !ok || !hasTestingHandle(sig) {
				continue
			}
			if bodyReachesSink(pass, localFuncs[fn].Body, sinks) {
				sinks[fn] = true
				changed = true
			}
		}
	}

	for _, fn := range order {
		if sinks[fn] {
			pass.ExportObjectFact(fn, &IsAssertSink{})
		}
	}
	return sinks, nil
}

// bodyReachesSink reports whether body contains a call to a root failure method
// or to a function already known (locally or via imported Fact) to be a sink.
func bodyReachesSink(pass *analysis.Pass, body *ast.BlockStmt, sinks map[*types.Func]bool) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if isRootFailureCall(pass.TypesInfo, call) {
			found = true
			return false
		}
		callee := calleeFunc(pass.TypesInfo, call)
		if callee == nil {
			return true
		}
		if sinks[callee] {
			found = true
			return false
		}
		var fact IsAssertSink
		if pass.ImportObjectFact(callee, &fact) {
			found = true
			return false
		}
		return true
	})
	return found
}

// isRootFailureCall reports whether call is a testing.TB failure method (axiom).
// The check uses the selection's receiver type at the call site, not the
// method's declared receiver: methods like Fatalf are promoted from the
// unexported testing.common, so the declared receiver is *testing.common.
func isRootFailureCall(info *types.Info, call *ast.CallExpr) bool {
	sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	seln := info.Selections[sel]
	if seln == nil || seln.Kind() != types.MethodVal {
		return false
	}
	m, ok := seln.Obj().(*types.Func)
	if !ok || !rootMethods[m.Name()] {
		return false
	}
	return isTestingHandleType(seln.Recv())
}

// hasTestingHandle reports whether sig receives a testing handle (*testing.T/B/F
// or testing.TB) as its receiver or any parameter.
func hasTestingHandle(sig *types.Signature) bool {
	if recv := sig.Recv(); recv != nil && isTestingHandleType(recv.Type()) {
		return true
	}
	params := sig.Params()
	for i := 0; i < params.Len(); i++ {
		if isTestingHandleType(params.At(i).Type()) {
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

// calleeFunc returns the *types.Func invoked by call, or nil if the callee is
// not a statically known function/method.
func calleeFunc(info *types.Info, call *ast.CallExpr) *types.Func {
	var id *ast.Ident
	switch f := unparen(call.Fun).(type) {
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
