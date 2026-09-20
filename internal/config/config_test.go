package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFindLocalSkipsForeignOwner(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(child, 0o750); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, LocalFile)
	want := Local{Server: "https://x.example", Project: "homelab", ProjectID: "p-1", Environment: "prod"}
	if err := SaveLocal(path, want); err != nil {
		t.Fatal(err)
	}
	local, got, err := FindLocal(child)
	if err != nil || local != want || got != path {
		t.Fatalf("own file: %+v %q %v", local, got, err)
	}

	orig := CallerUID
	CallerUID = func() int { return orig() + 1 }
	t.Cleanup(func() { CallerUID = orig })
	var notOwned *NotOwnedError
	// Nothing from a file owned by someone else is used: not the server, and
	// not the project or environment either.
	local, got, err = FindLocal(child)
	if !errors.As(err, &notOwned) || notOwned.Path != path || notOwned.UID != orig() || local != (Local{}) || got != "" {
		t.Fatalf("foreign file: %+v %q %v", local, got, err)
	}
}
