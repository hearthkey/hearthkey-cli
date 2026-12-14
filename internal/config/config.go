// Package config reads and writes the CLI's settings.
//
// Settings come from two files. The user config at
// $XDG_CONFIG_HOME/hearthkey/config.json (~/.config/hearthkey on Linux,
// ~/Library/Application Support/hearthkey on macOS) holds personal defaults.
// A local config, .hearthkey.json in the working directory or any parent,
// holds settings that belong with the code and is safe to commit; every one
// found is read, a nearer file's settings winning over a farther one's.
// Neither holds tokens; those live in the credential store (internal/creds).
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

// LocalFile is the per-directory config file name, searched for upwards from
// the working directory.
const LocalFile = ".hearthkey.json"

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
	// Project is the Hearthkey project commands act in by default, a slug or
	// an id.
	Project string `json:"project,omitempty"`
	// ProjectID is the same project's id, written beside the slug (by "hk
	// projects use") so a renamed project still resolves.
	ProjectID string `json:"projectId,omitempty"`
	// Environment is the environment slug commands act in by default.
	Environment string `json:"environment,omitempty"`
	// Token is the pre-credential-store field. It is moved into the store on
	// first use and never written again.
	Token string `json:"token,omitempty"`
}

// Local is the .hearthkey.json beside the code. Only shareable settings
// belong here; it is meant to be committed alongside the code that uses it.
type Local struct {
	// Server is the server this directory's secrets live on.
	Server string `json:"server,omitempty"`
	// Project is the Hearthkey project slug commands here act in.
	Project string `json:"project,omitempty"`
	// ProjectID is the same project's id, written beside the slug so a
	// renamed project still resolves.
	ProjectID string `json:"projectId,omitempty"`
	// Environment is the environment slug commands here act in.
	Environment string `json:"environment,omitempty"`
	// Paths are the folders "hk run", "hk export" and "hk secrets list"
	// read here when given no --path, later ones winning a name. {host}
	// stands for the machine's short hostname.
	Paths []string `json:"paths,omitempty"`
}

// Sources says where the settings FindLocal merged came from: every file it
// read, nearest first, and the file that gave each setting ("" when none
// did). A project's slug and id always come from the same file.
type Sources struct {
	Files       []string
	Server      string
	Project     string
	Environment string
	Paths       string
}

// Nearest is the closest file found, where a setting written with --local
// goes; "" when none was found.
func (s Sources) Nearest() string {
	if len(s.Files) == 0 {
		return ""
	}
	return s.Files[0]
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

// NotOwnedError reports a local config file that belongs to another user.
// The file names the server every request goes to, and the project and
// environment they act in, so one planted in /tmp or a shared parent
// directory by another account is not taken at its word.
type NotOwnedError struct {
	Path string
	UID  int
}

func (e *NotOwnedError) Error() string {
	return fmt.Sprintf("%s is owned by another user (uid %d)", e.Path, e.UID)
}

// CallerUID is the user the CLI runs as, compared against a local config
// file's owner. A variable so tests can pretend the file belongs to someone
// else.
var CallerUID = os.Geteuid

// ownerOf is the uid that owns the file at path, when the system records
// one. A variable so tests can hand one file to another user.
var ownerOf = func(_ string, fi os.FileInfo) (int, bool) { return fileUID(fi) }

// FindLocal reads LocalFile in dir and in each parent up to the root, and
// merges them: a nearer file's setting wins over a farther one's, so a
// file in a subdirectory names only what differs there. A project's slug
// and id are one setting, taken together from the nearest file that has
// either. A file owned by another user (on systems that record an owner)
// ends the search with a *NotOwnedError and is not read; the settings from
// the files below it are still returned.
func FindLocal(dir string) (Local, Sources, error) {
	var merged Local
	var src Sources
	dir, err := filepath.Abs(dir)
	if err != nil {
		return Local{}, Sources{}, err
	}
	for {
		p := filepath.Join(dir, LocalFile)
		if fi, err := os.Stat(p); err == nil {
			if uid, ok := ownerOf(p, fi); ok && uid != CallerUID() {
				return merged, src, &NotOwnedError{Path: p, UID: uid}
			}
			local, err := LoadLocal(p)
			if err != nil {
				return Local{}, Sources{}, err
			}
			src.Files = append(src.Files, p)
			if merged.Server == "" && local.Server != "" {
				merged.Server, src.Server = local.Server, p
			}
			if src.Project == "" && (local.Project != "" || local.ProjectID != "") {
				merged.Project, merged.ProjectID, src.Project = local.Project, local.ProjectID, p
			}
			if merged.Environment == "" && local.Environment != "" {
				merged.Environment, src.Environment = local.Environment, p
			}
			if merged.Paths == nil && len(local.Paths) > 0 {
				merged.Paths, src.Paths = local.Paths, p
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return merged, src, nil
		}
		dir = parent
	}
}

// LoadLocal reads one local config file as it is, without the files above
// it. A missing file yields an empty Local.
func LoadLocal(path string) (Local, error) {
	var local Local
	err := readJSON(path, &local)
	return local, err
}

// SaveLocal writes a local config file. It is world-readable like the code
// beside it, which is why it must never hold a token.
func SaveLocal(path string, local Local) error {
	return writeJSON(path, local, 0o644)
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
