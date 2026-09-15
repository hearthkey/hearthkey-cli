package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFindProjectSkipsForeignOwner(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(child, 0o750); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ProjectFile)
	if err := SaveProject(path, Project{Server: "https://x.example"}); err != nil {
		t.Fatal(err)
	}
	proj, got, err := FindProject(child)
	if err != nil || proj.Server != "https://x.example" || got != path {
		t.Fatalf("own file: %+v %q %v", proj, got, err)
	}

	orig := CallerUID
	CallerUID = func() int { return orig() + 1 }
	t.Cleanup(func() { CallerUID = orig })
	var notOwned *NotOwnedError
	proj, got, err = FindProject(child)
	if !errors.As(err, &notOwned) || notOwned.Path != path || notOwned.UID != orig() || proj.Server != "" || got != "" {
		t.Fatalf("foreign file: %+v %q %v", proj, got, err)
	}
}
