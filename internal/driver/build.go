package driver

import (
	"go/types"
	"path/filepath"
	"sort"

	"github.com/lautaromei/testscore/internal/classify"
	"github.com/lautaromei/testscore/internal/load"
	"github.com/lautaromei/testscore/internal/model"
	"golang.org/x/tools/go/analysis"
)

// BuildTestModel runs the classifier pipeline over a loaded corpus and assembles
// the module-wide TestModel. It first primes the two module-scoped inputs the
// classifiers read (capability overrides and the consumed-interface set), then
// runs the testmodel analyzer — which pulls in assertsink, sut, capability and
// double through its Requires — and collects the per-package results, relativizing
// file paths against the module root so the output carries no absolute paths.
//
// The returned Results is the raw driver output (per-package results and any
// diagnostics), handy for callers that also run detectors in the same pass.
func BuildTestModel(corpus *load.Corpus) (*model.TestModel, *Results, error) {
	return Analyze(corpus)
}

// Analyze builds the model and optionally runs detectors in the same pass.
func Analyze(corpus *load.Corpus, analyzers ...*analysis.Analyzer) (*model.TestModel, *Results, error) {
	overrides, err := classify.LoadCapabilityOverrides(corpus.Dir)
	if err != nil {
		return nil, nil, err
	}
	classify.Overrides = overrides
	classify.ConsumedInterfaces = BuildConsumedInterfaces(corpus.Pkgs)

	// A first assertsink pass identifies the assertion packages, so the testmodel
	// pass can treat their incidental I/O as infrastructure rather than a test
	// capability. Re-running assertsink is cheap; the costly package load is shared.
	pre, err := Run(corpus.Pkgs, classify.AssertSink)
	if err != nil {
		return nil, nil, err
	}
	classify.AssertionPackages = assertionPackages(pre)

	if len(analyzers) == 0 {
		analyzers = []*analysis.Analyzer{classify.TestModel}
	}
	res, err := Run(corpus.Pkgs, analyzers...)
	if err != nil {
		return nil, nil, err
	}

	tm := assemble(corpus, res)
	return tm, res, nil
}

func assemble(corpus *load.Corpus, res *Results) *model.TestModel {
	module := ""
	var pkgs []model.PkgModel
	for _, p := range corpus.Pkgs {
		if module == "" && p.Module != nil {
			module = p.Module.Path
		}
		r := res.ResultOf[p][classify.TestModel]
		pm, _ := r.(*model.PkgModel)
		if pm == nil || len(pm.Tests) == 0 {
			continue
		}
		for i := range pm.Tests {
			pm.Tests[i].File = relFile(corpus.Dir, pm.Tests[i].File)
		}
		pkgs = append(pkgs, *pm)
	}
	sort.Slice(pkgs, func(i, j int) bool { return pkgs[i].PkgPath < pkgs[j].PkgPath })
	return &model.TestModel{Module: module, Packages: pkgs, Matrix: computeMatrix(pkgs)}
}

// computeMatrix tallies every test into its size x scope cell.
func computeMatrix(pkgs []model.PkgModel) model.Matrix {
	var m model.Matrix
	for _, pm := range pkgs {
		for _, t := range pm.Tests {
			row := &m.Small
			switch t.Size {
			case model.SizeMedium:
				row = &m.Medium
			case model.SizeLarge:
				row = &m.Large
			}
			switch t.Scope {
			case model.ScopeMedium:
				row.Medium++
			case model.ScopeBroad:
				row.Broad++
			default:
				row.Narrow++
			}
		}
	}
	return m
}

// assertionPackages returns the set of packages whose assertsink result is
// non-empty: those that define at least one function that can fail a test.
func assertionPackages(res *Results) map[*types.Package]bool {
	out := map[*types.Package]bool{}
	for p, m := range res.ResultOf {
		if r, ok := m[classify.AssertSink].(map[*types.Func]bool); ok && len(r) > 0 {
			out[p.Types] = true
		}
	}
	return out
}

func relFile(root, file string) string {
	if rel, err := filepath.Rel(root, file); err == nil {
		return filepath.ToSlash(rel)
	}
	return file
}
