package ai

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"within.website/x/internal/configmigration"
)

// Provider holds the configuration for a single AI API provider.
type Provider struct {
	Name    string `json:"name" hcl:"name,label"`
	APIKey  string `json:"api_key" hcl:"api_key"`
	BaseURL string `json:"base_url" hcl:"base_url"`
}

func configPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("can't find config dir: %w", err)
	}

	dir = filepath.Join(dir, "within.website", "x")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("can't create config dir: %w", err)
	}

	return filepath.Join(dir, "ai-providers.hcl"), nil
}

func loadProviders() ([]Provider, error) {
	path, err := configPath()
	if err != nil {
		return nil, err
	}

	_, old := configmigration.Paths(path, ".json")
	v, err := configmigration.Load(path, old, loadLegacyProviders)
	if os.IsNotExist(err) {
		return nil, nil
	}
	return v.Providers, err
}

type providerFile struct {
	Providers []Provider `hcl:"provider,block"`
}

func loadLegacyProviders(name string, v *providerFile) error {
	b, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, &v.Providers); err != nil {
		return err
	}
	if len(v.Providers) == 0 {
		v.Providers = nil
	}
	return nil
}

func saveProviders(providers []Provider) error {
	path, err := configPath()
	if err != nil {
		return err
	}

	return configmigration.Write(path, configmigration.Encode(&providerFile{providers}), true)
}
