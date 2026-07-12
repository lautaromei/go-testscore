package detect

import (
	"go/ast"
	"go/types"
	"sort"
	"strings"

	"github.com/lautaromei/testscore/internal/classify"
	"golang.org/x/tools/go/analysis"
)

// L4Rule is the rule id (and diagnostic Category) for assertion helpers.
const L4Rule = "assertion-helper"

// L4 flags functions that hide behavioral assertions from the test that calls
// them: an assert sink whose failure compares values (not the propagation of a
// preparation error), that is not a test entry point and not a delegated test
// body. Setup and fixture helpers that only fail on `err != nil`, and helpers
// that only skip, are classified out by the SinkProfile instead of being
// reported and down-weighted later.
var L4 = &analysis.Analyzer{
	Name:     "l4helper",
	Doc:      "L4: a non-test function acts as a behavioral assertion helper",
	Requires: []*analysis.Analyzer{classify.AssertSink, classify.SUT},
	Run:      runL4,
}

func runL4(pass *analysis.Pass) (any, error) {
	sut := pass.ResultOf[classify.SUT].(*classify.SUTInfo)
	if sut.SUTPkg == nil {
		return nil, nil // only test packages have assertion helpers
	}
	sinks := pass.ResultOf[classify.AssertSink].(map[*types.Func]classify.SinkProfile)
	delegated := delegatedBodies(pass, sinks)
	scenario := scenarioBodies(pass, sut.SUTPkg)

	var funcs []*types.Func
	for fn, prof := range sinks {
		switch {
		case isTestRunner(fn):
			// a Test/Benchmark/Fuzz entry point legitimately fails the test
		case !prof.CanFail():
			// a skip-only guard (e.g. CondSkipHTTP2) is P4's domain, not a helper
		case !prof.Behavioral:
			// a setup/fixture helper failing only on preparation errors
		case delegated[fn]:
			// a delegated test body runs a full scenario; it hides nothing
		case scenario[fn]:
			// a scenario body constructs or drives the SUT itself (directly or
			// through a local driver); the checks it contains belong to the
			// scenario it runs, they are not hidden from some other test
		default:
			funcs = append(funcs, fn)
		}
	}
	sort.Slice(funcs, func(i, j int) bool { return funcs[i].Pos() < funcs[j].Pos() })

	for _, fn := range funcs {
		pass.Report(analysis.Diagnostic{
			Pos:      fn.Pos(),
			Category: L4Rule,
			Message:  "assertion helper fails the test outside a Test function; inline the check or return a value for the test to assert",
		})
	}
	return nil, nil
}

// delegatedBodies identifies sinks that are delegated test bodies rather than
// assertion helpers: the shared implementation a TestXxx hands its testing
// handle to in order to run the same scenario under several modes. Two
// signals, both idiomatic:
//
//   - the function follows the lowercase entry-point convention (testClient,
//     benchmarkWithTimeout) and takes a testing handle;
//   - the function is passed as a value to a runner alongside a testing handle
//     (run(t, testClient, ...)).
//
// A helper referenced as a value in a composite literal (a table's check field)
// is not excluded: only call sites that also receive the handle mark a runner.
func delegatedBodies(pass *analysis.Pass, sinks map[*types.Func]classify.SinkProfile) map[*types.Func]bool {
	out := map[*types.Func]bool{}
	for fn := range sinks {
		if isDelegatedName(fn.Name()) && takesTestingHandle(fn) {
			out[fn] = true
		}
	}
	for _, f := range pass.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			handleArg := false
			for _, a := range call.Args {
				if t := pass.TypesInfo.TypeOf(a); t != nil && isTestingHandle(t) {
					handleArg = true
					break
				}
			}
			if !handleArg {
				return true
			}
			for _, a := range call.Args {
				id, ok := stripParens(a).(*ast.Ident)
				if !ok {
					continue
				}
				fn, ok := pass.TypesInfo.Uses[id].(*types.Func)
				if !ok {
					continue
				}
				if _, isSink := sinks[fn]; isSink {
					out[fn] = true
				}
			}
			return true
		})
	}
	return out
}

// scenarioBodies identifies functions that run a scenario rather than merely
// verifying values they were handed: a function that calls a free function of
// the SUT package (constructing or driving the system under test), invokes a
// function value (an injected implementation, the shape of a parameterized
// table body), or calls another local scenario body. Methods on values the
// helper received stay verification: reading a buffer's length or walking a
// list through its accessors inspects the argument.
func scenarioBodies(pass *analysis.Pass, sutPkg *types.Package) map[*types.Func]bool {
	decls := map[*types.Func]*ast.FuncDecl{}
	for _, f := range pass.Files {
		for _, decl := range f.Decls {
			if fd, ok := decl.(*ast.FuncDecl); ok && fd.Body != nil {
				if fn, ok := pass.TypesInfo.Defs[fd.Name].(*types.Func); ok && fn != nil {
					decls[fn] = fd
				}
			}
		}
	}
	sutFreeFunc := func(fn *types.Func) bool {
		sig, ok := fn.Type().(*types.Signature)
		if !ok || sig.Recv() != nil || fn.Pkg() != sutPkg || takesTestingHandle(fn) {
			return false
		}
		// In a white-box test package the SUT and the test helpers share a
		// package; only functions declared in non-test files are the SUT.
		return !strings.HasSuffix(pass.Fset.Position(fn.Pos()).Filename, "_test.go")
	}
	out := map[*types.Func]bool{}
	direct := func(decl *ast.FuncDecl) bool {
		found := false
		ast.Inspect(decl.Body, func(n ast.Node) bool {
			if found {
				return false
			}
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			switch f := stripParens(call.Fun).(type) {
			case *ast.Ident:
				switch obj := pass.TypesInfo.Uses[f].(type) {
				case *types.Var:
					found = true // invoking a function value: a parameterized body
				case *types.Func:
					if sutFreeFunc(obj) {
						found = true // calling into the SUT directly
					}
				}
			case *ast.SelectorExpr:
				if fn, ok := pass.TypesInfo.Uses[f.Sel].(*types.Func); ok && sutFreeFunc(fn) {
					found = true // pkg.Func(...) into the SUT
				}
			}
			return !found
		})
		return found
	}
	for fn, decl := range decls {
		if direct(decl) {
			out[fn] = true
		}
	}
	// Driving the SUT through a local driver is still driving the SUT.
	for changed := true; changed; {
		changed = false
		for fn, decl := range decls {
			if out[fn] {
				continue
			}
			ast.Inspect(decl.Body, func(n ast.Node) bool {
				if out[fn] {
					return false
				}
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				if id, ok := stripParens(call.Fun).(*ast.Ident); ok {
					if callee, ok := pass.TypesInfo.Uses[id].(*types.Func); ok && out[callee] {
						out[fn] = true
						changed = true
						return false
					}
				}
				return true
			})
		}
	}
	return out
}

// isTestRunner reports whether fn is a package-level test entry point the go test
// tool runs directly (TestXxx, BenchmarkXxx, FuzzXxx), which legitimately fails
// the test and is not a helper.
func isTestRunner(fn *types.Func) bool {
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Recv() != nil {
		return false
	}
	name := fn.Name()
	for _, prefix := range []string{"Test", "Benchmark", "Fuzz"} {
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		rest := name[len(prefix):]
		if rest == "" {
			return true // TestMain, and bare Test/Benchmark/Fuzz
		}
		r := rune(rest[0])
		return !(r >= 'a' && r <= 'z')
	}
	return false
}

// isDelegatedName reports whether name follows the lowercase counterpart of the
// entry-point convention: testXxx, benchmarkXxx/benchXxx, fuzzXxx — the idiom
// for the shared body of parameterized tests.
func isDelegatedName(name string) bool {
	for _, prefix := range []string{"test", "benchmark", "bench", "fuzz"} {
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		rest := name[len(prefix):]
		if rest == "" {
			return true
		}
		if r := rune(rest[0]); !(r >= 'a' && r <= 'z') {
			return true
		}
	}
	return false
}

// takesTestingHandle reports whether fn receives a *testing.T/B/F or testing.TB
// parameter.
func takesTestingHandle(fn *types.Func) bool {
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return false
	}
	params := sig.Params()
	for i := 0; i < params.Len(); i++ {
		if isTestingHandle(params.At(i).Type()) {
			return true
		}
	}
	return false
}

// isTestingHandle mirrors the classifier's testing-handle check by resolved
// type identity.
func isTestingHandle(t types.Type) bool {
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

func stripParens(e ast.Expr) ast.Expr {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			return e
		}
		e = p.X
	}
}
