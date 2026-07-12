package report

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"go/ast"
	"go/format"
	"go/token"
	"path/filepath"
	"runtime"
	"sort"

	"github.com/lautaromei/testscore/internal/driver"
	"github.com/lautaromei/testscore/internal/load"
	"github.com/lautaromei/testscore/internal/model"
	"github.com/lautaromei/testscore/internal/score"
	"golang.org/x/tools/go/packages"
)

func relFile(root, file string) string {
	rel, err := filepath.Rel(root, file)
	if err != nil {
		return filepath.ToSlash(file)
	}
	return filepath.ToSlash(rel)
}

const ToolVersion = "0.2.0"

// Build converts raw analyzer diagnostics into the canonical public report.
func Build(corpus *load.Corpus, tm *model.TestModel, results *driver.Results, cfg score.Config, checksum string) model.Report {
	requested := make(map[*packages.Package]bool, len(corpus.Pkgs))
	for _, p := range corpus.Pkgs {
		requested[p] = true
	}
	findings := make([]model.Finding, 0, len(results.Diagnostics))
	for _, d := range results.Diagnostics {
		if !requested[d.Pkg] {
			// The driver analyzes the whole transitive dependency closure (Facts
			// must propagate through it), but a detector that reads a classifier
			// result directly instead of going through TestModel's per-package
			// Tests loop (as L8 does) has no built-in reason to skip a
			// dependency's own code. A user never asked their dependencies —
			// stdlib, vendored packages — to be scored.
			continue
		}
		pos := d.Pkg.Fset.Position(d.Pos)
		file := relFile(corpus.Dir, pos.Filename)
		fnName, body := containingFunc(d.Pkg.Fset, d.Pkg.Syntax, d.Pos)
		testName, size := containingTest(tm, d.Pkg.PkgPath, file, pos.Line)
		findings = append(findings, model.Finding{
			Rule: d.Category, Severity: cfg.Rule(d.Category).Severity, PkgPath: d.Pkg.PkgPath,
			File: file, Line: pos.Line, TestName: testName, Size: size, Message: d.Message,
			Fingerprint: fingerprint(d.Category, file, fnName, body),
		})
	}
	sort.Slice(findings, func(i, j int) bool {
		a, b := findings[i], findings[j]
		if a.PkgPath != b.PkgPath {
			return a.PkgPath < b.PkgPath
		}
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Rule != b.Rule {
			return a.Rule < b.Rule
		}
		return a.Message < b.Message
	})
	scores, worst := score.ModuleScores(tm, findings, cfg)
	scores = score.ApplyAnchors(scores, cfg.Anchors)
	return model.Report{ToolVersion: ToolVersion, GoVersion: runtime.Version(), ConfigChecksum: checksum,
		Scores: scores, Overall: score.OverallScore(scores, cfg), WorstPackages: worst, Confidence: score.ConfidenceFor(cfg),
		MockUsage: score.MockUsageScore(tm, cfg), MockLogicBlocks: mockLogicBlocks(tm), Findings: findings, Matrix: tm.Matrix}
}

// mockLogicBlocks sums the logic-bearing expectation closures across every test
// in the module — the graver mock smell, reported next to the mock-usage score.
func mockLogicBlocks(tm *model.TestModel) int {
	total := 0
	for _, pkg := range tm.Packages {
		for _, t := range pkg.Tests {
			total += t.MockLogicBlocks
		}
	}
	return total
}

func JSON(r model.Report) ([]byte, error) {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func fingerprint(rule, file, fn, body string) string {
	h := sha256.Sum256([]byte(rule + "\x00" + file + "\x00" + fn + "\x00" + body))
	return hex.EncodeToString(h[:8])
}

func containingFunc(fset *token.FileSet, files []*ast.File, pos token.Pos) (string, string) {
	for _, file := range files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || pos < fn.Pos() || pos > fn.End() {
				continue
			}
			var b bytes.Buffer
			_ = format.Node(&b, fset, fn.Body)
			return fn.Name.Name, b.String()
		}
	}
	return "", ""
}

func containingTest(tm *model.TestModel, pkgPath, file string, line int) (string, string) {
	bestLine, name, size := -1, "", model.SizeSmall
	for _, p := range tm.Packages {
		if p.PkgPath != pkgPath {
			continue
		}
		for _, t := range p.Tests {
			if t.File == file && t.Line <= line && t.Line > bestLine {
				bestLine, name, size = t.Line, t.Name, t.Size
			}
		}
	}
	return name, size
}
