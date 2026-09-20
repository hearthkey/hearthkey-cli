package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-cli/internal/config"
	"github.com/hearthkey/hearthkey-cli/internal/creds"
)

func TestStatusJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/status" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"name": "hearthkey", "version": "1.2.3", "database": "ok"})
	}))
	defer srv.Close()
	isolate(t)

	var out bytes.Buffer
	root := New()
	root.SetOut(&out)
	root.SetArgs([]string{"status", "--server", srv.URL, "-o", "json"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out.String())
	}
	if got["version"] != "1.2.3" || got["database"] != "ok" {
		t.Fatalf("unexpected output %v", got)
	}
}

// .hearthkey.json is found upwards from the working directory and beats the
// user config, but not the environment or the flag.
func TestLocalConfig(t *testing.T) {
	isolate(t)
	root := t.TempDir()
	child := filepath.Join(root, "services", "jellyfin")
	if err := os.MkdirAll(child, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := config.SaveLocal(filepath.Join(root, config.LocalFile), config.Local{Server: "https://project.example"}); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(config.Config{Server: "https://user.example"}); err != nil {
		t.Fatal(err)
	}
	t.Chdir(child)

	show := func(args ...string) map[string]any {
		t.Helper()
		out, err := run(t, "", append([]string{"config", "show", "-o", "json"}, args...)...)
		if err != nil {
			t.Fatalf("config show: %v\n%s", err, out)
		}
		var got map[string]any
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	got := show()
	if got["server"] != "https://project.example" || got["serverSource"] != filepath.Join(root, config.LocalFile) {
		t.Fatalf("local file: %v", got)
	}
	t.Setenv("HEARTHKEY_SERVER", "https://env.example")
	if got := show(); got["server"] != "https://env.example" || got["serverSource"] != "HEARTHKEY_SERVER" {
		t.Fatalf("env: %v", got)
	}
	if got := show("--server", "https://flag.example"); got["server"] != "https://flag.example" {
		t.Fatalf("flag: %v", got)
	}
	t.Setenv("HEARTHKEY_SERVER", "")

	// Tokens are per server, so switching projects keeps both sessions.
	st, _ := creds.New(creds.Auto)
	_, _ = st.Set("https://project.example", "tok-project")
	_, _ = st.Set("https://user.example", "tok-user")
	if got := show(); got["loggedIn"] != true {
		t.Fatalf("project session: %v", got)
	}
	t.Chdir(t.TempDir())
	if got := show(); got["server"] != "https://user.example" || got["loggedIn"] != true {
		t.Fatalf("outside project: %v", got)
	}

	// --local writes .hearthkey.json in the working directory when none is
	// found, for the server and for the project and environment beside it.
	out, err := run(t, "", "config", "set", "server", "https://new.example", "--local")
	if err != nil || !strings.Contains(out, config.LocalFile) {
		t.Fatalf("set --local: %v %q", err, out)
	}
	if _, err := run(t, "", "config", "set", "project", "homelab", "--local"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "", "config", "set", "environment", "prod", "--local"); err != nil {
		t.Fatal(err)
	}
	local, path, err := config.FindLocal(".")
	if err != nil || local.Server != "https://new.example" || local.Project != "homelab" || local.Environment != "prod" || filepath.Base(path) != config.LocalFile {
		t.Fatalf("local file: %+v %s %v", local, path, err)
	}
	if got := show(); got["project"] != "homelab" || got["environment"] != "prod" || got["projectSource"] != path {
		t.Fatalf("project in config show: %v", got)
	}
	// The old spelling is gone, not kept as an alias.
	if _, err := run(t, "", "config", "set", "server", "https://old.example", "--project"); err == nil || !strings.Contains(err.Error(), "unknown flag") {
		t.Fatalf("--project: %v", err)
	}
	if _, err := run(t, "", "config", "set", "credentials", "file", "--local"); err == nil {
		t.Fatal("credentials accepted in the local file")
	}
	if cfg, _ := config.Load(); cfg.Server != "https://user.example" {
		t.Fatalf("user config changed: %+v", cfg)
	}
}

func TestConfigSetAndShow(t *testing.T) {
	isolate(t)

	root := New()
	root.SetOut(&bytes.Buffer{})
	root.SetArgs([]string{"config", "set", "server", "https://vault.example"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	root = New()
	root.SetOut(&out)
	root.SetArgs([]string{"config", "show", "-o", "json"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["server"] != "https://vault.example" || got["loggedIn"] != false {
		t.Fatalf("got %v", got)
	}
}
