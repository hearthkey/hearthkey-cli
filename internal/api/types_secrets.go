package api

import (
	"time"
)

// Secret is one secret without its value.
type Secret struct {
	ID      string `json:"id"`
	Key     string `json:"key"`
	Path    string `json:"path"`
	Comment string `json:"comment"`
	Version int    `json:"version"`
	// SecretValueHidden is a secret the caller may know about but not read.
	SecretValueHidden bool      `json:"secretValueHidden"`
	UpdatedBy         Principal `json:"updatedBy"`
	UpdatedByName     string    `json:"updatedByName"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

// Address is where the secret lives.
func (s Secret) Address() Address { return Address{Path: s.Path, Key: s.Key} }

// SecretValue is a secret with the value of one version.
type SecretValue struct {
	Secret
	// Value is absent when SecretValueHidden is set, never an empty string
	// standing in for one the caller may not read.
	Value          *string   `json:"value,omitempty"`
	CurrentVersion int       `json:"currentVersion"`
	VersionAt      time.Time `json:"versionAt"`
	CreatedBy      Principal `json:"createdBy"`
}

// SecretWrite is what a PUT returns: the secret, the key checks that fired
// at warn level, and any folders created on the way.
type SecretWrite struct {
	Secret
	Warnings       []ErrorBody `json:"warnings,omitempty"`
	CreatedFolders []string    `json:"createdFolders"`
}

// SecretVersion is one history entry.
type SecretVersion struct {
	Version       int       `json:"version"`
	CreatedBy     Principal `json:"createdBy"`
	CreatedByName string    `json:"createdByName"`
	CreatedAt     time.Time `json:"createdAt"`
}

// SecretVersions is a secret's history, newest first.
type SecretVersions struct {
	Key            string          `json:"key"`
	Path           string          `json:"path"`
	CurrentVersion int             `json:"currentVersion"`
	Versions       []SecretVersion `json:"versions"`
}

// ExportedSecret is one row of an export: a current value and where it came
// from.
type ExportedSecret struct {
	Key     string `json:"key"`
	Path    string `json:"path"`
	Value   string `json:"value"`
	Version int    `json:"version"`
}

// PutSecretRequest is a write. A nil Comment leaves the existing comment
// alone, and the two flags are sent only when they are set, so a server
// never sees a field the command did not ask for.
type PutSecretRequest struct {
	Value               string  `json:"value"`
	Comment             *string `json:"comment,omitempty"`
	AcknowledgeWarnings bool    `json:"acknowledgeWarnings,omitempty"`
	CreateFolders       bool    `json:"createFolders,omitempty"`
	// Add says the write means to add the key: if it is already there, the
	// project's secretOverwrite answers with secret_exists, a secret_exists
	// warning to acknowledge, or an ordinary update. Without it a write is
	// an upsert.
	Add bool `json:"add,omitempty"`
}

// ExportSecretsRequest names the folders an export covers, and with
// Recursive everything beneath them too. It pages on the query string, like
// every other listing, never in the body.
type ExportSecretsRequest struct {
	Paths     []string `json:"paths"`
	Recursive bool     `json:"recursive"`
}

// MoveSecretsRequest names the keys to move from one folder to another.
type MoveSecretsRequest struct {
	From string   `json:"from"`
	To   string   `json:"to"`
	Keys []string `json:"keys"`
}

// SecretFilter is what a secret listing covers: the secrets of the folder
// at Path, and with Recursive everything beneath it too, narrowed to the
// keys that contain Search.
type SecretFilter struct {
	Path      string
	Recursive bool
	Search    string
}

// OverviewEnvironment is one environment column of a secrets overview:
// whether the caller may see anything in it at all.
type OverviewEnvironment struct {
	Slug   string `json:"slug"`
	Name   string `json:"name"`
	Access bool   `json:"access"`
}

// OverviewFolder is one subfolder immediately under an overview's path.
// The folder is the project's, so it is listed once; Counts are keyed by
// environment slug, 0 where that environment keeps nothing in it, and a
// missing or nil entry means the caller may not describe that environment.
type OverviewFolder struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Counts      map[string]*int `json:"counts"`
}

// OverviewKey is one key immediately under an overview's path, without its
// value. Present is keyed by environment slug: true or false when the
// caller may describe the key there, nil when they may not.
type OverviewKey struct {
	Key     string           `json:"key"`
	Present map[string]*bool `json:"present"`
}

// Overview is one folder's secrets:overview, across every environment of
// the project, without fetching a value. Its rows are the folders, then the
// keys; FolderCount and KeyCount count them across every page, and
// PageInfo places them the way any list response does, their sum as its
// totalCount.
type Overview struct {
	Path         string                `json:"path"`
	Environments []OverviewEnvironment `json:"environments"`
	Folders      []OverviewFolder      `json:"folders"`
	Keys         []OverviewKey         `json:"keys"`
	FolderCount  int                   `json:"folderCount"`
	KeyCount     int                   `json:"keyCount"`
	PageInfo
}
