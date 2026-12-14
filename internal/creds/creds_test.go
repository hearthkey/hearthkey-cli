package creds

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestKeyringPreferred(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	keyring.MockInit()
	st, err := New(Auto)
	if err != nil {
		t.Fatal(err)
	}
	loc, err := st.Set("https://a.example/", "tok-a")
	if err != nil || loc != InKeyring {
		t.Fatalf("set: %v %v", loc, err)
	}
	if tok, _ := st.Get("https://a.example"); tok != "tok-a" {
		t.Fatalf("get %q", tok)
	}
	if _, err := os.Stat(st.Path()); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("file written although the keyring worked")
	}
	if err := st.Delete("https://a.example"); err != nil {
		t.Fatal(err)
	}
	if tok, _ := st.Get("https://a.example"); tok != "" {
		t.Fatalf("still %q after delete", tok)
	}
}

func TestFileFallback(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	keyring.MockInitWithError(errors.New("no keyring daemon"))
	st, err := New(Auto)
	if err != nil {
		t.Fatal(err)
	}
	loc, err := st.Set("https://a.example", "tok-a")
	if err != nil || loc != InFile {
		t.Fatalf("set: %v %v", loc, err)
	}
	if st.Path() != filepath.Join(home, ".hearthkey", "credentials") {
		t.Fatalf("path %s", st.Path())
	}
	info, err := os.Stat(st.Path())
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("file mode %v %v", info.Mode(), err)
	}
	dir, _ := os.Stat(filepath.Dir(st.Path()))
	if dir.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode %v", dir.Mode())
	}
	// A leftover temp file or a loosened credentials file from an earlier run
	// must not decide the mode of the file we write now.
	if err := os.WriteFile(st.Path()+".tmp", []byte("stale"), 0o644); err != nil { //nolint:gosec // the loose mode is the point
		t.Fatal(err)
	}
	if err := os.Chmod(st.Path(), 0o644); err != nil { //nolint:gosec // the loose mode is the point
		t.Fatal(err)
	}
	if _, err := st.Set("https://c.example", "tok-c"); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(st.Path()); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("file mode after rewrite %v %v", info.Mode(), err)
	}
	if _, err := st.Set("https://b.example", "tok-b"); err != nil {
		t.Fatal(err)
	}
	if a, _ := st.Get("https://a.example"); a != "tok-a" {
		t.Fatalf("a = %q", a)
	}
	if err := st.Delete("https://a.example"); err != nil {
		t.Fatal(err)
	}
	if a, _ := st.Get("https://a.example"); a != "" {
		t.Fatalf("a after delete = %q", a)
	}
	if b, _ := st.Get("https://b.example"); b != "tok-b" {
		t.Fatalf("b = %q", b)
	}
}

func TestKeyringOnlyFailsWithoutKeyring(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	keyring.MockInitWithError(errors.New("no keyring daemon"))
	st, _ := New(Keyring)
	if _, err := st.Set("https://a.example", "tok"); err == nil {
		t.Fatal("keyring-only store wrote somewhere")
	}
}

func TestFileOnlyIgnoresKeyring(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	keyring.MockInit()
	st, _ := New(File)
	if loc, err := st.Set("https://a.example", "tok"); err != nil || loc != InFile {
		t.Fatalf("set: %v %v", loc, err)
	}
	if _, err := keyring.Get(service, "https://a.example"); !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("keyring touched: %v", err)
	}
}

func TestParseBackend(t *testing.T) {
	for in, want := range map[string]Backend{"": Auto, "auto": Auto, "KEYRING": Keyring, "file": File} {
		if got, err := ParseBackend(in); err != nil || got != want {
			t.Errorf("%q: %v %v", in, got, err)
		}
	}
	if _, err := ParseBackend("vault"); err == nil {
		t.Error("bad backend accepted")
	}
}

// An identity is filed beside the server's session token, not in its
// place, so a release that knows only tokens finds nothing to send. One
// credential per server: a session replaces an identity, and Delete forgets
// either.
func TestIdentityBesideToken(t *testing.T) {
	for _, mode := range []string{"keyring", "file"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			if mode == "keyring" {
				keyring.MockInit()
			} else {
				keyring.MockInitWithError(errors.New("no keyring daemon"))
			}
			st, err := New(Auto)
			if err != nil {
				t.Fatal(err)
			}
			id := Identity{ClientID: "cid-1", ClientSecret: "csec-1"}
			if _, err := st.SetIdentity("https://a.example/", id); err != nil {
				t.Fatal(err)
			}
			if tok, _ := st.Get("https://a.example"); tok != "" {
				t.Fatalf("identity readable as a token: %q", tok)
			}
			got, ok, err := st.GetIdentity("https://a.example")
			if err != nil || !ok || got != id {
				t.Fatalf("identity %+v %v %v", got, ok, err)
			}
			if _, ok, _ := st.GetIdentity("https://b.example"); ok {
				t.Fatal("identity found for another server")
			}
			if err := st.Delete("https://a.example"); err != nil {
				t.Fatal(err)
			}
			if _, ok, _ := st.GetIdentity("https://a.example"); ok {
				t.Fatal("identity still stored after delete")
			}
			if _, err := st.SetIdentity("https://a.example", id); err != nil {
				t.Fatal(err)
			}
			if _, err := st.Set("https://a.example", "tok-a"); err != nil {
				t.Fatal(err)
			}
			if _, ok, _ := st.GetIdentity("https://a.example"); ok {
				t.Fatal("a session left the identity stored beside it")
			}
		})
	}
}
