// Package load wraps go/packages to load a module's packages with test
// variants normalized to a single, deterministic set.
package load

import (
	"fmt"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

// Corpus is the normalized result of loading a module.
type Corpus struct {
	Dir  string              // root of the analyzed module
	Pkgs []*packages.Package // sorted by ID, deduplicated
}

const loadMode = packages.NeedName |
	packages.NeedFiles |
	packages.NeedSyntax |
	packages.NeedTypes |
	packages.NeedTypesInfo |
	packages.NeedImports |
	packages.NeedDeps |
	packages.NeedModule

// Load type-checks the packages matched by patterns rooted at dir and returns
// them with the redundant test variants removed.
//
// With Tests: true, a package foo with tests yields up to four variants:
//   - foo                 (compiled without its tests)
//   - foo [foo.test]      (foo recompiled with its internal _test.go files)
//   - foo_test [foo.test] (the external test package)
//   - foo.test            (the synthetic test-binary main)
//
// We drop the synthetic .test main, keep the bracketed variants (they carry the
// test syntax), and drop the bare foo when a bracketed variant of the same
// PkgPath exists.
func Load(dir string, patterns ...string) (*Corpus, error) {
	return LoadWithTags(dir, "", patterns...)
}

// LoadWithTags is Load with an explicit build-tag constraint. buildTags is the
// value of `go build -tags` (comma- or space-separated, e.g. "unit,integration").
// When empty it behaves exactly like Load. It exists because projects routinely
// guard whole test suites behind a tag (`//go:build unit`); without matching that
// tag go/packages excludes those _test.go files and the analysis sees no tests.
func LoadWithTags(dir, buildTags string, patterns ...string) (*Corpus, error) {
	cfg := &packages.Config{
		Mode:  loadMode,
		Tests: true,
		Dir:   dir,
	}
	if strings.TrimSpace(buildTags) != "" {
		cfg.BuildFlags = []string{"-tags=" + buildTags}
	}
	pkgs, err := packages.Load(cfg, patterns...)
	if err != nil {
		return nil, fmt.Errorf("load %q: %w", dir, err)
	}

	pkgs = normalize(pkgs)

	return &Corpus{Dir: dir, Pkgs: pkgs}, nil
}

func normalize(pkgs []*packages.Package) []*packages.Package {
	// A bracketed variant has an ID of the form "<pkgpath> [<testbinary>]",
	// so its ID differs from its PkgPath. Collect the PkgPaths that have such
	// a variant; the bare (ID == PkgPath) package is then redundant.
	hasVariant := make(map[string]bool)
	for _, p := range pkgs {
		if isSyntheticTestMain(p) {
			continue
		}
		if p.ID != p.PkgPath {
			hasVariant[p.PkgPath] = true
		}
	}

	out := pkgs[:0]
	for _, p := range pkgs {
		if isSyntheticTestMain(p) {
			continue
		}
		if p.ID == p.PkgPath && hasVariant[p.PkgPath] {
			continue // bare package superseded by its bracketed variant
		}
		out = append(out, p)
	}

	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// isSyntheticTestMain reports whether p is the generated foo.test binary.
func isSyntheticTestMain(p *packages.Package) bool {
	return strings.HasSuffix(p.PkgPath, ".test") ||
		(p.Name == "main" && strings.HasSuffix(p.ID, ".test"))
}
