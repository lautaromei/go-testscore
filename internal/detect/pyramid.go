package detect

import (
	"path/filepath"
	"strings"

	"github.com/lautaromei/testscore/internal/classify"
	"github.com/lautaromei/testscore/internal/model"
	"golang.org/x/tools/go/analysis"
)

// Rule ids (and diagnostic Categories) for the pyramid detectors.
const (
	P2Rule = "narrow-large"
	P3Rule = "intent-mismatch"
	P4Rule = "phantom-skip"
)

// P2 flags the invalid quadrant narrow x large: a unit-scoped test (its
// collaborators are all doubles, no real layers, no adapter entry) that
// nonetheless reaches non-loopback network. That is a unit test forced to depend
// on Docker or the network — the exact pain of standing up heavy dependencies for
// a test that should not need them.
var P2 = &analysis.Analyzer{
	Name:     "p2narrowlarge",
	Doc:      "P2: a narrow-scope test requires large (networked) infrastructure",
	Requires: []*analysis.Analyzer{classify.TestModel},
	Run:      runP2,
}

func runP2(pass *analysis.Pass) (any, error) {
	pm := pkgModel(pass)
	if pm == nil {
		return nil, nil
	}
	for _, t := range pm.Tests {
		if t.Size == model.SizeLarge && t.Scope == model.ScopeNarrow {
			pass.Report(analysis.Diagnostic{
				Pos:      t.Pos,
				Category: P2Rule,
				Message:  "narrow-scope test requires large infrastructure (network); a unit test should not depend on real network or containers",
			})
		}
	}
	return nil, nil
}

// P3 flags a mismatch between a test's declared intent (its file name / test name
// convention) and its detected size. A heavy test (medium or large) in a file that
// is not marked integration/e2e is an undeclared integration test; a test declared
// integration that is detected small and does not even guard on infrastructure has
// a name that lies. (The declared-heavy-but-detected-light direction is guarded by
// CondSkip, because a test that conditionally skips without its infra is genuinely
// infra-dependent even when the capability of an opaque dependency like
// testcontainers cannot be classified from source.)
var P3 = &analysis.Analyzer{
	Name:     "p3intent",
	Doc:      "P3: a test's declared intent disagrees with its detected size",
	Requires: []*analysis.Analyzer{classify.TestModel},
	Run:      runP3,
}

func runP3(pass *analysis.Pass) (any, error) {
	pm := pkgModel(pass)
	if pm == nil {
		return nil, nil
	}
	for _, t := range pm.Tests {
		declared := declaresIntegration(t)
		switch {
		case t.Size != model.SizeSmall && !declared:
			pass.Report(analysis.Diagnostic{
				Pos:      t.Pos,
				Category: P3Rule,
				Message:  "test reaches real infrastructure but is not marked integration/e2e; the classification is hidden",
			})
		case t.Size == model.SizeSmall && declared && !t.CondSkip:
			pass.Report(analysis.Diagnostic{
				Pos:      t.Pos,
				Category: P3Rule,
				Message:  "test is declared integration/e2e but is detected small and does not guard on infrastructure; the name may mislead",
			})
		}
	}
	return nil, nil
}

// P4 flags tests that may be skipped conditionally (e.g. when Docker is absent):
// phantom coverage. A suite that reports green while a fraction of its tests never
// ran does not protect what it appears to. The per-package skip rate is an
// aggregate for the reporting layer; here each such test is flagged individually.
var P4 = &analysis.Analyzer{
	Name:     "p4phantomskip",
	Doc:      "P4: a test may be skipped conditionally (phantom coverage)",
	Requires: []*analysis.Analyzer{classify.TestModel},
	Run:      runP4,
}

func runP4(pass *analysis.Pass) (any, error) {
	pm := pkgModel(pass)
	if pm == nil {
		return nil, nil
	}
	for _, t := range pm.Tests {
		if t.CondSkip {
			pass.Report(analysis.Diagnostic{
				Pos:      t.Pos,
				Category: P4Rule,
				Message:  "test may be skipped when infrastructure is absent; it is phantom coverage in a suite that reports green without it",
			})
		}
	}
	return nil, nil
}

// declaresIntegration reports whether a test declares heavy intent through the Go
// naming convention: an integration/e2e marker in its file base name or test name.
// (Build tags would be another source; the corpus uses neither, and none appear in
// the tested modules.)
func declaresIntegration(t model.TestFunc) bool {
	base := strings.ToLower(filepath.Base(t.File))
	name := strings.ToLower(t.Name)
	for _, marker := range []string{"integration", "e2e"} {
		if strings.Contains(base, marker) || strings.Contains(name, marker) {
			return true
		}
	}
	return false
}
