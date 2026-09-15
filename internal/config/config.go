// Package config reads and writes the CLI's settings.
//
// Settings come from two files. The user config at
// $XDG_CONFIG_HOME/hearthkey/config.json (~/.config/hearthkey on Linux,
// ~/Library/Application Support/hearthkey on macOS) holds personal defaults.
// A project config, .hearthkey.json in the working directory or any parent,
// holds settings that belong with the code and is safe to commit. Neither
// holds tokens; those live in the credential store (internal/creds).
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

// ProjectFile is the per-project config file name, searched for upwards from
// the working directory.
const ProjectFile = ".hearthkey.json"

// Config is the user config file.
type Config struct {
	// Server is the default server URL.
	Server string `json:"server,omitempty"`
	// Credentials selects the token store: auto, keyring or file. Setting it
	// to file explicitly also silences the fallback warning.
	Credentials string `json:"credentials,omitempty"`
	// HideValues leaves values out of "hk secrets" listings unless the flag
	// says otherwise; handy on shared screens.
	HideValues bool `json:"hideValues,omitempty"`
	// RequireTLS refuses to send any credential over plain HTTP to a server
	// other than loopback, instead of warning about it.
	RequireTLS bool `json:"requireTls,omitempty"`
	// Token is the pre-credential-store field. It is moved into the store on
	// first use and never written again.
	Token string `json:"token,omitempty"`
}

// Project is the per-project config file. Only shareable settings belong
// here; it is meant to be committed alongside the code that uses it.
type Project struct {
	// Server is the server this project's secrets live on.
	Server string `json:"server,omitempty"`
}

// Path returns the user config file location, honoring HEARTHKEY_CONFIG if set.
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

// Load reads the user config file. A missing file yields an empty Config.
func Load() (Config, error) {
	var cfg Config
	p, err := Path()
	if err != nil {
		return cfg, err
	}
	if err := readJSON(p, &cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// Save writes the user config file with owner-only permissions.
func Save(cfg Config) error {
	p, err := Path()
	if err != nil {
		return err
	}
	return writeJSON(p, cfg, 0o600)
}

// NotOwnedError reports a project file that belongs to another user. The
// file names the server every request goes to, so one planted in /tmp or a
// shared parent directory by another account is not taken at its word.
type NotOwnedError struct {
	Path string
	UID  int
}

func (e *NotOwnedError) Error() string {
	return fmt.Sprintf("%s is owned by another user (uid %d)", e.Path, e.UID)
}

// CallerUID is the user the CLI runs as, compared against a project file's
// owner. A variable so tests can pretend the file belongs to someone else.
var CallerUID = os.Geteuid

// FindProject looks for ProjectFile in dir and each parent. It returns the
// parsed file and its path, or an empty Project and "" when none exists. A
// file owned by another user (on systems that record an owner) ends the
// search with a *NotOwnedError rather than being read.
func FindProject(dir string) (Project, string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return Project{}, "", err
	}
	for {
		p := filepath.Join(dir, ProjectFile)
		if fi, err := os.Stat(p); err == nil {
			if uid, ok := fileUID(fi); ok && uid != CallerUID() {
				return Project{}, "", &NotOwnedError{Path: p, UID: uid}
			}
			var proj Project
			if err := readJSON(p, &proj); err != nil {
				return Project{}, "", err
			}
			return proj, p, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return Project{}, "", nil
		}
		dir = parent
	}
}

// SaveProject writes a project file. It is world-readable like the code
// beside it, which is why it must never hold a token.
func SaveProject(path string, proj Project) error {
	return writeJSON(path, proj, 0o644)
}

func readJSON(path string, v any) error {
	// The path is a config file the user chose or one found beside their code.
	data, err := os.ReadFile(path) //nolint:gosec // G304: reading a user-chosen path is the point
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}

func writeJSON(path string, v any, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), mode)
}
