package report_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lautaromei/testscore/internal/detect"
	"github.com/lautaromei/testscore/internal/driver"
	"github.com/lautaromei/testscore/internal/load"
	"github.com/lautaromei/testscore/internal/report"
	"github.com/lautaromei/testscore/internal/score"
)

func TestGoldenTestigoUsage(t *testing.T) {
	root := moduleRoot(t)
	corpusDir := filepath.Join(root, "..", "testigo-usage")
	if _, err := os.Stat(filepath.Join(corpusDir, "go.mod")); err != nil {
		t.Skipf("corpus not present at %s", corpusDir)
	}
	goldenReport(t, corpusDir, filepath.Join(root, "testdata", "golden", "testigo-usage.json"))
}

// TestGoldenCalibrationCorpus pins the full report for the seeded-violation
// corpus. The 14.3 acceptance ("bad corpus <= 75") holds for the multi-signal
// categories (coupling, fragility, determinism, pyramid). legibility is a
// documented exception: it is mono-rule (only assertion-helper, weight=4,
// severity=low), so its per-package penalty cannot reach the cap with realistic
// finding counts (~140 needed; the corpus has 2-5) and no choice of aggregation
// exponent lowers the module below ~93. This is a structural ceiling of the
// rule, not a calibration bug; it resolves in phase 15.1, which adds legibility
// signal (oversized-setup, no-assert-test) so the category stops being
// mono-rule. Forcing the number by hand-tuning weight/severity is explicitly
// disallowed by the plan's non-goal (no fitting weights to desired scores).
func TestGoldenCalibrationCorpus(t *testing.T) {
	root := moduleRoot(t)
	goldenReport(t, filepath.Join(root, "testdata", "calibration", "corpus"), filepath.Join(root, "testdata", "golden", "calibration-corpus.json"))
}

func goldenReport(t *testing.T, corpusDir, path string) {
	t.Helper()
	cfg, checksum, err := score.Load("")
	if err != nil {
		t.Fatal(err)
	}
	detect.C1Threshold = cfg.Thresholds.InteractionRatio
	run := func() []byte {
		corpus, err := load.Load(corpusDir, "./...")
		if err != nil {
			t.Fatal(err)
		}
		tm, res, err := driver.Analyze(corpus, detect.All...)
		if err != nil {
			t.Fatal(err)
		}
		b, err := report.JSON(report.Build(corpus, tm, res, cfg, checksum))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	got := run()
	for i := 0; i < 2; i++ {
		if next := run(); string(next) != string(got) {
			t.Fatalf("report differs on run %d", i+2)
		}
	}
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != string(got) {
		t.Fatalf("full report differs; regenerate with UPDATE_GOLDEN=1 go test ./internal/report (golden %s)", path)
	}
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}
