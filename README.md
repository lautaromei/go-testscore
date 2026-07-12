# go-testscore

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go 1.25](https://img.shields.io/badge/Go-1.25-00ADD8.svg)](go.mod)

**A deterministic quality score for Go test suites — beyond line coverage.**

`testscore` reads Go tests with the AST and the type system, extracts deterministic
findings, and turns them into a `0–100` score across five dimensions of test quality.

Coverage tells you which lines ran. `testscore` tells you whether the tests that ran
are worth trusting.

---

## Calibration sample, by company

We ran `testscore` against a small, non-representative external sample: **20 real
engineering organizations** plus Go's standard library as a reference band, 76
repos total.

Each row is a **p-mean weighted overall** across that company's `n` evaluated
repos, with a breakdown across five categories. `–` means the detector had no
observable precondition in that company's sample (see
[Absence is never rewarded](#absence-is-never-rewarded)).

| # | Company | n | Overall | Coupling | Fragility | Legibility | Determinism | Pyramid |
|---|---|:---:|:---:|:---:|:---:|:---:|:---:|:---:|
| 1 | Google | 5 | **92** | 95 | 76 | 84 | 95 | 90 |
| 2 | Grafana | 3 | **92** | 95 | 86 | 79 | 95 | 92 |
| 3 | Booking.com | 2 | **92** | 95 | 86 | 88 | 86 | 88 |
| 4 | GitHub | 4 | **91** | 70 | 72 | 91 | 86 | 88 |
| 5 | Amazon | 3 | **91** | 95 | 82 | 86 | 83 | 92 |
| 6 | Cloudflare | 3 | **90** | 95 | 80 | 81 | 95 | 87 |
| 7 | IBM | 3 | **86** | 86 | 76 | 81 | 80 | 90 |
| 8 | Docker | 3 | **85** | 95 | 69 | 84 | 95 | 84 |
| 9 | Meta | 3 | **85** | 81 | 75 | 86 | 88 | 95 |
| 10 | Uber | 4 | **82** | 92 | 65 | 92 | 78 | 90 |
| 11 | Netflix | 5 | **80** | 95 | 62 | 88 | 95 | 88 |
| 12 | Prometheus | 3 | **79** | 88 | 78 | 70 | 95 | 90 |
| 13 | Go stdlib | 5 | **77** | 95 | 63 | 63 | 60 | 83 |
| 14 | Segment | 4 | **76** | 94 | 51 | 81 | 82 | 90 |
| 15 | CoreOS | 5 | **74** | 95 | 78 | 79 | 55 | 85 |
| 16 | HashiCorp | 4 | **74** | – | 72 | 86 | 95 | 90 |
| 17 | Datadog | 3 | **72** | 95 | 73 | 81 | 50 | 72 |
| 18 | Shopify | 3 | **71** | – | 70 | 73 | 95 | 82 |
| 19 | Microsoft | 5 | **68** | 71 | 81 | 82 | 60 | 90 |
| 20 | DigitalOcean | 3 | **54** | 70 | 58 | 75 | 75 | 81 |
| 21 | Sourcegraph | 3 | **51** | – | – | 94 | 40 | 90 |
| — | **Sample median** | | **80** | 95 | 74 | 82 | 86 | 90 |

> Per-package detail for all 79 evaluated packages (71 company + 3 OSS projects +
> 5 stdlib groups) is in
> [`docs/benchmark-results.csv`](docs/benchmark-results.csv).

### Standard library as a reference band

Standard-library test suites land in a middle band — heavily table-driven and
determinism-clean, but often thin on legibility helpers and with flatter pyramids
than an application would want:

| Package group | Overall | Coupling | Fragility | Legibility | Determinism | Pyramid |
|---|:---:|:---:|:---:|:---:|:---:|:---:|
| `stdlib:crypto-compress` | **84** | 95 | 89 | 57 | 95 | 85 |
| `stdlib:runtime` | **82** | 95 | 74 | 77 | 60 | 83 |
| `stdlib:encoding-parse` | **77** | 95 | 54 | 79 | 95 | 87 |
| `stdlib:misc` | **67** | 92 | 53 | 63 | 58 | 74 |
| `stdlib:core-io` | **66** | 90 | 63 | 52 | 53 | 69 |

### What separates the top from the bottom

The lowest scorers are not packages with *no* tests — they are packages whose tests
are dominated by non-determinism or by
over-coupling to mock internals. The single strongest differentiator in the corpus is
**determinism**: every package below 20 overall has a determinism score at or below 20.
A package can have plenty of tests and still score in the single digits if those tests
are flaky by construction.

---

## How the score works

### The five categories

| Category | What it measures | High score means |
|---|---|---|
| **Coupling** | How tightly tests bind to the internals of test doubles | Tests assert on behavior and outputs, not on mock call counts and argument orderings |
| **Fragility** | How likely a refactor is to break a test that shouldn't break | Tests avoid brittle exact-match assertions on incidental structure |
| **Legibility** | How readable and self-explanatory each test is | Clear intent, table-driven where it helps, good use of helpers |
| **Determinism** | Whether tests are reproducible | No wall-clock time, sleeps, real network, or order dependence |
| **Pyramid** | The `size × scope` shape of the suite | A healthy base of fast unit tests, fewer broad end-to-end tests |

Detection is **structural and library-agnostic**. `testscore` recognizes an assertion
or a test double by how it is *used* against the `testing.TB` handle and the system
under test — never by importing a hard-coded list of library names. The catalog of
rules and their sources (Go Wiki, Google's style guide, canonical testing literature)
is documented in [`scoring-rules.md`](scoring-rules.md).

### Reading a score

- **Scale `0–100`, no decimals.** A decimal would be false precision: with the current
  calibration support (~30–45 cases per rule) each rule's precision has a Wilson
  interval of roughly ±10 points.
- **Anchored, not relative.** Scores are calibrated against fixed reference corpora, so
  a `90` means the same thing across runs and across projects. `≈95` is the clean
  reference corpus, `≈35` is a deliberately bad one, and real standard-library code is
  expected to land in the `60–85` band. `testscore calibrate` resolves and validates the
  coefficients; `testscore calibrate --check` verifies them without writing.
- **`WORST` / `worstPackages`** is the package that dragged a category's module score
  down. Aggregation uses a power mean (`p = -2`), so the worst package dominates and
  cannot be diluted by a crowd of clean ones.
- **`CONFIDENCE` is independent of the score.** `high` requires every scoring rule to be
  fully calibrated; `medium` tolerates provisional rules; `low` means the score rests
  mostly on informational rules. A high score with low confidence means *"measured with
  little evidence,"* not *"the code is good."*

### Absence is never rewarded

`null` (`–` in human output) means **"not applicable," not "perfect."** A category with
no observable precondition in the analyzed tests — for example `coupling` when the tests
use no test doubles at all — is published as `null`, never as `100`. Absence of a signal
is never scored as a good signal.

### Determinism guarantee

The JSON report is byte-for-byte reproducible: findings carry a stable fingerprint and
are sorted deterministically, and the report embeds the tool version, Go version, and a
config checksum. Two runs over the same code and configuration produce identical bytes —
which is what makes the CI ratchet below trustworthy.

---

## Installation

```sh
go install github.com/lautaromei/testscore/cmd/testscore@latest
```

Or run it straight from a checkout:

```sh
go run ./cmd/testscore [options] [patterns...]
```

## Usage

```text
testscore [-json] [-config file.yaml] [-baseline report.json] [patterns...]
```

Patterns use Go package syntax. With no arguments, `./...` is analyzed from the current
directory.

### Human report

```sh
testscore ./...
testscore ./internal/auctions/...
```

The output lists scores by package and category, then the overall scores, the
worst-rated package per category (`WORST`), the confidence level, and the
`size × scope` matrix.

### JSON report

```sh
testscore -json ./... > testscore-report.json
```

The JSON contains the tool and Go version, the config checksum, the scores, the findings
(stably sorted and fingerprinted), and the pyramid matrix.

### Configuration

The default configuration is embedded. To override weights, thresholds, severities, and
pyramid targets, copy the schema and point `-config` at it:

```sh
cp internal/score/default.yaml testscore.yaml
testscore -config testscore.yaml ./...
```

The reference schema lives in [`internal/score/default.yaml`](internal/score/default.yaml).

### Baseline and CI gate

Generate a baseline, commit it, then use it as a ratchet in CI:

```sh
testscore -json ./... > testscore-baseline.json          # once, committed
testscore -baseline testscore-baseline.json ./...        # in CI
```

The gate fails if a new finding fingerprint appears that wasn't in the baseline, or if
the pyramid distribution drifts away from the configured targets.

### Exit codes

| Code | Meaning |
|---:|---|
| `0` | analysis completed, no regressions vs. the baseline |
| `1` | new findings, or the pyramid distribution got worse |
| `2` | argument, configuration, loading, or analysis error |

## License

Released under the [MIT License](LICENSE). You are free to use, copy, modify, and
distribute it, including commercially. No warranty.
