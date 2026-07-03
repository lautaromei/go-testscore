package score

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

//go:embed default.yaml
var defaultYAML []byte

type Config struct {
	Weights    Weights    `yaml:"weights"`
	Thresholds Thresholds `yaml:"thresholds"`
	Targets    Targets    `yaml:"targets"`
	Severity   Severity   `yaml:"severity"`
}

type Weights struct {
	InteractionRatio   float64 `yaml:"interactionRatio"`
	ErrorStringCompare float64 `yaml:"errorStringCompare"`
	AssertionHelper    float64 `yaml:"assertionHelper"`
	SleepInTest        float64 `yaml:"sleepInTest"`
	NarrowLarge        float64 `yaml:"narrowLarge"`
	IntentMismatch     float64 `yaml:"intentMismatch"`
	PhantomSkip        float64 `yaml:"phantomSkip"`
}

type Thresholds struct {
	InteractionRatio float64 `yaml:"interactionRatio"`
	SetupLOC         int     `yaml:"setupLOC"`
}

type Targets struct {
	SmallNarrow float64 `yaml:"smallNarrow"`
	Medium      float64 `yaml:"medium"`
	LargeBroad  float64 `yaml:"largeBroad"`
}

type Severity struct {
	Small  string `yaml:"small"`
	Medium string `yaml:"medium"`
	Large  string `yaml:"large"`
}

// Load reads path, or the embedded defaults when path is empty. The checksum is
// over the exact effective YAML bytes, making comparisons explicit.
func Load(path string) (Config, string, error) {
	b := defaultYAML
	if path != "" {
		var err error
		b, err = os.ReadFile(path)
		if err != nil {
			return Config{}, "", err
		}
	}
	var cfg Config
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		return Config{}, "", fmt.Errorf("parse scoring config: %w", err)
	}
	if cfg.Thresholds.InteractionRatio < 0 {
		return Config{}, "", fmt.Errorf("interactionRatio threshold must be non-negative")
	}
	sum := sha256.Sum256(b)
	return cfg, hex.EncodeToString(sum[:]), nil
}

func (c Config) Weight(rule string) float64 {
	switch rule {
	case "interaction-ratio":
		return c.Weights.InteractionRatio
	case "error-string-compare":
		return c.Weights.ErrorStringCompare
	case "assertion-helper":
		return c.Weights.AssertionHelper
	case "sleep-in-test":
		return c.Weights.SleepInTest
	case "narrow-large":
		return c.Weights.NarrowLarge
	case "intent-mismatch":
		return c.Weights.IntentMismatch
	case "phantom-skip":
		return c.Weights.PhantomSkip
	default:
		return 0
	}
}

func (c Config) SeverityFor(size string) string {
	switch size {
	case "medium":
		return c.Severity.Medium
	case "large":
		return c.Severity.Large
	default:
		return c.Severity.Small
	}
}
