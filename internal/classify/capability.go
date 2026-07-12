package classify

import (
	"go/ast"
	"go/token"
	"go/types"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// CapSet is a bitset of runtime capabilities a function can reach transitively.
type CapSet uint16

const (
	CapNet      CapSet = 1 << iota // non-loopback network
	CapLoopback                    // httptest.Server, explicit localhost
	CapFS                          // filesystem outside t.TempDir/testdata
	CapProc                        // os/exec, child processes
	CapEnv                         // os.Getenv and friends
	CapSleep                       // time.Sleep
	CapDB                          // database/sql and drivers
)

var capOrder = []struct {
	bit  CapSet
	name string
}{
	{CapNet, "Net"},
	{CapLoopback, "Loopback"},
	{CapFS, "FS"},
	{CapProc, "Proc"},
	{CapEnv, "Env"},
	{CapSleep, "Sleep"},
	{CapDB, "DB"},
}

// String renders the set as sorted, "|"-joined capability names for stable output.
func (c CapSet) String() string {
	var names []string
	for _, e := range capOrder {
		if c&e.bit != 0 {
			names = append(names, e.name)
		}
	}
	return strings.Join(names, "|")
}

// Names returns the capability names in the canonical fixed order.
func (c CapSet) Names() []string {
	var names []string
	for _, e := range capOrder {
		if c&e.bit != 0 {
			names = append(names, e.name)
		}
	}
	return names
}

// HasCapability is a transitive Fact over *types.Func: the function reaches at
// least one stdlib I/O root, directly or through another classified function.
type HasCapability struct{ Caps CapSet }

func (*HasCapability) AFact() {}

func (f *HasCapability) String() string { return "caps=" + f.Caps.String() }

// Capability classifies functions by the I/O capabilities they can reach. The
// only a-priori knowledge is the stdlib root table below (axioms); everything
// else is derived by transitive propagation via Facts, like the printf analyzer.
var Capability = &analysis.Analyzer{
	Name:       "capability",
	Doc:        "classifies functions by transitively reachable I/O capabilities via Facts",
	Run:        runCapability,
	FactTypes:  []analysis.Fact{new(HasCapability)},
	ResultType: reflect.TypeOf(map[*types.Func]CapSet(nil)),
}

// Overrides maps an import path to the capabilities of every function in that
// package. It is the escape hatch for opaque dependencies (CGO, syscall-heavy)
// whose source go/analysis cannot classify transitively. The driver populates it
// once from capability_overrides.yaml before analysis; it is read-only during Run.
var Overrides map[string]CapSet

// root is one stdlib capability boundary: a package-level function (recv == "")
// or a method on a named type (recv == type name). This is the single permitted
// data table; stdlib I/O boundaries are the axioms of the system.
type root struct {
	pkg  string
	recv string
	name string
	cap  CapSet
}

var roots = []root{
	{"database/sql", "", "Open", CapDB},
	{"database/sql", "", "OpenDB", CapDB},
	{"net", "", "Dial", CapNet},
	{"net", "", "DialTimeout", CapNet},
	{"net", "", "Listen", CapNet},
	{"net/http", "", "Get", CapNet},
	{"net/http", "", "Head", CapNet},
	{"net/http", "", "Post", CapNet},
	{"net/http", "", "PostForm", CapNet},
	{"net/http", "Client", "Do", CapNet},
	{"net/http", "Client", "Get", CapNet},
	{"net/http", "Client", "Head", CapNet},
	{"net/http", "Client", "Post", CapNet},
	{"net/http", "Client", "PostForm", CapNet},
	{"net/http/httptest", "", "NewServer", CapLoopback},
	{"net/http/httptest", "", "NewTLSServer", CapLoopback},
	{"os", "", "Create", CapFS},
	{"os", "", "Mkdir", CapFS},
	{"os", "", "MkdirAll", CapFS},
	{"os", "", "MkdirTemp", CapFS},
	{"os", "", "Open", CapFS},
	{"os", "", "OpenFile", CapFS},
	{"os", "", "ReadFile", CapFS},
	{"os", "", "Remove", CapFS},
	{"os", "", "RemoveAll", CapFS},
	{"os", "", "WriteFile", CapFS},
	{"os", "", "Getenv", CapEnv},
	{"os", "", "LookupEnv", CapEnv},
	{"os/exec", "", "Command", CapProc},
	{"os/exec", "", "CommandContext", CapProc},
	{"time", "", "Sleep", CapSleep},
}

func init() {
	sort.Slice(roots, func(i, j int) bool {
		if roots[i].pkg != roots[j].pkg {
			return roots[i].pkg < roots[j].pkg
		}
		if roots[i].recv != roots[j].recv {
			return roots[i].recv < roots[j].recv
		}
		return roots[i].name < roots[j].name
	})
}

func runCapability(pass *analysis.Pass) (any, error) {
	localFuncs := map[*types.Func]*ast.FuncDecl{}
	safeVars := map[*types.Func]map[types.Object]bool{}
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
			safeVars[fn] = collectSafeVars(pass, fd.Body)
			order = append(order, fn)
		}
	}

	caps := map[*types.Func]CapSet{}
	for changed := true; changed; {
		changed = false
		for _, fn := range order {
			got := stepCaps(pass, localFuncs[fn].Body, safeVars[fn], caps)
			if got&^caps[fn] != 0 {
				caps[fn] |= got
				changed = true
			}
		}
	}

	for _, fn := range order {
		if caps[fn] != 0 {
			pass.ExportObjectFact(fn, &HasCapability{Caps: caps[fn]})
		}
	}
	return caps, nil
}

// stepCaps returns the capabilities reachable from body in one propagation step:
// stdlib roots matched directly at the call site (with the FS exception applied)
// plus the accumulated caps of any callee known locally or via an imported Fact.
//
// A call that matches a root is never also treated as a Fact-propagation callee:
// the direct match already accounts for it and honors the t.TempDir/testdata
// exception, which an imported Fact on the stdlib function would bypass.
func stepCaps(pass *analysis.Pass, body *ast.BlockStmt, safe map[types.Object]bool, local map[*types.Func]CapSet) CapSet {
	var acc CapSet
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if rc, matched := matchRoot(pass.TypesInfo, call); matched {
			if rc&CapFS != 0 && isSafeFSArg(pass, call, safe) {
				rc &^= CapFS
			}
			acc |= rc
			return true
		}
		callee := calleeFunc(pass.TypesInfo, call)
		if callee != nil && !isTestingInfra(callee) {
			acc |= local[callee]
			var f HasCapability
			if pass.ImportObjectFact(callee, &f) {
				acc |= stripForeignSleep(f.Caps, callee, modulePathOfPass(pass))
			}
			if callee.Pkg() != nil {
				acc |= Overrides[callee.Pkg().Path()]
			}
		}
		return true
	})
	return acc
}

// stripForeignSleep drops CapSleep from capabilities imported from a package
// outside the analyzed module. A sleep buried inside a dependency's own
// implementation (an httptest.Server draining connections on Close, for one)
// is not a wait the test author wrote or could replace with a condition; only
// sleeps reached through the module's own code — or called directly — are the
// test's smell. Same-package propagation is unaffected: it flows through the
// local map, not Facts.
func stripForeignSleep(caps CapSet, callee *types.Func, modulePath string) CapSet {
	if caps&CapSleep == 0 || callee.Pkg() == nil {
		return caps
	}
	// Without a module (GOPATH mode, GOROOT) or inside the std packaging
	// artifact there is no ownership boundary to share sleeps across: each
	// package keeps only its own. net/http's tests do not own httptest's
	// internals any more than a user module does.
	if modulePath == "" || modulePath == "std" {
		return caps &^ CapSleep
	}
	p := callee.Pkg().Path()
	if p == modulePath || strings.HasPrefix(p, modulePath+"/") {
		return caps
	}
	return caps &^ CapSleep
}

// modulePathOfPass mirrors testmodel's modulePathOf for the capability pass.
func modulePathOfPass(pass *analysis.Pass) string {
	if pass.Module != nil {
		return pass.Module.Path
	}
	return ""
}

func matchRoot(info *types.Info, call *ast.CallExpr) (CapSet, bool) {
	obj := calleeObject(info, call)
	fn, ok := obj.(*types.Func)
	if !ok {
		return 0, false
	}
	pkg, recv, name := funcIdentity(fn)
	for _, r := range roots {
		if r.pkg == pkg && r.recv == recv && r.name == name {
			rc := r.cap
			if rc&CapNet != 0 && hasLoopbackArg(info, call) {
				rc = (rc &^ CapNet) | CapLoopback
			}
			return rc, true
		}
	}
	return 0, false
}

// isTestingInfra reports whether fn belongs to the stdlib testing package. Its
// internals (TempDir does filesystem work, for one) are test-harness plumbing,
// not capabilities the test itself exercises, so their Facts must not propagate.
func isTestingInfra(fn *types.Func) bool {
	return fn.Pkg() != nil && fn.Pkg().Path() == "testing"
}

func funcIdentity(fn *types.Func) (pkg, recv, name string) {
	if fn.Pkg() != nil {
		pkg = fn.Pkg().Path()
	}
	if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
		t := sig.Recv().Type()
		if p, ok := t.(*types.Pointer); ok {
			t = p.Elem()
		}
		if named, ok := t.(*types.Named); ok {
			recv = named.Obj().Name()
			if named.Obj().Pkg() != nil {
				pkg = named.Obj().Pkg().Path()
			}
		}
	}
	return pkg, recv, fn.Name()
}

// hasLoopbackArg reports whether a network root call explicitly targets the
// local host: an address argument containing a loopback literal (127.0.0.1,
// [::1], localhost) anywhere in its expression, derived from the Addr() of a
// listener the test owns (net.Dial("tcp", ln.Addr().String())), or the URL
// field of an httptest.Server/TLS server the test started (http.Get(ts.URL)).
// Such a call is CapLoopback — a self-contained local server — not the open
// network. An address that arrives opaquely (a parameter, a config value)
// stays CapNet.
func hasLoopbackArg(info *types.Info, call *ast.CallExpr) bool {
	loopback := false
	for _, arg := range call.Args {
		ast.Inspect(arg, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.BasicLit:
				if x.Kind != token.STRING {
					return true
				}
				s, err := strconv.Unquote(x.Value)
				if err != nil {
					return true
				}
				if strings.Contains(s, "127.0.0.1") || strings.Contains(s, "[::1]") || strings.HasPrefix(s, "localhost") {
					loopback = true
				}
			case *ast.CallExpr:
				if sel, ok := unparen(x.Fun).(*ast.SelectorExpr); ok && sel.Sel.Name == "Addr" && len(x.Args) == 0 {
					if fn, ok := info.Uses[sel.Sel].(*types.Func); ok && fn.Pkg() != nil && fn.Pkg().Path() == "net" {
						loopback = true // the test dials its own listener's address
					}
				}
			case *ast.SelectorExpr:
				if x.Sel.Name == "URL" && isHTTPTestServerType(info.TypeOf(x.X)) {
					loopback = true // ts.URL: the test's own httptest server, not the open network
				}
			}
			return !loopback
		})
		if loopback {
			return true
		}
	}
	return false
}

// isHTTPTestServerType reports whether t is httptest.Server or *httptest.Server:
// the type of both httptest.NewServer and httptest.NewTLSServer's result, so a
// single check covers the plain and TLS variants alike.
func isHTTPTestServerType(t types.Type) bool {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj.Pkg() != nil && obj.Pkg().Path() == "net/http/httptest" && obj.Name() == "Server"
}

// isSafeFSArg reports whether the path argument (arg 0) of an FS root call comes
// from t.TempDir() or a literal under testdata/, resolving local variables.
func isSafeFSArg(pass *analysis.Pass, call *ast.CallExpr, safe map[types.Object]bool) bool {
	if len(call.Args) == 0 {
		return false
	}
	return exprIsSafePath(pass, call.Args[0], safe)
}

func collectSafeVars(pass *analysis.Pass, body *ast.BlockStmt) map[types.Object]bool {
	safe := map[types.Object]bool{}
	// Two passes so a var assigned from a later-declared safe var still resolves.
	for i := 0; i < 2; i++ {
		ast.Inspect(body, func(n ast.Node) bool {
			as, ok := n.(*ast.AssignStmt)
			if !ok || len(as.Lhs) != len(as.Rhs) {
				return true
			}
			for k, lhs := range as.Lhs {
				id, ok := lhs.(*ast.Ident)
				if !ok {
					continue
				}
				obj := pass.TypesInfo.ObjectOf(id)
				if obj == nil {
					continue
				}
				if exprIsSafePath(pass, as.Rhs[k], safe) {
					safe[obj] = true
				}
			}
			return true
		})
	}
	return safe
}

func exprIsSafePath(pass *analysis.Pass, e ast.Expr, safe map[types.Object]bool) bool {
	switch x := unparen(e).(type) {
	case *ast.BasicLit:
		if x.Kind != token.STRING {
			return false
		}
		s, err := strconv.Unquote(x.Value)
		if err != nil {
			return false
		}
		return s == "testdata" || strings.HasPrefix(s, "testdata/")
	case *ast.Ident:
		obj := pass.TypesInfo.ObjectOf(x)
		return obj != nil && safe[obj]
	case *ast.CallExpr:
		if isTempDirCall(pass.TypesInfo, x) {
			return true
		}
		if isJoinCall(pass.TypesInfo, x) && len(x.Args) > 0 {
			return exprIsSafePath(pass, x.Args[0], safe)
		}
		return false
	case *ast.BinaryExpr:
		if x.Op == token.ADD {
			return exprIsSafePath(pass, x.X, safe) || exprIsSafePath(pass, x.Y, safe)
		}
		return false
	}
	return false
}

// isTempDirCall reports whether call is t.TempDir() on a testing handle. TempDir
// is promoted from testing.common, so the receiver is read at the call site.
func isTempDirCall(info *types.Info, call *ast.CallExpr) bool {
	sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	seln := info.Selections[sel]
	if seln == nil || seln.Kind() != types.MethodVal {
		return false
	}
	return seln.Obj().Name() == "TempDir" && isTestingHandleType(seln.Recv())
}

func isJoinCall(info *types.Info, call *ast.CallExpr) bool {
	fn, ok := calleeObject(info, call).(*types.Func)
	if !ok || fn.Name() != "Join" || fn.Pkg() == nil {
		return false
	}
	p := fn.Pkg().Path()
	return p == "path/filepath" || p == "path"
}
