package classify

import (
	"go/ast"
	"go/types"
	"reflect"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// SUTInfo describes what a package's tests exercise. It is a per-package Result
// (not a Fact) because it holds a *types.Package, which is not gob-serializable.
type SUTInfo struct {
	SUTPkg   *types.Package // package under test; nil if this package is not a test package
	WhiteBox bool           // true if the tests live in the internal package variant
}

// SUT classifies each package's system under test using the Go toolchain's own
// structural rules for test variants, not naming conventions.
var SUT = &analysis.Analyzer{
	Name:       "sut",
	Doc:        "identifies the system under test and white-box vs black-box positioning per package",
	Run:        runSUT,
	ResultType: reflect.TypeOf((*SUTInfo)(nil)),
}

func runSUT(pass *analysis.Pass) (any, error) {
	info := &SUTInfo{}

	// External test package (Name ends in "_test"): the SUT is the import whose
	// path is this package's path without the "_test" variant suffix.
	if strings.HasSuffix(pass.Pkg.Name(), "_test") {
		base := strings.TrimSuffix(pass.Pkg.Path(), "_test")
		info.SUTPkg = importByPath(pass.Pkg, base)
		return info, nil
	}

	// Internal test variant: the package recompiled with its own _test.go files.
	// The SUT is the package itself; it is white-box only if a _test.go file
	// actually defines a TestXxx function (export_test.go alone does not count).
	if hasTestFiles(pass) {
		info.SUTPkg = pass.Pkg
		info.WhiteBox = hasTestFunc(pass)
	}
	return info, nil
}

// IsSUTCall reports whether call invokes a function or method that belongs to
// the system under test.
func IsSUTCall(info *types.Info, call *ast.CallExpr, sut *types.Package) bool {
	if sut == nil {
		return false
	}
	obj := calleeObject(info, call)
	if obj == nil || obj.Pkg() == nil {
		return false
	}
	return obj.Pkg() == sut
}

func importByPath(pkg *types.Package, path string) *types.Package {
	for _, imp := range pkg.Imports() {
		if imp.Path() == path {
			return imp
		}
	}
	return nil
}

// hasTestFiles reports whether any of the package's parsed files is a _test.go file.
func hasTestFiles(pass *analysis.Pass) bool {
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			return true
		}
	}
	return false
}

// hasTestFunc reports whether a _test.go file declares a func TestXxx(t *testing.T).
func hasTestFunc(pass *analysis.Pass) bool {
	for _, f := range pass.Files {
		if !isTestFile(pass, f) {
			continue
		}
		for _, decl := range f.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Recv != nil || !isTestName(fd.Name.Name) {
				continue
			}
			sig, ok := pass.TypesInfo.Defs[fd.Name].(*types.Func).Type().(*types.Signature)
			if ok && sig.Params().Len() >= 1 && isTestingHandleType(sig.Params().At(0).Type()) {
				return true
			}
		}
	}
	return false
}

func isTestFile(pass *analysis.Pass, f *ast.File) bool {
	tf := pass.Fset.File(f.Pos())
	return tf != nil && strings.HasSuffix(tf.Name(), "_test.go")
}

// isTestName reports whether name is a valid TestXxx identifier: "Test" followed
// by nothing or a non-lowercase rune (the go test convention).
func isTestName(name string) bool {
	if !strings.HasPrefix(name, "Test") {
		return false
	}
	rest := name[len("Test"):]
	if rest == "" {
		return true
	}
	r := rune(rest[0])
	return !(r >= 'a' && r <= 'z')
}

func calleeObject(info *types.Info, call *ast.CallExpr) types.Object {
	switch fun := unparen(call.Fun).(type) {
	case *ast.Ident:
		return info.Uses[fun]
	case *ast.SelectorExpr:
		if sel := info.Selections[fun]; sel != nil {
			return sel.Obj()
		}
		return info.Uses[fun.Sel]
	}
	return nil
}
