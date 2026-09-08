// Package config reads and writes the CLI's config file.
//
// The file lives at $XDG_CONFIG_HOME/hearthkey/config.json (~/.config/hearthkey
// on Linux, ~/Library/Application Support/hearthkey on macOS).
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// DefaultServer is used when nothing else specifies a server.
const DefaultServer = "http://localhost:8080"

// Config is the persisted CLI configuration.
type Config struct {
	Server string `json:"server,omitempty"`
	Token  string `json:"token,omitempty"`
}

// Path returns the config file location, honoring HEARTHKEY_CONFIG if set.
func Path() (string, error) {
	if p := os.Getenv("HEARTHKEY_CONFIG"); p != "" {
		return p, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate config dir: %w", err)
	}
	return filepath.Join(dir, "hearthkey", "config.json"), nil
}

// Load reads the config file. A missing file yields an empty Config.
func Load() (Config, error) {
	var cfg Config
	p, err := Path()
	if err != nil {
		return cfg, err
	}
	// The path is the user's own config file, from HEARTHKEY_CONFIG or the platform config dir.
	data, err := os.ReadFile(p) //nolint:gosec // G304: reading a user-chosen path is the point
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("parse %s: %w", p, err)
	}
	return cfg, nil
}

// Save writes the config file with owner-only permissions.
func Save(cfg Config) error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, append(data, '\n'), 0o600)
}
