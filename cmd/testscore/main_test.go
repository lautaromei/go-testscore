package main

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/lautaromei/testscore/internal/model"
	"github.com/lautaromei/testscore/internal/score"
)

func TestBaselineRegression(t *testing.T) {
	cfg, _, err := score.Load("")
	if err != nil {
		t.Fatal(err)
	}
	base := model.Report{Findings: []model.Finding{{Fingerprint: "known"}}}
	if hasRegression(base, base, cfg) {
		t.Fatal("identical report regressed")
	}
	cur := base
	cur.Findings = append(cur.Findings, model.Finding{Fingerprint: "new"})
	if !hasRegression(cur, base, cfg) {
		t.Fatal("new fingerprint was not a regression")
	}
}

func TestCLIJSON(t *testing.T) {
	dir, err := filepath.Abs(filepath.Join("..", "..", "internal", "driver", "testdata", "mod"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	var out, stderr bytes.Buffer
	if code := run([]string{"-json", "./..."}, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if out.Len() == 0 || out.Bytes()[0] != '{' {
		t.Fatalf("not JSON: %q", out.String())
	}
}

func TestCLIStandardLibrary(t *testing.T) {
	var out, stderr bytes.Buffer
	args := []string{"-json", "encoding/json", "os", "testing", "net/http"}
	if code := run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	first := append([]byte(nil), out.Bytes()...)
	out.Reset()
	stderr.Reset()
	if code := run(args, &out, &stderr); code != 0 {
		t.Fatalf("second run exit %d: %s", code, stderr.String())
	}
	if !bytes.Equal(first, out.Bytes()) {
		t.Fatal("stdlib report differs between runs")
	}
}
