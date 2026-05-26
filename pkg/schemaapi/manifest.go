package schemaapi

import (
	"encoding/json"
	"fmt"
	"os"
)

type Manifest struct {
	Prefix    string            `json:"prefix,omitempty"`
	Providers []ProviderVersion `json:"providers"`
}

func LoadManifest(path string) (Manifest, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, err
	}

	var manifest Manifest
	if err := json.Unmarshal(body, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("parse manifest %s: %w", path, err)
	}
	if len(manifest.Providers) == 0 {
		return Manifest{}, fmt.Errorf("manifest %s does not list any providers", path)
	}
	for i, provider := range manifest.Providers {
		if _, err := NormalizeProviderSource(provider.Source); err != nil {
			return Manifest{}, fmt.Errorf("manifest providers[%d].source: %w", i, err)
		}
		if err := validateVersion(provider.Version); err != nil {
			return Manifest{}, fmt.Errorf("manifest providers[%d].version: %w", i, err)
		}
	}
	if manifest.Prefix == "" {
		manifest.Prefix = DefaultPrefix
	}
	return manifest, nil
}
