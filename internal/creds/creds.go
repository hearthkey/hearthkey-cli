// Package creds stores session tokens, one per server, outside the config
// file so settings can be shared or committed without leaking credentials.
//
// The system keyring is used when one is available (Keychain on macOS,
// Credential Manager on Windows, the Secret Service on Linux). Otherwise, or
// when configured to, tokens go to ~/.hearthkey/credentials, a file readable
// only by the user, which is what most CLIs do on headless machines.
package creds

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/zalando/go-keyring"
)

// service is the keyring service name every Hearthkey token is filed under.
const service = "hearthkey"

// Backend selects where tokens are kept.
type Backend string

const (
	// Auto tries the keyring and falls back to the file.
	Auto Backend = "auto"
	// Keyring uses only the system keyring and fails without one.
	Keyring Backend = "keyring"
	// File uses only ~/.hearthkey/credentials.
	File Backend = "file"
)

// ParseBackend validates a backend name; empty means Auto.
func ParseBackend(s string) (Backend, error) {
	switch Backend(strings.ToLower(strings.TrimSpace(s))) {
	case "", Auto:
		return Auto, nil
	case Keyring:
		return Keyring, nil
	case File:
		return File, nil
	}
	return "", fmt.Errorf("credentials backend must be auto, keyring or file, got %q", s)
}

// Location says where a token ended up.
type Location string

const (
	// InKeyring means the system keyring.
	InKeyring Location = "keyring"
	// InFile means ~/.hearthkey/credentials.
	InFile Location = "file"
)

// Store reads and writes tokens for the configured backend.
type Store struct {
	backend Backend
	path    string
}

// New builds a store. The file path is resolved now so a missing home
// directory is reported early.
func New(backend Backend) (*Store, error) {
	path, err := FilePath()
	if err != nil {
		return nil, err
	}
	return &Store{backend: backend, path: path}, nil
}

// FilePath is where the file backend keeps tokens.
func FilePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate home directory: %w", err)
	}
	return filepath.Join(home, ".hearthkey", "credentials"), nil
}

// Backend reports the configured backend.
func (s *Store) Backend() Backend { return s.backend }

// Path is the credentials file location, used by the file backend and as
// the fallback in auto mode.
func (s *Store) Path() string { return s.path }

// Key normalises a server URL so the same server always maps to one entry.
func Key(server string) string { return strings.TrimRight(strings.TrimSpace(server), "/") }

// Get returns the token for server, or "" when none is stored.
func (s *Store) Get(server string) (string, error) {
	key := Key(server)
	if s.backend != File {
		token, err := keyring.Get(service, key)
		switch {
		case err == nil:
			return token, nil
		case s.backend == Keyring && !errors.Is(err, keyring.ErrNotFound):
			return "", fmt.Errorf("read system keyring: %w", err)
		case s.backend == Keyring:
			return "", nil
		}
		// Auto: the keyring is missing or empty; the file may still have it.
	}
	tokens, err := s.readFile()
	if err != nil {
		return "", err
	}
	return tokens[key], nil
}

// Set stores the token for server and reports where it went.
func (s *Store) Set(server, token string) (Location, error) {
	key := Key(server)
	if s.backend != File {
		err := keyring.Set(service, key, token)
		switch {
		case err == nil:
			// Drop any stale file copy from an earlier fallback.
			_ = s.removeFromFile(key)
			return InKeyring, nil
		case s.backend == Keyring:
			return "", fmt.Errorf("write system keyring: %w", err)
		}
	}
	tokens, err := s.readFile()
	if err != nil {
		return "", err
	}
	tokens[key] = token
	if err := s.writeFile(tokens); err != nil {
		return "", err
	}
	return InFile, nil
}

// Delete forgets the token for server wherever it is. A missing token is not an error.
func (s *Store) Delete(server string) error {
	key := Key(server)
	if s.backend != File {
		if err := keyring.Delete(service, key); err != nil && !errors.Is(err, keyring.ErrNotFound) && s.backend == Keyring {
			return fmt.Errorf("delete from system keyring: %w", err)
		}
	}
	if s.backend != Keyring {
		return s.removeFromFile(key)
	}
	return nil
}

type fileContents struct {
	Tokens map[string]string `json:"tokens"`
}

func (s *Store) readFile() (map[string]string, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", s.path, err)
	}
	var c fileContents
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse %s: %w", s.path, err)
	}
	if c.Tokens == nil {
		c.Tokens = map[string]string{}
	}
	return c.Tokens, nil
}

func (s *Store) writeFile(tokens map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(fileContents{Tokens: tokens}, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) removeFromFile(key string) error {
	tokens, err := s.readFile()
	if err != nil {
		return err
	}
	if _, ok := tokens[key]; !ok {
		return nil
	}
	delete(tokens, key)
	return s.writeFile(tokens)
}
