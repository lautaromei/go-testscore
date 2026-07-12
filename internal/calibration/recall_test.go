package calibration_test

import (
	"math"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/lautaromei/testscore/internal/calibration"
	"github.com/lautaromei/testscore/internal/detect"
	"github.com/lautaromei/testscore/internal/driver"
	"github.com/lautaromei/testscore/internal/load"
	"github.com/lautaromei/testscore/internal/report"
	"github.com/lautaromei/testscore/internal/score"
)

// TestRecallSyntheticMatchesPublished sweeps testdata/calibration/corpus,
// recomputes recallSynthetic per rule against the seeded true-positive cases
// in labels.yaml (module calibration-corpus), and fails if the recalculated
// value diverges from what is published in internal/score/default.yaml. This
// keeps the published upper-bound recall figure from silently rotting as the
// corpus or detectors change.
func TestRecallSyntheticMatchesPublished(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..")

	labels, err := calibration.Load(filepath.Join(root, "testdata", "calibration", "labels.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	cfg, checksum, err := score.Load("")
	if err != nil {
		t.Fatal(err)
	}
	detect.C1Threshold = cfg.Thresholds.InteractionRatio

	corpus, err := load.Load(filepath.Join(root, "testdata", "calibration", "corpus"), "./...")
	if err != nil {
		t.Fatal(err)
	}
	tm, res, err := driver.Analyze(corpus, detect.All...)
	if err != nil {
		t.Fatal(err)
	}
	rep := report.Build(corpus, tm, res, cfg, checksum)

	got := calibration.RecallSynthetic(labels, rep.Findings)

	for _, name := range score.RuleNames() {
		recall, ok := got[name]
		if !ok {
			t.Errorf("rule %q has no seeded true-positive cases in calibration-corpus", name)
			continue
		}
		published := cfg.Rule(name).RecallSynthetic
		if math.Abs(recall-published) > 1e-9 {
			t.Errorf("rule %q: recomputed recallSynthetic %.6f diverges from published %.6f", name, recall, published)
		}
	}
}
