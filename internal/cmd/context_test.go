package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/config"
)

// Each of the five sources answers when the ones below it would, and every
// source beats the ones under it. Each project holds one secret WHERE whose
// value is "project/environment", so what a command prints says which
// context it resolved.
func TestProjectAndEnvironmentPrecedence(t *testing.T) {
	srv, st := secretsServer(t)
	for _, slug := range []string{"homelab", "from-flag", "from-env", "from-file", "from-config"} {
		if slug != "homelab" {
			st.projects = append(st.projects, map[string]any{"id": "p-" + slug, "slug": slug, "name": slug, "isMember": true})
		}
		for _, env := range st.envs {
			st.put(address{slug, env, "/", "WHERE"}, slug+"/"+env)
		}
	}
	onlyHomelab := func(t *testing.T) {
		all := st.projects
		st.projects = all[:1]
		t.Cleanup(func() { st.projects = all })
	}

	cases := []struct {
		name string
		// setUp arranges this layer and the ones under it, so each case
		// shows the higher layer winning.
		setUp   func(t *testing.T, dir string)
		args    []string
		want    string
		wantErr string
	}{
		{
			name: "the flag",
			setUp: func(t *testing.T, _ string) {
				t.Setenv(envProject, "from-env")
				t.Setenv(envEnvironment, "prod")
			},
			args: []string{"-p", "from-flag", "-e", "dev"},
			want: "from-flag/dev",
		},
		{
			name: "the environment",
			setUp: func(t *testing.T, dir string) {
				t.Setenv(envProject, "from-env")
				t.Setenv(envEnvironment, "prod")
				writeLocal(t, dir, config.Local{Project: "from-file", Environment: "dev"})
			},
			want: "from-env/prod",
		},
		{
			name: "the local file",
			setUp: func(t *testing.T, dir string) {
				writeLocal(t, dir, config.Local{Project: "from-file", Environment: "prod"})
				saveUserContext(t, "from-config", "dev")
			},
			want: "from-file/prod",
		},
		{
			name:  "the user config",
			setUp: func(t *testing.T, _ string) { saveUserContext(t, "from-config", "prod") },
			want:  "from-config/prod",
		},
		{
			name: "the only membership",
			setUp: func(t *testing.T, _ string) {
				onlyHomelab(t)
				t.Setenv(envEnvironment, "prod")
			},
			want: "homelab/prod",
		},
		{
			name:    "nothing at all",
			setUp:   func(_ *testing.T, _ string) {},
			wantErr: "no project chosen",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isolate(t)
			loginAs(t, srv.URL, "tok-1")
			dir, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			tc.setUp(t, dir)
			out, err := run(t, "", append([]string{"secrets", "get", "WHERE"}, tc.args...)...)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil || out != tc.want {
				t.Fatalf("get WHERE = %q (%v), want %q", out, err, tc.want)
			}
		})
	}
}

func writeLocal(t *testing.T, dir string, local config.Local) {
	t.Helper()
	if err := config.SaveLocal(filepath.Join(dir, config.LocalFile), local); err != nil {
		t.Fatal(err)
	}
}

func saveUserContext(t *testing.T, project, environment string) {
	t.Helper()
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Project, cfg.Environment = project, environment
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
}

// With nothing naming a project and more than one to choose from, the
// refusal says how to choose and names them; with none at all it says so
// and names the command that makes one.
func TestNoProjectIsARefusalThatSaysWhatToDo(t *testing.T) {
	srv, st := secretsServer(t)
	st.projects = append(st.projects, map[string]any{"id": "p-billing", "slug": "billing", "name": "Billing", "isMember": true})
	isolate(t)
	loginAs(t, srv.URL, "tok-1")

	_, err := run(t, "", "secrets", "list", "-e", "prod")
	if err == nil || !strings.Contains(err.Error(), "no project chosen") ||
		!strings.Contains(err.Error(), "homelab, billing") || !strings.Contains(err.Error(), envProject) {
		t.Fatalf("several projects: %v", err)
	}

	st.projects = nil
	_, err = run(t, "", "secrets", "list", "-e", "prod")
	if err == nil || !strings.Contains(err.Error(), "not a member of any project") || !strings.Contains(err.Error(), "hk projects create") {
		t.Fatalf("no projects: %v", err)
	}
	// whoami reports the same thing rather than failing.
	out, err := run(t, "", "whoami")
	if err != nil || !strings.Contains(out, "hk projects create") {
		t.Fatalf("whoami with no projects: %v\n%s", err, out)
	}
}

// Nothing guesses an environment: the refusal lists the ones the project
// has.
func TestNoEnvironmentListsTheProjectsOwn(t *testing.T) {
	srv, _ := secretsServer(t)
	isolate(t)
	loginAs(t, srv.URL, "tok-1")
	t.Setenv(envProject, "homelab")

	_, err := run(t, "", "secrets", "list")
	if err == nil || !strings.Contains(err.Error(), "no environment chosen") ||
		!strings.Contains(err.Error(), "homelab has dev, prod") || !strings.Contains(err.Error(), envEnvironment) {
		t.Fatalf("no environment: %v", err)
	}
}

// The id written beside the slug is what a request uses, so a project
// renamed after the file was written still resolves.
func TestLocalFileResolvesARenamedProjectById(t *testing.T) {
	srv, st := secretsServer(t)
	isolate(t)
	st.put(at("prod", "/", "TZ"), "UTC")
	loginAs(t, srv.URL, "tok-1")
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	local := config.Local{Project: "was-called-this", ProjectID: "p-homelab", Environment: "prod"}
	if err := config.SaveLocal(filepath.Join(dir, config.LocalFile), local); err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, "", "secrets", "get", "TZ"); err != nil || out != "UTC" {
		t.Fatalf("by id: %v %q", err, out)
	}
}

// The id "hk projects use" (or "hk config set project") writes beside the
// slug is what a request uses, so a project renamed after the fact still
// resolves from the user config too, exactly as it does from
// .hearthkey.json.
func TestUserConfigResolvesARenamedProjectById(t *testing.T) {
	srv, st := secretsServer(t)
	isolate(t)
	st.put(at("prod", "/", "TZ"), "UTC")
	loginAs(t, srv.URL, "tok-1")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Project, cfg.ProjectID, cfg.Environment = "was-called-this", "p-homelab", "prod"
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, "", "secrets", "get", "TZ"); err != nil || out != "UTC" {
		t.Fatalf("by id: %v %q", err, out)
	}
	// A plain "config set project" clears any id an earlier "projects use"
	// left behind, so a stale id from another project cannot win.
	if _, err := run(t, "", "config", "set", "project", "homelab"); err != nil {
		t.Fatal(err)
	}
	cfg, err = config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ProjectID != "" {
		t.Fatalf("stale project id kept: %+v", cfg)
	}
}

func TestParseAddress(t *testing.T) {
	good := map[string]api.Address{
		"TZ":                    {Path: "/", Key: "TZ"},
		"/TZ":                   {Path: "/", Key: "TZ"},
		"jellyfin/DB_PASSWORD":  {Path: "/jellyfin", Key: "DB_PASSWORD"},
		"/jellyfin/db/PASSWORD": {Path: "/jellyfin/db", Key: "PASSWORD"},
		"jellyfin/db/PASSWORD":  {Path: "/jellyfin/db", Key: "PASSWORD"},
		"a.b-c":                 {Path: "/", Key: "a.b-c"},
	}
	for raw, want := range good {
		got, err := parseAddress(raw)
		if err != nil || got != want {
			t.Errorf("parseAddress(%q) = %+v, %v; want %+v", raw, got, err, want)
		}
	}
	for _, bad := range []string{"", "/", "jellyfin/", "//KEY", "jellyfin//KEY", "../KEY", "a/./KEY", "KEY/.."} {
		if got, err := parseAddress(bad); err == nil {
			t.Errorf("parseAddress(%q) = %+v; want an error", bad, got)
		}
	}
}

func TestCleanFolderPath(t *testing.T) {
	good := map[string]string{
		"":            "/",
		"/":           "/",
		"jellyfin":    "/jellyfin",
		"/jellyfin":   "/jellyfin",
		"/jellyfin/":  "/jellyfin",
		"jellyfin/db": "/jellyfin/db",
	}
	for raw, want := range good {
		got, err := cleanFolderPath(raw)
		if err != nil || got != want {
			t.Errorf("cleanFolderPath(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	for _, bad := range []string{"//", "a//b", "..", "a/../b", "./a"} {
		if got, err := cleanFolderPath(bad); err == nil {
			t.Errorf("cleanFolderPath(%q) = %q; want an error", bad, got)
		}
	}
}

// A server that keeps handing out cursors is not followed forever.
func TestPagingStops(t *testing.T) {
	isolate(t)
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"projects": []any{}, "nextCursor": "more-" + strings.Repeat("x", requests)})
	}))
	t.Cleanup(srv.Close)
	loginAs(t, srv.URL, "tok-1")

	if _, err := run(t, "", "secrets", "list", "-e", "prod"); err == nil || !strings.Contains(err.Error(), "still paging") {
		t.Fatalf("endless paging: %v", err)
	}
}
