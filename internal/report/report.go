package report

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"go/ast"
	"go/format"
	"go/token"
	"math"
	"path/filepath"
	"runtime"
	"sort"

	"github.com/lautaromei/testscore/internal/driver"
	"github.com/lautaromei/testscore/internal/load"
	"github.com/lautaromei/testscore/internal/model"
	"github.com/lautaromei/testscore/internal/score"
)

func relFile(root, file string) string {
	rel, err := filepath.Rel(root, file)
	if err != nil {
		return filepath.ToSlash(file)
	}
	return filepath.ToSlash(rel)
}

const ToolVersion = "0.1.0"

// Build converts raw analyzer diagnostics into the canonical public report.
func Build(corpus *load.Corpus, tm *model.TestModel, results *driver.Results, cfg score.Config, checksum string) model.Report {
	findings := make([]model.Finding, 0, len(results.Diagnostics))
	for _, d := range results.Diagnostics {
		pos := d.Pkg.Fset.Position(d.Pos)
		file := relFile(corpus.Dir, pos.Filename)
		fnName, body := containingFunc(d.Pkg.Fset, d.Pkg.Syntax, d.Pos)
		testName, size := containingTest(tm, d.Pkg.PkgPath, file, pos.Line)
		findings = append(findings, model.Finding{
			Rule: d.Category, Severity: cfg.SeverityFor(size), PkgPath: d.Pkg.PkgPath,
			File: file, Line: pos.Line, TestName: testName, Message: d.Message,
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
	return model.Report{ToolVersion: ToolVersion, GoVersion: runtime.Version(), ConfigChecksum: checksum,
		Scores: calculateScores(tm, findings, cfg), Findings: findings, Matrix: tm.Matrix}
}

func JSON(r model.Report) ([]byte, error) {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func calculateScores(tm *model.TestModel, fs []model.Finding, cfg score.Config) model.Scores {
	tests := 0
	for _, p := range tm.Packages {
		tests += len(p.Tests)
	}
	if tests == 0 {
		tests = 1
	}
	vals := [5]float64{100, 100, 100, 100, 100}
	for _, f := range fs {
		i := 4
		switch f.Rule {
		case "interaction-ratio":
			i = 0
		case "error-string-compare":
			i = 1
		case "assertion-helper":
			i = 2
		case "sleep-in-test":
			i = 3
		}
		vals[i] -= cfg.Weight(f.Rule) / float64(tests)
	}
	for i := range vals {
		vals[i] = math.Max(0, math.Round(vals[i]*10)/10)
	}
	return model.Scores{Coupling: vals[0], Fragility: vals[1], Legibility: vals[2], Determinism: vals[3], Pyramid: vals[4]}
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
