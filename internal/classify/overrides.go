package classify

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// OverridesFile is the optional per-module capability override file name, looked
// up at the analyzed module's root.
const OverridesFile = "capability_overrides.yaml"

// LoadCapabilityOverrides reads OverridesFile from dir if present. A missing file
// is not an error: it returns (nil, nil), and capability classification proceeds
// on source alone.
func LoadCapabilityOverrides(dir string) (map[string]CapSet, error) {
	data, err := os.ReadFile(filepath.Join(dir, OverridesFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return ParseCapabilityOverrides(data)
}

// ParseCapabilityOverrides parses the YAML mapping of import path to capability
// names. See capability_overrides.example.yaml for the documented format.
func ParseCapabilityOverrides(data []byte) (map[string]CapSet, error) {
	var raw map[string][]string
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	out := make(map[string]CapSet, len(raw))
	for path, names := range raw {
		var cs CapSet
		for _, n := range names {
			c, ok := capByName(n)
			if !ok {
				return nil, fmt.Errorf("capability override for %q: unknown capability %q", path, n)
			}
			cs |= c
		}
		out[path] = cs
	}
	return out, nil
}

func capByName(name string) (CapSet, bool) {
	for _, e := range capOrder {
		if e.name == name {
			return e.bit, true
		}
	}
	return 0, false
}
