// Package driver is a minimal, in-process go/analysis driver. It runs a set of
// analyzers over a set of already-loaded packages and their whole transitive
// dependency closure, in a single process, with a shared fact store — exactly
// what singlechecker/multichecker/unitchecker do internally, re-implemented
// because that machinery lives in an internal package that cannot be imported.
//
// Packages are visited in dependency order (imports before importers) and, per
// package, analyzers are visited in Requires order, so that every Fact an
// analyzer imports has already been exported by an earlier pass. Facts are held
// in one store keyed by the go/types object they annotate; because a single
// packages.Load shares type objects across the import graph, a Fact exported
// while analyzing a dependency is found again by ImportObjectFact when analyzing
// an importer.
package driver

import (
	"fmt"
	"go/token"
	"go/types"
	"reflect"
	"sort"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/packages"
)

// Diagnostic is a diagnostic reported by an analyzer, tagged with its package
// and analyzer for later canonical ordering.
type Diagnostic struct {
	Pkg      *packages.Package
	Analyzer *analysis.Analyzer
	Pos      token.Pos
	Category string
	Message  string
}

// Results holds the per-package analyzer results and every reported diagnostic.
type Results struct {
	ResultOf    map[*packages.Package]map[*analysis.Analyzer]any
	Diagnostics []Diagnostic
}

// Run executes analyzers (and their transitive Requires) over pkgs and their
// whole dependency closure. Results for every analyzed package are returned;
// callers typically read only the results of the packages they passed in.
func Run(pkgs []*packages.Package, analyzers ...*analysis.Analyzer) (*Results, error) {
	order := topoAnalyzers(analyzers)
	pkgOrder := topoPackages(pkgs)

	objFacts := map[objFactKey]analysis.Fact{}
	pkgFacts := map[pkgFactKey]analysis.Fact{}
	resultOf := map[*packages.Package]map[*analysis.Analyzer]any{}
	var diags []Diagnostic

	for _, p := range pkgOrder {
		if len(p.Syntax) == 0 || p.TypesInfo == nil || p.Types == nil {
			continue // nothing to analyze (e.g. "unsafe")
		}
		resultOf[p] = map[*analysis.Analyzer]any{}
		for _, a := range order {
			pass := &analysis.Pass{
				Analyzer:     a,
				Fset:         p.Fset,
				Files:        p.Syntax,
				OtherFiles:   p.OtherFiles,
				IgnoredFiles: p.IgnoredFiles,
				Pkg:          p.Types,
				TypesInfo:    p.TypesInfo,
				TypesSizes:   p.TypesSizes,
				ResultOf:     resultOf[p],
				Module:       moduleOf(p),
			}
			pass.Report = func(d analysis.Diagnostic) {
				diags = append(diags, Diagnostic{
					Pkg: p, Analyzer: a, Pos: d.Pos, Category: d.Category, Message: d.Message,
				})
			}
			pass.ExportObjectFact = func(obj types.Object, fact analysis.Fact) {
				objFacts[objFactKey{obj, reflect.TypeOf(fact)}] = fact
			}
			pass.ImportObjectFact = func(obj types.Object, ptr analysis.Fact) bool {
				stored, ok := objFacts[objFactKey{obj, reflect.TypeOf(ptr)}]
				if !ok {
					return false
				}
				reflect.ValueOf(ptr).Elem().Set(reflect.ValueOf(stored).Elem())
				return true
			}
			pass.ExportPackageFact = func(fact analysis.Fact) {
				pkgFacts[pkgFactKey{p.Types, reflect.TypeOf(fact)}] = fact
			}
			pass.ImportPackageFact = func(pkg *types.Package, ptr analysis.Fact) bool {
				stored, ok := pkgFacts[pkgFactKey{pkg, reflect.TypeOf(ptr)}]
				if !ok {
					return false
				}
				reflect.ValueOf(ptr).Elem().Set(reflect.ValueOf(stored).Elem())
				return true
			}
			pass.AllObjectFacts = func() []analysis.ObjectFact { return allObjectFacts(objFacts) }
			pass.AllPackageFacts = func() []analysis.PackageFact { return allPackageFacts(pkgFacts) }

			res, err := a.Run(pass)
			if err != nil {
				return nil, fmt.Errorf("analyzer %s on %s: %w", a.Name, p.ID, err)
			}
			resultOf[p][a] = res
		}
	}

	return &Results{ResultOf: resultOf, Diagnostics: diags}, nil
}

type objFactKey struct {
	obj types.Object
	typ reflect.Type
}

type pkgFactKey struct {
	pkg *types.Package
	typ reflect.Type
}

func moduleOf(p *packages.Package) *analysis.Module {
	if p.Module == nil {
		return nil
	}
	return &analysis.Module{
		Path:      p.Module.Path,
		Version:   p.Module.Version,
		GoVersion: p.Module.GoVersion,
	}
}

// topoAnalyzers returns the transitive Requires closure of analyzers in an order
// where every analyzer appears after all of its Requires.
func topoAnalyzers(analyzers []*analysis.Analyzer) []*analysis.Analyzer {
	var order []*analysis.Analyzer
	seen := map[*analysis.Analyzer]bool{}
	var visit func(a *analysis.Analyzer)
	visit = func(a *analysis.Analyzer) {
		if seen[a] {
			return
		}
		seen[a] = true
		for _, req := range a.Requires {
			visit(req)
		}
		order = append(order, a)
	}
	for _, a := range analyzers {
		visit(a)
	}
	return order
}

// topoPackages returns the transitive import closure of pkgs in dependency order
// (a package appears after every package it imports). Iteration is deterministic:
// initial packages and each package's imports are visited in sorted ID order.
func topoPackages(pkgs []*packages.Package) []*packages.Package {
	var order []*packages.Package
	seen := map[*packages.Package]bool{}
	var visit func(p *packages.Package)
	visit = func(p *packages.Package) {
		if seen[p] {
			return
		}
		seen[p] = true
		var imps []*packages.Package
		for _, imp := range p.Imports {
			imps = append(imps, imp)
		}
		sort.Slice(imps, func(i, j int) bool { return imps[i].ID < imps[j].ID })
		for _, imp := range imps {
			visit(imp)
		}
		order = append(order, p)
	}
	roots := append([]*packages.Package(nil), pkgs...)
	sort.Slice(roots, func(i, j int) bool { return roots[i].ID < roots[j].ID })
	for _, p := range roots {
		visit(p)
	}
	return order
}

func allObjectFacts(m map[objFactKey]analysis.Fact) []analysis.ObjectFact {
	out := make([]analysis.ObjectFact, 0, len(m))
	for k, f := range m {
		out = append(out, analysis.ObjectFact{Object: k.obj, Fact: f})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Object.Pos() < out[j].Object.Pos()
	})
	return out
}

func allPackageFacts(m map[pkgFactKey]analysis.Fact) []analysis.PackageFact {
	out := make([]analysis.PackageFact, 0, len(m))
	for k, f := range m {
		out = append(out, analysis.PackageFact{Package: k.pkg, Fact: f})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Package.Path() < out[j].Package.Path()
	})
	return out
}
