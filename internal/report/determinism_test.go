package report_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"testing"
)

// TestNoDiagnosticEmissionInsideMapRange guards the most dangerous source of
// nondeterministic output: reporting or appending findings directly in a range.
func TestNoDiagnosticEmissionInsideMapRange(t *testing.T) {
	root := moduleRoot(t)
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".go" {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		maps := map[string]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.ValueSpec:
				if _, ok := x.Type.(*ast.MapType); ok {
					for _, name := range x.Names {
						maps[name.Name] = true
					}
				}
			case *ast.AssignStmt:
				for i, rhs := range x.Rhs {
					call, ok := rhs.(*ast.CallExpr)
					if !ok || len(call.Args) == 0 {
						continue
					}
					makeID, ok := call.Fun.(*ast.Ident)
					if !ok || makeID.Name != "make" {
						continue
					}
					if _, ok := call.Args[0].(*ast.MapType); !ok || i >= len(x.Lhs) {
						continue
					}
					if id, ok := x.Lhs[i].(*ast.Ident); ok {
						maps[id.Name] = true
					}
				}
			}
			return true
		})
		ast.Inspect(f, func(n ast.Node) bool {
			r, ok := n.(*ast.RangeStmt)
			if !ok {
				return true
			}
			id, ok := r.X.(*ast.Ident)
			if !ok || !maps[id.Name] {
				return true
			}
			ast.Inspect(r.Body, func(inner ast.Node) bool {
				call, ok := inner.(*ast.CallExpr)
				if !ok {
					return true
				}
				name := ""
				switch fn := call.Fun.(type) {
				case *ast.Ident:
					name = fn.Name
				case *ast.SelectorExpr:
					name = fn.Sel.Name
				}
				if name == "Report" {
					t.Errorf("%s: %s inside range may emit nondeterministically; collect and sort first", path, name)
				}
				return true
			})
			return false
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
