package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestFindLocalSkipsForeignOwner(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(child, 0o750); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, LocalFile)
	want := Local{Server: "https://x.example", Project: "homelab", ProjectID: "p-1", Environment: "prod", Paths: []string{"/x"}}
	if err := SaveLocal(path, want); err != nil {
		t.Fatal(err)
	}
	local, src, err := FindLocal(child)
	if err != nil || !reflect.DeepEqual(local, want) || src.Nearest() != path || src.Server != path || src.Paths != path {
		t.Fatalf("own file: %+v %+v %v", local, src, err)
	}

	orig := CallerUID
	CallerUID = func() int { return orig() + 1 }
	t.Cleanup(func() { CallerUID = orig })
	var notOwned *NotOwnedError
	// Nothing from a file owned by someone else is used: not the server, and
	// not the project, environment or paths either.
	local, src, err = FindLocal(child)
	if !errors.As(err, &notOwned) || notOwned.Path != path || notOwned.UID != orig() || !reflect.DeepEqual(local, Local{}) || src.Nearest() != "" {
		t.Fatalf("foreign file: %+v %+v %v", local, src, err)
	}
}

// Every file from the directory up is read, and the nearest one that names
// a setting gives it. A project's slug and id come from one file, so a
// nearer slug never pairs with a farther file's id.
func TestFindLocalMergesUpwards(t *testing.T) {
	root := t.TempDir()
	stack := filepath.Join(root, "caddy")
	child := filepath.Join(stack, "conf")
	if err := os.MkdirAll(child, 0o750); err != nil {
		t.Fatal(err)
	}
	top := filepath.Join(root, LocalFile)
	mid := filepath.Join(stack, LocalFile)
	near := filepath.Join(child, LocalFile)
	for path, local := range map[string]Local{
		top:  {Server: "https://x.example", Project: "homelab", ProjectID: "p-1", Environment: "prod", Paths: []string{"/everything"}},
		mid:  {Paths: []string{"/caddy", "/caddy/{host}"}},
		near: {Project: "other"},
	} {
		if err := SaveLocal(path, local); err != nil {
			t.Fatal(err)
		}
	}
	local, src, err := FindLocal(child)
	if err != nil {
		t.Fatal(err)
	}
	want := Local{Server: "https://x.example", Project: "other", Environment: "prod", Paths: []string{"/caddy", "/caddy/{host}"}}
	if !reflect.DeepEqual(local, want) {
		t.Fatalf("merged %+v", local)
	}
	if !reflect.DeepEqual(src.Files, []string{near, mid, top}) || src.Server != top || src.Project != near || src.Environment != top || src.Paths != mid {
		t.Fatalf("sources %+v", src)
	}

	// A file owned by someone else ends the search: it and what is above it
	// are left out, and the caller's own files below it still count.
	prev := ownerOf
	ownerOf = func(path string, fi os.FileInfo) (int, bool) {
		if path == mid {
			return CallerUID() + 1, true
		}
		return prev(path, fi)
	}
	t.Cleanup(func() { ownerOf = prev })
	var notOwned *NotOwnedError
	local, src, err = FindLocal(child)
	if !errors.As(err, &notOwned) || notOwned.Path != mid {
		t.Fatalf("foreign middle file: %v", err)
	}
	if !reflect.DeepEqual(local, Local{Project: "other"}) || !reflect.DeepEqual(src.Files, []string{near}) {
		t.Fatalf("below the foreign file: %+v %+v", local, src)
	}
}
