package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lautaromei/testscore/internal/detect"
	"github.com/lautaromei/testscore/internal/model"
	"github.com/lautaromei/testscore/internal/score"
)

// calibrationAnchors is the golden shape: the committed anchors plus, per anchor
// corpus, the raw module scores and the published scores after ApplyAnchors.
type calibrationAnchors struct {
	Anchors score.Anchors `json:"anchors"`
	Sweeps  []anchorSweep `json:"sweeps"`
}

type anchorSweep struct {
	Corpus    string       `json:"corpus"`
	Raw       model.Scores `json:"raw"`
	Published model.Scores `json:"published"`
}

// TestCalibrateGolden pins the raw and published scores of the three anchor
// corpora. With identity anchors published == raw; when 15.1 + 15.3 let
// `calibrate` write real coefficients this golden changes and must be
// regenerated (UPDATE_GOLDEN=1).
func TestCalibrateGolden(t *testing.T) {
	cfg, _, err := score.Load("")
	if err != nil {
		t.Fatal(err)
	}
	detect.C1Threshold = cfg.Thresholds.InteractionRatio
	root, err := moduleRoot()
	if err != nil {
		t.Fatal(err)
	}
	sweep := func(name, dir string, patterns []string) anchorSweep {
		raw, err := rawScores(dir, cfg, patterns)
		if err != nil {
			t.Fatalf("%s sweep: %v", name, err)
		}
		return anchorSweep{Corpus: name, Raw: raw, Published: score.ApplyAnchors(raw, cfg.Anchors)}
	}
	got := calibrationAnchors{
		Anchors: cfg.Anchors,
		Sweeps: []anchorSweep{
			sweep("bad", filepath.Join(root, "testdata", "calibration", "corpus"), []string{"./..."}),
			sweep("clean", filepath.Join(root, "testdata", "calibration", "clean-corpus"), []string{"./..."}),
			sweep("stdlib", root, stdlibPatterns),
		},
	}
	b, err := json.MarshalIndent(got, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	b = append(b, '\n')
	path := filepath.Join(root, "testdata", "golden", "calibration-anchors.json")
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != string(b) {
		t.Fatalf("calibration-anchors golden differs; regenerate with UPDATE_GOLDEN=1 go test ./cmd/testscore -run TestCalibrateGolden")
	}
}

// TestCombinedRawScoresSkipsAbsentCorpus verifies Fase 15.3's graceful
// degradation directly (not via network-fetched OSS repos, which may not be
// present in CI): a sweep whose dir does not exist is skipped rather than
// erroring, and the returned "included" list names only the sweeps that were
// actually present.
func TestCombinedRawScoresSkipsAbsentCorpus(t *testing.T) {
	cfg, _, err := score.Load("")
	if err != nil {
		t.Fatal(err)
	}
	root, err := moduleRoot()
	if err != nil {
		t.Fatal(err)
	}
	sweeps := []corpusSweep{
		{name: "clean", dir: filepath.Join(root, "testdata", "calibration", "clean-corpus"), patterns: []string{"./..."}},
		{name: "nonexistent", dir: filepath.Join(root, "testdata", "calibration", "does-not-exist"), patterns: []string{"./..."}},
	}
	_, included, err := combinedRawScores(sweeps, cfg)
	if err != nil {
		t.Fatalf("combinedRawScores: %v", err)
	}
	if len(included) != 1 || included[0] != "clean" {
		t.Fatalf("included = %v, want [clean] (nonexistent must be skipped, not erroring)", included)
	}
}

// TestCalibrateValidatesPerCategory asserts the current state after Fase 15.1's
// pervasive bad-corpus seeding and the per-category band handling: `calibrate`
// resolves and validates each category independently. coupling, legibility and
// determinism land in band and carry non-identity committed coefficients —
// coupling only since C1's interaction-ratio started counting deferred mock
// expectations, which gave the bad corpus real coupling spread and pulled the
// mock-heavy validation sweep into band. pyramid stays identity because mature
// code legitimately scores high on it (the sweep never lands mid-band), and
// fragility stays identity because the clean corpus has no error assertions to
// anchor against. `--check` exits 0 because the committed anchors match the
// current sweep. Uses --check so the test never rewrites default.yaml.
func TestCalibrateValidatesPerCategory(t *testing.T) {
	var out, stderr bytes.Buffer
	if code := run([]string{"calibrate", "--check"}, &out, &stderr); code != 0 {
		t.Fatalf("calibrate --check should pass (exit 0), got %d\nstderr:\n%s", code, stderr.String())
	}
	// pyramid must still be reported as out of band (kept identity).
	for _, cat := range []string{"pyramid"} {
		if !strings.Contains(stderr.String(), cat+" = ") {
			t.Fatalf("expected stderr to flag %s out of band; got:\n%s", cat, stderr.String())
		}
	}
	cfg, _, err := score.Load("")
	if err != nil {
		t.Fatal(err)
	}
	// coupling, legibility and determinism carry real (non-identity) coefficients.
	for _, c := range []struct {
		name string
		an   score.Anchor
	}{
		{"coupling", cfg.Anchors.Coupling},
		{"legibility", cfg.Anchors.Legibility},
		{"determinism", cfg.Anchors.Determinism},
	} {
		if c.an.A == 1 && c.an.B == 0 {
			t.Fatalf("%s anchor is still identity; expected a real transform", c.name)
		}
	}
	// fragility and pyramid stay identity.
	for _, c := range []struct {
		name string
		an   score.Anchor
	}{
		{"fragility", cfg.Anchors.Fragility},
		{"pyramid", cfg.Anchors.Pyramid},
	} {
		if c.an.A != 1 || c.an.B != 0 {
			t.Fatalf("%s anchor should be identity, got a=%v b=%v", c.name, c.an.A, c.an.B)
		}
	}
}
