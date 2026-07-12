// Package calibration derives deterministic per-rule metrics from the manually
// reviewed calibration corpus.
package calibration

import (
	"fmt"
	"os"
	"sort"

	"github.com/lautaromei/testscore/internal/model"
	"gopkg.in/yaml.v3"
)

const (
	TruePositive  = "true-positive"
	FalsePositive = "false-positive"
	Contextual    = "contextual"
)

type Corpus struct {
	Cases []Case `yaml:"cases"`
}

type Case struct {
	Rule        string `yaml:"rule"`
	Module      string `yaml:"module"`
	Package     string `yaml:"package"`
	File        string `yaml:"file"`
	Line        int    `yaml:"line"`
	Fingerprint string `yaml:"fingerprint"`
	Label       string `yaml:"label"`
	Reason      string `yaml:"reason"`
	Reviewer    string `yaml:"reviewer"`
}

type Metric struct {
	Rule        string  `yaml:"rule"`
	Precision   float64 `yaml:"precision"`
	ContextRate float64 `yaml:"contextRate"`
	Support     int     `yaml:"support"`
	Status      string  `yaml:"status"`
}

func Load(path string) (Corpus, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Corpus{}, err
	}
	var corpus Corpus
	if err := yaml.Unmarshal(b, &corpus); err != nil {
		return Corpus{}, fmt.Errorf("parse labels: %w", err)
	}
	seen := make(map[string]bool)
	for i, c := range corpus.Cases {
		if c.Rule == "" || c.Module == "" || c.Package == "" || c.File == "" || c.Line < 1 || c.Fingerprint == "" || c.Reason == "" || c.Reviewer == "" {
			return Corpus{}, fmt.Errorf("case %d has missing metadata", i)
		}
		if c.Label != TruePositive && c.Label != FalsePositive && c.Label != Contextual {
			return Corpus{}, fmt.Errorf("case %s has invalid label %q", c.Fingerprint, c.Label)
		}
		key := c.Rule + "\x00" + c.Fingerprint
		if seen[key] {
			return Corpus{}, fmt.Errorf("duplicate case %s/%s", c.Rule, c.Fingerprint)
		}
		seen[key] = true
	}
	return corpus, nil
}

func Metrics(c Corpus) []Metric {
	type counts struct{ tp, fp, contextual int }
	byRule := make(map[string]*counts)
	for _, c := range c.Cases {
		v := byRule[c.Rule]
		if v == nil {
			v = &counts{}
			byRule[c.Rule] = v
		}
		switch c.Label {
		case TruePositive:
			v.tp++
		case FalsePositive:
			v.fp++
		case Contextual:
			v.contextual++
		}
	}
	metrics := make([]Metric, 0, len(byRule))
	for rule, v := range byRule {
		support := v.tp + v.fp + v.contextual
		precision := 0.0
		if v.tp+v.fp > 0 {
			precision = float64(v.tp) / float64(v.tp+v.fp)
		}
		status := "informational"
		if support >= 30 && precision >= .9 {
			status = "calibrated"
		} else if support >= 30 && precision >= .7 {
			status = "provisional"
		}
		metrics = append(metrics, Metric{Rule: rule, Precision: precision, ContextRate: float64(v.contextual) / float64(support), Support: support, Status: status})
	}
	sort.Slice(metrics, func(i, j int) bool { return metrics[i].Rule < metrics[j].Rule })
	return metrics
}

// RecallSynthetic derives, per rule, the fraction of deliberately seeded
// violations in the `calibration-corpus` module (label true-positive) that a
// sweep's findings actually detected. It is a deterministic upper bound on
// recall: the seeds were written to be detectable, so this number cannot
// reveal real-world gaps (sinks hidden in helpers, sentinel.Error() escapes,
// opaque loopback), only regressions against the seeded set itself.
//
// A rule with zero seeded cases is omitted from the result rather than
// reported as 0, since "no seeds" is a corpus-coverage gap, not a detector
// failure.
func RecallSynthetic(labels Corpus, findings []model.Finding) map[string]float64 {
	seeded := make(map[string]map[string]bool)
	for _, c := range labels.Cases {
		if c.Module != "calibration-corpus" || c.Label != TruePositive {
			continue
		}
		if seeded[c.Rule] == nil {
			seeded[c.Rule] = make(map[string]bool)
		}
		seeded[c.Rule][c.Fingerprint] = true
	}
	detected := make(map[string]map[string]bool, len(seeded))
	for _, f := range findings {
		fps, ok := seeded[f.Rule]
		if !ok || !fps[f.Fingerprint] {
			continue
		}
		if detected[f.Rule] == nil {
			detected[f.Rule] = make(map[string]bool)
		}
		detected[f.Rule][f.Fingerprint] = true
	}
	recall := make(map[string]float64, len(seeded))
	for rule, fps := range seeded {
		if len(fps) == 0 {
			continue
		}
		recall[rule] = float64(len(detected[rule])) / float64(len(fps))
	}
	return recall
}
