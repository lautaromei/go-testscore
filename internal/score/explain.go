package score

import (
	"math"
	"sort"

	"github.com/lautaromei/testscore/internal/model"
)

// CategoryNames lists the five scored categories in canonical (index) order.
func CategoryNames() [categoryCount]string {
	return [categoryCount]string{"coupling", "fragility", "legibility", "determinism", "pyramid"}
}

// Win quantifies how much the module score would recover if every finding of one
// rule were fixed. OverallGain is computed by a leave-one-out re-score: the whole
// pipeline (module aggregate -> anchors -> logistic) is recomputed with that
// rule's findings removed, and the gain is the honest delta in the published
// overall — not a heuristic weight, the actual points on the board.
type Win struct {
	Rule         string
	Category     string
	Count        int
	OverallGain  float64
	CategoryGain float64
}

// Explanation is the actionable layer over the raw scores: which category is
// weakest, and where fixing effort buys the most published points.
type Explanation struct {
	Overall  *float64
	Weakest  string  // weakest applicable category, "" if none applicable
	WeakestV float64 // its published score
	Wins     []Win   // sorted by OverallGain desc, then Count desc
}

// pipelineScores runs the full published pipeline: module aggregate, per-category
// anchors, then the overall logistic. Returned as the five published categories
// plus the single overall (nil when no category applies).
func pipelineScores(tm *model.TestModel, findings []model.Finding, cfg Config) (model.Scores, *float64) {
	raw, _ := ModuleScores(tm, findings, cfg)
	pub := ApplyAnchors(raw, cfg.Anchors)
	return pub, OverallScore(pub, cfg)
}

// Explain diagnoses a scored module: it identifies the weakest applicable
// category and ranks each firing rule by the published points a full fix would
// recover, via leave-one-out re-scoring. Deterministic and side-effect free.
func Explain(tm *model.TestModel, findings []model.Finding, cfg Config) Explanation {
	pub, overall := pipelineScores(tm, findings, cfg)

	// Weakest applicable category.
	names := CategoryNames()
	vals := scoreValues(pub)
	app := [categoryCount]bool{pub.Coupling != nil, pub.Fragility != nil, pub.Legibility != nil, pub.Determinism != nil, pub.Pyramid != nil}
	weakest, weakestV := "", math.Inf(1)
	for i := range vals {
		if app[i] && vals[i] < weakestV {
			weakest, weakestV = names[i], vals[i]
		}
	}
	ex := Explanation{Overall: overall, Weakest: weakest}
	if weakest != "" {
		ex.WeakestV = weakestV
	}

	// Per-rule leave-one-out gains.
	base := 0.0
	if overall != nil {
		base = *overall
	}
	counts := map[string]int{}
	for _, f := range findings {
		counts[f.Rule]++
	}
	for rule, n := range counts {
		filtered := make([]model.Finding, 0, len(findings))
		for _, f := range findings {
			if f.Rule != rule {
				filtered = append(filtered, f)
			}
		}
		fpub, fover := pipelineScores(tm, filtered, cfg)
		gain := 0.0
		if fover != nil {
			gain = *fover - base
		}
		ci := category(rule)
		catGain := scoreValues(fpub)[ci] - vals[ci]
		ex.Wins = append(ex.Wins, Win{
			Rule: rule, Category: names[ci], Count: n,
			OverallGain: math.Max(0, gain), CategoryGain: math.Max(0, catGain),
		})
	}
	sort.Slice(ex.Wins, func(i, j int) bool {
		if ex.Wins[i].OverallGain != ex.Wins[j].OverallGain {
			return ex.Wins[i].OverallGain > ex.Wins[j].OverallGain
		}
		if ex.Wins[i].Count != ex.Wins[j].Count {
			return ex.Wins[i].Count > ex.Wins[j].Count
		}
		return ex.Wins[i].Rule < ex.Wins[j].Rule
	})
	return ex
}
