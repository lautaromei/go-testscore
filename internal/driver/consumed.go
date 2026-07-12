package driver

import (
	"go/types"
	"sort"

	"golang.org/x/tools/go/packages"
)

var errorInterface = types.Universe.Lookup("error").Type().Underlying().(*types.Interface)

// BuildConsumedInterfaces collects every non-empty interface used as a parameter
// of an exported function in a non-test package of the module, across the whole
// import closure of pkgs. It is the module-wide set the double classifier needs:
// a double's package (e.g. apptest) need not import the package that consumes the
// interface (e.g. auctions), so per-package import scanning alone misses it.
//
// The result is deduplicated by interface identity and ordered deterministically
// (packages by path, then each package's scope names, which types already sorts).
func BuildConsumedInterfaces(pkgs []*packages.Package) []*types.Interface {
	modulePath := ""
	for _, p := range pkgs {
		if p.Module != nil {
			modulePath = p.Module.Path
			break
		}
	}
	if modulePath == "" {
		return nil
	}

	closure := topoPackages(pkgs)

	// Deterministic package order: by import path.
	var mods []*packages.Package
	for _, p := range closure {
		if p.Types == nil || p.Module == nil || p.Module.Path != modulePath {
			continue
		}
		if isTestPackage(p) {
			continue
		}
		mods = append(mods, p)
	}
	sort.Slice(mods, func(i, j int) bool { return mods[i].Types.Path() < mods[j].Types.Path() })

	seen := map[*types.Interface]bool{}
	var out []*types.Interface
	for _, p := range mods {
		scope := p.Types.Scope()
		for _, name := range scope.Names() { // already sorted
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
				iface, ok := params.At(i).Type().Underlying().(*types.Interface)
				if !ok || iface.NumMethods() == 0 || seen[iface] {
					continue
				}
				if types.Identical(iface, errorInterface) {
					continue // every error implements it; errors are not doubles
				}
				seen[iface] = true
				out = append(out, iface)
			}
		}
	}
	return out
}

// isTestPackage reports whether p is a test variant: an external *_test package,
// or the synthetic test binary. Bracketed internal test variants keep the plain
// package name, so they are treated as normal module packages here.
func isTestPackage(p *packages.Package) bool {
	name := p.Types.Name()
	if len(name) >= 5 && name[len(name)-5:] == "_test" {
		return true
	}
	if p.Name == "main" {
		return true
	}
	return false
}
