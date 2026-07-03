package report_test

import (
	"path/filepath"
	"testing"

	"github.com/lautaromei/testscore/internal/detect"
	"github.com/lautaromei/testscore/internal/driver"
	"github.com/lautaromei/testscore/internal/load"
	"github.com/lautaromei/testscore/internal/report"
	"github.com/lautaromei/testscore/internal/score"
)

func TestCanonicalReport(t *testing.T) {
	dir, err := filepath.Abs(filepath.Join("..", "driver", "testdata", "mod"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, checksum, err := score.Load("")
	if err != nil {
		t.Fatal(err)
	}
	detect.C1Threshold = cfg.Thresholds.InteractionRatio
	run := func() string {
		corpus, err := load.Load(dir, "./...")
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
		return string(b)
	}
	if a, b := run(), run(); a != b {
		t.Fatal("report differs between runs")
	}
}
