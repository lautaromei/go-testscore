package classify

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/lautaromei/testscore/internal/model"
)

// isAssertCall reports whether call can fail the test: a direct testing.TB
// failure method, a locally classified sink, or a sink imported as a Fact.
func (tc *tmContext) isAssertCall(call *ast.CallExpr) bool {
	if isRootFailureCall(tc.pass.TypesInfo, call) {
		return true
	}
	callee := calleeFunc(tc.pass.TypesInfo, call)
	if callee == nil {
		return false
	}
	_, ok := tc.sinkProfile(callee)
	return ok
}

// assertOrigin classifies an assertion by the origin of the value it verifies.
// Each non-handle argument is classified and the strongest origin wins, so an
// assertion that both reads a SUT return and compares an error's string message
// surfaces as error-string.
//
// A method-call assertion whose receiver is a test double is an interaction
// verification even when no argument reveals it: mock.AssertCalled(t, "Foo"),
// mock.AssertExpectations(t) and any hand-rolled spy.verify(t) fail on how the
// SUT collaborated, not on what it returned. Their payload is a method-name
// string or nothing, so an argument-only scan misses them and C1 never sees the
// interaction. Keying on the receiver's double type keeps this structural and
// library-agnostic — the same IsDouble Fact that classifies a spy's field reads.
func (tc *tmContext) assertOrigin(call *ast.CallExpr, assigns assignMap) string {
	best := ""
	if sel, ok := unparen(call.Fun).(*ast.SelectorExpr); ok {
		if t := tc.pass.TypesInfo.TypeOf(sel.X); t != nil {
			if _, _, ok := tc.doubleType(t); ok {
				best = strongerOrigin(best, model.OriginDoubleState)
			}
		}
	}
	for _, a := range call.Args {
		if t := tc.pass.TypesInfo.TypeOf(a); t != nil && isAssertHandleType(t) {
			continue // the testing handle is not a verified value
		}
		best = strongerOrigin(best, tc.classifyOrigin(a, assigns))
	}
	if best == "" {
		return model.OriginUnknown
	}
	return best
}

var originRank = map[string]int{
	"":                      0,
	model.OriginUnknown:     1,
	model.OriginLiteral:     2,
	model.OriginSUTReturn:   3,
	model.OriginDoubleState: 4,
	model.OriginErrorString: 5,
}

func strongerOrigin(a, b string) string {
	if originRank[b] > originRank[a] {
		return b
	}
	return a
}

// classifyOrigin resolves the origin of an expression, following local variable
// assignments, selector/index/deref chains and type conversions to a root value.
// It never guesses: an unresolved value is model.OriginUnknown.
func (tc *tmContext) classifyOrigin(expr ast.Expr, assigns assignMap) string {
	return tc.classifyOriginSeen(expr, assigns, map[ast.Expr]bool{})
}

func (tc *tmContext) classifyOriginSeen(expr ast.Expr, assigns assignMap, seen map[ast.Expr]bool) string {
	e := unparen(expr)
	if seen[e] {
		return model.OriginUnknown
	}
	seen[e] = true
	defer delete(seen, e)
	if tc.isErrorStringExpr(e) {
		return model.OriginErrorString
	}
	switch x := e.(type) {
	case *ast.BasicLit:
		return model.OriginLiteral
	case *ast.CompositeLit:
		return model.OriginLiteral
	case *ast.Ident:
		return tc.classifyIdent(x, assigns, seen)
	case *ast.SelectorExpr:
		return tc.classifyOriginSeen(x.X, assigns, seen)
	case *ast.IndexExpr:
		return tc.classifyOriginSeen(x.X, assigns, seen)
	case *ast.StarExpr:
		return tc.classifyOriginSeen(x.X, assigns, seen)
	case *ast.UnaryExpr:
		return tc.classifyOriginSeen(x.X, assigns, seen)
	case *ast.BinaryExpr:
		return strongerOrigin(tc.classifyOriginSeen(x.X, assigns, seen), tc.classifyOriginSeen(x.Y, assigns, seen))
	case *ast.CallExpr:
		return tc.classifyCall(x, assigns, seen)
	}
	return model.OriginUnknown
}

func (tc *tmContext) classifyIdent(x *ast.Ident, assigns assignMap, seen map[ast.Expr]bool) string {
	obj := tc.pass.TypesInfo.ObjectOf(x)
	if obj == nil {
		return model.OriginUnknown
	}
	if _, ok := obj.(*types.Const); ok {
		return model.OriginLiteral
	}
	if x.Name == "nil" {
		return model.OriginLiteral
	}
	v, ok := obj.(*types.Var)
	if !ok {
		return model.OriginUnknown
	}
	if _, _, ok := tc.doubleType(v.Type()); ok {
		return model.OriginDoubleState
	}
	if rhs := assigns.nearest(obj, x.Pos()); rhs != nil {
		return tc.classifyOriginSeen(rhs, assigns, seen)
	}
	return model.OriginUnknown
}

func (tc *tmContext) classifyCall(x *ast.CallExpr, assigns assignMap, seen map[ast.Expr]bool) string {
	if IsSUTCall(tc.pass.TypesInfo, x, tc.sut) {
		return model.OriginSUTReturn
	}
	if tv, ok := tc.pass.TypesInfo.Types[unparen(x.Fun)]; ok && tv.IsType() && len(x.Args) == 1 {
		return tc.classifyOriginSeen(x.Args[0], assigns, seen) // type conversion T(v)
	}
	if sel, ok := unparen(x.Fun).(*ast.SelectorExpr); ok {
		return tc.classifyOriginSeen(sel.X, assigns, seen) // method call: classify by receiver
	}
	if id, ok := unparen(x.Fun).(*ast.Ident); ok {
		if _, isBuiltin := tc.pass.TypesInfo.ObjectOf(id).(*types.Builtin); isBuiltin {
			best := ""
			for _, a := range x.Args {
				best = strongerOrigin(best, tc.classifyOriginSeen(a, assigns, seen))
			}
			if best != "" {
				return best // e.g. len(double.Calls()) reads double state
			}
		}
	}
	return model.OriginUnknown
}

// isErrorStringExpr reports whether e is a string produced from an error value:
// a zero-argument (error).Error() call, or an fmt.Sprint/Sprintf/Sprintln with an
// error-typed argument. This is F1's structural signature, matched without ever
// looking at source text.
func (tc *tmContext) isErrorStringExpr(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	if fn, ok := calleeObject(tc.pass.TypesInfo, call).(*types.Func); ok && fn.Pkg() != nil && fn.Pkg().Path() == "fmt" {
		switch fn.Name() {
		case "Sprint", "Sprintf", "Sprintln":
			for _, a := range call.Args {
				if implementsError(tc.pass.TypesInfo.TypeOf(a)) {
					return true
				}
			}
		}
	}
	sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Error" || len(call.Args) != 0 {
		return false
	}
	recv := tc.pass.TypesInfo.TypeOf(sel.X)
	if !implementsError(recv) {
		return false
	}
	rt := tc.pass.TypesInfo.TypeOf(call)
	return rt != nil && isStringType(rt)
}

// isReflectDeepEqualCall reports whether call invokes reflect.DeepEqual,
// matched by resolved function identity (package "reflect", name
// "DeepEqual"), never by the textual name a user wrote for an import alias.
func isReflectDeepEqualCall(info *types.Info, call *ast.CallExpr) bool {
	fn, ok := calleeObject(info, call).(*types.Func)
	return ok && fn.Name() == "DeepEqual" && fn.Pkg() != nil && fn.Pkg().Path() == "reflect"
}

var errorIface = types.Universe.Lookup("error").Type().Underlying().(*types.Interface)

func implementsError(t types.Type) bool {
	if t == nil {
		return false
	}
	if types.Identical(t, types.Universe.Lookup("error").Type()) {
		return true
	}
	return types.Implements(t, errorIface)
}

// assignMap records, per object, the right-hand expressions of its assignments in
// the analyzed region, so a use site can be resolved to the nearest preceding one.
type assignMap map[types.Object][]assignRec

type assignRec struct {
	pos token.Pos
	rhs ast.Expr
}

func (m assignMap) add(obj types.Object, pos token.Pos, rhs ast.Expr) {
	m[obj] = append(m[obj], assignRec{pos, rhs})
}

// nearest returns the right-hand side of the assignment to obj with the greatest
// position still before use, or nil when obj is assigned only after use (a
// parameter or forward reference).
func (m assignMap) nearest(obj types.Object, use token.Pos) ast.Expr {
	var best ast.Expr
	var bestPos token.Pos
	for _, r := range m[obj] {
		if r.pos < use && (best == nil || r.pos > bestPos) {
			best = r.rhs
			bestPos = r.pos
		}
	}
	return best
}

func (tc *tmContext) collectAssigns(body *ast.BlockStmt, targetLit *ast.FuncLit, litSet map[*ast.FuncLit]bool) assignMap {
	m := assignMap{}
	tc.walkRegion(body, targetLit, litSet, func(n ast.Node) {
		switch s := n.(type) {
		case *ast.AssignStmt:
			addAssign(tc.pass.TypesInfo, m, s.Lhs, s.Rhs, s.Pos())
		case *ast.GenDecl:
			if s.Tok != token.VAR {
				return
			}
			for _, spec := range s.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok || len(vs.Values) == 0 {
					continue
				}
				lhs := make([]ast.Expr, len(vs.Names))
				for i, nm := range vs.Names {
					lhs[i] = nm
				}
				addAssign(tc.pass.TypesInfo, m, lhs, vs.Values, vs.Pos())
			}
		}
	})
	return m
}

func addAssign(info *types.Info, m assignMap, lhs, rhs []ast.Expr, pos token.Pos) {
	switch {
	case len(rhs) == len(lhs):
		for i, l := range lhs {
			if obj := identObj(info, l); obj != nil {
				m.add(obj, pos, rhs[i])
			}
		}
	case len(rhs) == 1:
		for _, l := range lhs {
			if obj := identObj(info, l); obj != nil {
				m.add(obj, pos, rhs[0])
			}
		}
	}
}

func identObj(info *types.Info, e ast.Expr) types.Object {
	id, ok := e.(*ast.Ident)
	if !ok || id.Name == "_" {
		return nil
	}
	if obj := info.Defs[id]; obj != nil {
		return obj
	}
	return info.Uses[id]
}
