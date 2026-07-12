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
//
// The undeclared-heavy direction only applies in packages that use the naming
// convention at all: mixing marked and unmarked heavy tests is the
// inconsistency the rule exists to catch. A package (like all of the stdlib)
// that never marks intent has not adopted the convention, and its heavy tests
// are not lying about anything.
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
	usesConvention := false
	for _, t := range pm.Tests {
		if declaresIntegration(t) {
			usesConvention = true
			break
		}
	}
	for _, t := range pm.Tests {
		declared := declaresIntegration(t)
		switch {
		case t.Size != model.SizeSmall && !declared && usesConvention:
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

// P4 flags tests that may be skipped when their infrastructure is absent (e.g.
// no Docker): phantom coverage. A suite that reports green while a fraction of
// its tests never ran does not protect what it appears to. Skips that declare a
// suite profile — testing.Short() or a runtime.GOOS/GOARCH platform guard — are
// intentional restrictions, not phantom coverage, and are not reported.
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
		if t.SkipKind == model.SkipInfra {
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
// naming convention: an integration/e2e marker in its test name, file base name,
// or an enclosing e2e/ or integration/ directory. The directory form is the most
// common layout for these suites (shiori keeps them under e2e/, owncast under
// integration_test.go) and reads as a declaration just as an *_e2e_test.go file
// does. (Build tags would be another source; none appear in the tested modules.)
//
// The base name is matched loosely (Contains) so foo_e2e_test.go and
// integration_test.go count, but enclosing directory segments must match the
// marker exactly: an "e2e"/"integration" directory declares intent, while a
// feature package such as "integrations" does not.
func declaresIntegration(t model.TestFunc) bool {
	name := strings.ToLower(t.Name)
	segs := strings.Split(strings.ToLower(filepath.ToSlash(t.File)), "/")
	base := ""
	if len(segs) > 0 {
		base = segs[len(segs)-1]
		segs = segs[:len(segs)-1]
	}
	for _, marker := range []string{"integration", "e2e"} {
		if strings.Contains(name, marker) || strings.Contains(base, marker) {
			return true
		}
		for _, seg := range segs {
			if seg == marker {
				return true
			}
		}
	}
	return false
}
