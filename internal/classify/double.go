package classify

import (
	"go/ast"
	"go/token"
	"go/types"
	"reflect"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// IsDouble marks a *types.TypeName declared in test code that structurally
// implements an interface consumed by a non-test package of the module. Spy is
// true when the type records interactions in slice/map fields written by its
// methods (or exposed by exported accessors). The classification is purely
// structural: it never looks at name suffixes (Mock/Stub/Fake) or any library.
type IsDouble struct{ Spy bool }

func (*IsDouble) AFact() {}

func (f *IsDouble) String() string {
	if f.Spy {
		return "double spy"
	}
	return "double"
}

// Double classifies test doubles by structural interface implementation, then
// exports the result as a serializable Fact so importing test packages see a
// double already classified (Google's footest convention, without the suffix).
var Double = &analysis.Analyzer{
	Name:       "double",
	Doc:        "classifies test doubles by structural implementation of a consumed interface, via Facts",
	Run:        runDouble,
	FactTypes:  []analysis.Fact{new(IsDouble)},
	ResultType: reflect.TypeOf(map[*types.TypeName]bool(nil)),
}

// ConsumedInterfaces is the module-wide set of interfaces used as parameters of
// exported functions in non-test packages. The driver populates it once from all
// loaded packages before analysis; it is read-only during Run, exactly like
// Overrides. It exists because a double's package may not import the
// package that consumes the interface (e.g. a shared apptest.FixedClock injected
// into a service in a sibling package), so per-package import scanning alone is
// incomplete. When nil, classification falls back to interfaces reachable through
// the analyzed package's own imports, which covers the common case where the test
// imports the code under test.
var ConsumedInterfaces []*types.Interface

func runDouble(pass *analysis.Pass) (any, error) {
	result := map[*types.TypeName]bool{}

	ifaces := consumedInterfaces(pass)
	if len(ifaces) == 0 {
		return result, nil
	}

	pkgIsTest := strings.HasSuffix(pass.Pkg.Name(), "test")
	for _, file := range pass.Files {
		if !pkgIsTest && !isTestFile(pass, file) {
			continue
		}
		for _, decl := range file.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				continue
			}
			for _, spec := range gd.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok || ts.Assign.IsValid() {
					continue // skip type aliases: an alias defines no new method set
				}
				obj, ok := pass.TypesInfo.Defs[ts.Name].(*types.TypeName)
				if !ok || obj == nil {
					continue
				}
				named, ok := obj.Type().(*types.Named)
				if !ok || !implementsAny(named, ifaces) {
					continue
				}
				spy := isSpy(pass, named)
				result[obj] = spy
				pass.ExportObjectFact(obj, &IsDouble{Spy: spy})
			}
		}
	}
	return result, nil
}

// consumedInterfaces returns the interfaces this package's doubles could be
// standing in for: those consumed as parameters of exported functions in the
// analyzed package itself, in the module packages it imports, and in the
// module-wide ConsumedInterfaces set. Empty interfaces are excluded (everything
// implements them). The traversal is deterministic and dedup'd by identity.
func consumedInterfaces(pass *analysis.Pass) []*types.Interface {
	var prefix string
	recurse := false
	if pass.Module != nil {
		// Real module build: restrict to the module and follow its internal
		// import edges. Stdlib and third-party packages are excluded by prefix.
		prefix = pass.Module.Path
		recurse = true
	}

	seenPkg := map[*types.Package]bool{}
	seenIface := map[*types.Interface]bool{}
	var out []*types.Interface

	var visit func(pkg *types.Package)
	visit = func(pkg *types.Package) {
		if pkg == nil || seenPkg[pkg] {
			return
		}
		seenPkg[pkg] = true
		if prefix != "" && !strings.HasPrefix(pkg.Path(), prefix) {
			return
		}
		collectExportedIfaceParams(pkg, seenIface, &out)
		if recurse {
			for _, imp := range pkg.Imports() {
				visit(imp)
			}
		}
	}

	// The analyzed package first: a white-box test variant is its own SUT, so the
	// consumed interfaces live in the package itself, not in an import.
	visit(pass.Pkg)
	for _, imp := range pass.Pkg.Imports() {
		visit(imp)
	}

	for _, iface := range ConsumedInterfaces {
		if iface != nil && !seenIface[iface] {
			seenIface[iface] = true
			out = append(out, iface)
		}
	}
	return out
}

// collectExportedIfaceParams appends every non-empty interface used as a
// parameter of an exported package-level function in pkg. Scope.Names is sorted,
// so iteration is deterministic.
func collectExportedIfaceParams(pkg *types.Package, seen map[*types.Interface]bool, out *[]*types.Interface) {
	scope := pkg.Scope()
	for _, name := range scope.Names() {
		fn, ok := scope.Lookup(name).(*types.Func)
		if !ok || !fn.Exported() {
			continue
		}
		sig, ok := fn.Type().(*types.Signature)
		if !ok {
			continue
		}
		params := sig.Params()
		for i := 0; i < params.Len(); i++ {
			addIface(params.At(i).Type(), seen, out)
		}
	}
}

func addIface(t types.Type, seen map[*types.Interface]bool, out *[]*types.Interface) {
	iface, ok := t.Underlying().(*types.Interface)
	if !ok || iface.NumMethods() == 0 || seen[iface] {
		return
	}
	if types.Identical(iface, errorIface) {
		return // every error implements it; error values are not test doubles
	}
	seen[iface] = true
	*out = append(*out, iface)
}

// implementsAny reports whether named or its pointer satisfies any consumed
// interface. The pointer method set is a superset of the value's, so testing
// both covers doubles built with either receiver kind.
func implementsAny(named *types.Named, ifaces []*types.Interface) bool {
	ptr := types.NewPointer(named)
	for _, iface := range ifaces {
		if types.Implements(named, iface) || types.Implements(ptr, iface) {
			return true
		}
	}
	return false
}

// isSpy reports whether named records interactions: it has slice/map fields that
// its methods write to (call logs) or that an exported method returns.
func isSpy(pass *analysis.Pass, named *types.Named) bool {
	st, ok := named.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	state := map[*types.Var]bool{}
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		switch f.Type().Underlying().(type) {
		case *types.Slice, *types.Map:
			state[f] = true
		}
	}
	if len(state) == 0 {
		return false
	}
	for _, fd := range methodDecls(pass, named) {
		if fd.Body == nil {
			continue
		}
		if methodWritesState(pass.TypesInfo, fd.Body, state) {
			return true
		}
		if fd.Name.IsExported() && methodReturnsState(pass.TypesInfo, fd.Body, state) {
			return true
		}
	}
	return false
}

// methodDecls returns the AST declarations of methods whose receiver is named.
func methodDecls(pass *analysis.Pass, named *types.Named) []*ast.FuncDecl {
	var out []*ast.FuncDecl
	for _, file := range pass.Files {
		for _, decl := range file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Recv == nil {
				continue
			}
			if recvNamed(pass.TypesInfo, fd) == named {
				out = append(out, fd)
			}
		}
	}
	return out
}

func recvNamed(info *types.Info, fd *ast.FuncDecl) *types.Named {
	fn, ok := info.Defs[fd.Name].(*types.Func)
	if !ok {
		return nil
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return nil
	}
	t := sig.Recv().Type()
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	named, _ := t.(*types.Named)
	return named
}

func methodWritesState(info *types.Info, body *ast.BlockStmt, state map[*types.Var]bool) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		as, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for _, lhs := range as.Lhs {
			if v := selectedField(info, lhs); v != nil && state[v] {
				found = true // recv.field = append(recv.field, ...) or recv.field = ...
				return false
			}
			if ix, ok := lhs.(*ast.IndexExpr); ok {
				if v := selectedField(info, ix.X); v != nil && state[v] {
					found = true // recv.field[k] = ...  (map recording)
					return false
				}
			}
		}
		return true
	})
	return found
}

func methodReturnsState(info *types.Info, body *ast.BlockStmt, state map[*types.Var]bool) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		ret, ok := n.(*ast.ReturnStmt)
		if !ok {
			return true
		}
		for _, r := range ret.Results {
			if v := selectedField(info, r); v != nil && state[v] {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

// selectedField returns the struct field a selector expression reads, or nil if
// the expression is not a field selection.
func selectedField(info *types.Info, e ast.Expr) *types.Var {
	sel, ok := unparen(e).(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	if s := info.Selections[sel]; s != nil && s.Kind() == types.FieldVal {
		if v, ok := s.Obj().(*types.Var); ok {
			return v
		}
	}
	if v, ok := info.ObjectOf(sel.Sel).(*types.Var); ok && v.IsField() {
		return v
	}
	return nil
}
