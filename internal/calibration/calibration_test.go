package calibration_test

import (
	"math"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/lautaromei/testscore/internal/calibration"
	"github.com/lautaromei/testscore/internal/score"
)

func TestReviewedCorpusMetrics(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	corpus, err := calibration.Load(filepath.Join(filepath.Dir(file), "..", "..", "testdata", "calibration", "labels.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	got := calibration.Metrics(corpus)
	if len(got) != 11 {
		t.Fatalf("got %d rule metrics, want 11", len(got))
	}
	want := map[string]struct {
		precision, context float64
		support            int
	}{
		"assertion-helper":      {32.0 / 34.0, 0, 34},
		"error-string-compare":  {1, 15.0 / 35.0, 35},
		"intent-mismatch":       {1, 0, 40},
		"interaction-ratio":     {28.0 / 29.0, 1.0 / 30.0, 30},
		"narrow-large":          {24.0 / 25.0, 6.0 / 31.0, 31},
		"phantom-skip":          {1, 25.0 / 32.0, 32},
		"sleep-in-test":         {1, 14.0 / 30.0, 30},
		"oversized-setup":       {41.0 / 45.0, 0, 45},
		"deepequal-assert":      {1, 0, 33},
		"helper-missing-marker": {1, 0, 39},
		"mock-logic":            {1, 0, 19},
	}
	cfg, _, err := score.Load("")
	if err != nil {
		t.Fatal(err)
	}
	for _, metric := range got {
		w, ok := want[metric.Rule]
		configured := cfg.Rule(metric.Rule)
		// mock-logic is calibrated in config below the 30-case floor by explicit
		// maintainer exception, so calibration.Metrics (which applies the floor)
		// derives it as informational; config still marks it calibrated. Every
		// other rule must agree between derived and configured status.
		wantMetricStatus := "calibrated"
		if metric.Rule == "mock-logic" {
			wantMetricStatus = "informational"
		}
		if !ok || metric.Support != w.support || metric.Status != wantMetricStatus || configured.Status != score.StatusCalibrated || configured.Support != metric.Support || math.Abs(configured.Precision-metric.Precision) > 1e-6 || math.Abs(metric.Precision-w.precision) > 1e-12 || math.Abs(metric.ContextRate-w.context) > 1e-12 {
			t.Errorf("unexpected metric: %+v", metric)
		}
	}
}
