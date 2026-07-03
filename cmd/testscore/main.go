package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"sort"

	"github.com/lautaromei/testscore/internal/detect"
	"github.com/lautaromei/testscore/internal/driver"
	"github.com/lautaromei/testscore/internal/load"
	"github.com/lautaromei/testscore/internal/model"
	"github.com/lautaromei/testscore/internal/report"
	"github.com/lautaromei/testscore/internal/score"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("testscore", flag.ContinueOnError)
	fs.SetOutput(stderr)
	jsonOut := fs.Bool("json", false, "emit canonical JSON report")
	baselinePath := fs.String("baseline", "", "fail on findings absent from this JSON report")
	configPath := fs.String("config", "", "scoring YAML (embedded defaults when omitted)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	patterns := fs.Args()
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}

	cfg, checksum, err := score.Load(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, "testscore:", err)
		return 2
	}
	detect.C1Threshold = cfg.Thresholds.InteractionRatio
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(stderr, "testscore:", err)
		return 2
	}
	corpus, err := load.Load(dir, patterns...)
	if err != nil {
		fmt.Fprintln(stderr, "testscore:", err)
		return 2
	}
	tm, results, err := driver.Analyze(corpus, detect.All...)
	if err != nil {
		fmt.Fprintln(stderr, "testscore:", err)
		return 2
	}
	r := report.Build(corpus, tm, results, cfg, checksum)

	if *jsonOut {
		b, err := report.JSON(r)
		if err != nil {
			fmt.Fprintln(stderr, "testscore:", err)
			return 2
		}
		if _, err := stdout.Write(b); err != nil {
			fmt.Fprintln(stderr, "testscore:", err)
			return 2
		}
	} else {
		writeHuman(stdout, tm, r, cfg)
	}
	if *baselinePath != "" {
		base, err := readBaseline(*baselinePath)
		if err != nil {
			fmt.Fprintln(stderr, "testscore:", err)
			return 2
		}
		if hasRegression(r, base, cfg) {
			return 1
		}
	}
	return 0
}

func writeHuman(w io.Writer, tm *model.TestModel, r model.Report, cfg score.Config) {
	fmt.Fprintln(w, "PACKAGE\tTESTS\tCOUPLING\tFRAGILITY\tLEGIBILITY\tDETERMINISM\tPYRAMID")
	for _, p := range tm.Packages {
		s := packageScores(p, r.Findings, cfg)
		fmt.Fprintf(w, "%s\t%d\t%.1f\t%.1f\t%.1f\t%.1f\t%.1f\n", p.PkgPath, len(p.Tests),
			s.Coupling, s.Fragility, s.Legibility, s.Determinism, s.Pyramid)
	}
	fmt.Fprintf(w, "\nSCORES\tcoupling %.1f\tfragility %.1f\tlegibility %.1f\tdeterminism %.1f\tpyramid %.1f\n",
		r.Scores.Coupling, r.Scores.Fragility, r.Scores.Legibility, r.Scores.Determinism, r.Scores.Pyramid)
	fmt.Fprintln(w, "\nMATRIX\tnarrow\tmedium\tbroad")
	fmt.Fprintf(w, "small\t%d\t%d\t%d\nmedium\t%d\t%d\t%d\nlarge\t%d\t%d\t%d\n",
		r.Matrix.Small.Narrow, r.Matrix.Small.Medium, r.Matrix.Small.Broad,
		r.Matrix.Medium.Narrow, r.Matrix.Medium.Medium, r.Matrix.Medium.Broad,
		r.Matrix.Large.Narrow, r.Matrix.Large.Medium, r.Matrix.Large.Broad)
}

func packageScores(p model.PkgModel, findings []model.Finding, cfg score.Config) model.Scores {
	n := len(p.Tests)
	if n == 0 {
		n = 1
	}
	v := [5]float64{100, 100, 100, 100, 100}
	for _, f := range findings {
		if f.PkgPath != p.PkgPath {
			continue
		}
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
		v[i] -= cfg.Weight(f.Rule) / float64(n)
	}
	for i := range v {
		v[i] = math.Max(0, math.Round(v[i]*10)/10)
	}
	return model.Scores{Coupling: v[0], Fragility: v[1], Legibility: v[2], Determinism: v[3], Pyramid: v[4]}
}

func readBaseline(path string) (model.Report, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return model.Report{}, err
	}
	var r model.Report
	if err := json.Unmarshal(b, &r); err != nil {
		return model.Report{}, fmt.Errorf("parse baseline: %w", err)
	}
	return r, nil
}

func hasRegression(current, baseline model.Report, cfg score.Config) bool {
	known := make([]string, 0, len(baseline.Findings))
	for _, f := range baseline.Findings {
		known = append(known, f.Fingerprint)
	}
	sort.Strings(known)
	for _, f := range current.Findings {
		i := sort.SearchStrings(known, f.Fingerprint)
		if i == len(known) || known[i] != f.Fingerprint {
			return true
		}
	}
	return matrixDistance(current.Matrix, cfg.Targets) > matrixDistance(baseline.Matrix, cfg.Targets)+0.0001
}

func matrixDistance(m model.Matrix, target score.Targets) float64 {
	total := m.Small.Narrow + m.Small.Medium + m.Small.Broad + m.Medium.Narrow + m.Medium.Medium + m.Medium.Broad + m.Large.Narrow + m.Large.Medium + m.Large.Broad
	if total == 0 {
		return 0
	}
	pct := func(n int) float64 { return float64(n) * 100 / float64(total) }
	medium := m.Medium.Narrow + m.Medium.Medium + m.Medium.Broad
	d := abs(pct(m.Small.Narrow)-target.SmallNarrow) + abs(pct(medium)-target.Medium) + abs(pct(m.Large.Broad)-target.LargeBroad)
	return d
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
