package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hearthkey/hearthkey-cli/internal/config"
)

// address is where one secret lives in the fake server.
type address struct{ project, env, path, key string }

// at is an address in homelab, the project every test but the precedence
// one works in.
func at(env, path, key string) address { return address{"homelab", env, path, key} }

// store is the fake server's contents: one project with two environments,
// the folders that exist in each, and the versions of every secret.
type store struct {
	projects []map[string]any
	envs     []string
	folders  map[string]bool // "project env /path"
	values   map[address][]string
	comments map[address]string
	// hidden marks an address whose value GET answers with
	// secretValueHidden instead of a value, as if the caller could describe
	// it but not read it.
	hidden map[address]bool
	// noAccess marks an address secrets:overview reports as unreadable
	// (present: null) in that one environment, regardless of whether it
	// exists.
	noAccess map[address]bool
	// overwrite is the project's secretOverwrite, what a write with add
	// does to a key already there; empty is the server's default, warn.
	overwrite string
}

func (s *store) folderKey(in address, path string) string {
	return in.project + " " + in.env + " " + path
}

func (s *store) hasFolder(in address, path string) bool {
	return path == "/" || s.folders[s.folderKey(in, path)]
}

// makeFolders creates the address's folder and every level above it.
func (s *store) makeFolders(in address) []string {
	var created []string
	level := ""
	for _, seg := range strings.Split(strings.Trim(in.path, "/"), "/") {
		if seg == "" {
			continue
		}
		level += "/" + seg
		if !s.hasFolder(in, level) {
			s.folders[s.folderKey(in, level)] = true
			created = append(created, level)
		}
	}
	return created
}

// firstMissing is the level a write would have to create first.
func (s *store) firstMissing(in address) string {
	level := ""
	for _, seg := range strings.Split(strings.Trim(in.path, "/"), "/") {
		if seg == "" {
			continue
		}
		level += "/" + seg
		if !s.hasFolder(in, level) {
			return level
		}
	}
	return ""
}

// put seeds a secret and the folders it needs, as a test fixture rather
// than through the API.
func (s *store) put(a address, value string) {
	s.makeFolders(a)
	s.values[a] = append(s.values[a], value)
}

func (s *store) under(in address, path string, recursive bool) []address {
	var out []address
	for a := range s.values {
		if a.project != in.project || a.env != in.env {
			continue
		}
		if a.path == path || (recursive && path == "/") || (recursive && strings.HasPrefix(a.path, strings.TrimSuffix(path, "/")+"/")) {
			out = append(out, a)
		}
	}
	slices.SortFunc(out, func(x, y address) int { return strings.Compare(x.path+"/"+x.key, y.path+"/"+y.key) })
	return out
}

func (s *store) row(a address) map[string]any {
	vs := s.values[a]
	// Two days old whenever the test runs, so the UPDATED column reads
	// "2d ago" rather than the date a fixed timestamp turns into after a month.
	stamp := time.Now().Add(-48 * time.Hour).UTC().Format(time.RFC3339Nano)
	return map[string]any{
		"id": a.path + "/" + a.key, "key": a.key, "path": a.path, "comment": s.comments[a],
		"version": len(vs), "secretValueHidden": false,
		"updatedBy": map[string]string{"type": "user", "id": "u1"}, "updatedByName": "Admin",
		"createdAt": stamp, "updatedAt": stamp,
	}
}

// secretsServer is a small in-memory secrets API on the project-scoped
// routes, for the project "homelab" with the environments dev and prod.
func secretsServer(t *testing.T) (*httptest.Server, *store) {
	t.Helper()
	st := &store{
		projects: []map[string]any{{
			"id": "p-homelab", "slug": "homelab", "name": "Homelab", "isMember": true,
			"environments": []map[string]any{
				{"id": "e-dev", "slug": "dev", "name": "Development", "position": 1},
				{"id": "e-prod", "slug": "prod", "name": "Production", "position": 2},
			},
		}},
		envs:     []string{"dev", "prod"},
		folders:  map[string]bool{},
		values:   map[address][]string{},
		comments: map[address]string{},
		hidden:   map[address]bool{},
		noAccess: map[address]bool{},
	}
	mux := http.NewServeMux()
	writeJSON := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	fail := func(w http.ResponseWriter, status int, code string, params map[string]any) {
		body := map[string]any{"code": code, "message": code}
		if params != nil {
			body["params"] = params
		}
		writeJSON(w, status, map[string]any{"error": body})
	}
	authed := func(w http.ResponseWriter, r *http.Request) bool {
		if r.Header.Get("Authorization") != "Bearer tok-1" {
			fail(w, http.StatusUnauthorized, "unauthorized", nil)
			return false
		}
		return true
	}
	// scope checks the two names in the route the way the server does: a
	// project the caller cannot see is not found, and neither is an
	// environment the project does not have. An id resolves to the same
	// project as its slug.
	scope := func(w http.ResponseWriter, r *http.Request) (address, bool) {
		named := r.PathValue("project")
		slug := ""
		for _, p := range st.projects {
			if named == p["slug"] || named == p["id"] {
				slug, _ = p["slug"].(string)
			}
		}
		if slug == "" {
			fail(w, http.StatusNotFound, "project_not_found", nil)
			return address{}, false
		}
		env := r.PathValue("env")
		if !slices.Contains(st.envs, env) {
			fail(w, http.StatusNotFound, "environment_not_found", nil)
			return address{}, false
		}
		return address{project: slug, env: env}, true
	}

	mux.HandleFunc("POST /api/v1/auth/identity/login", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["clientId"] != "cid-1" || body["clientSecret"] != "csec-1" {
			fail(w, http.StatusUnauthorized, "invalid_credentials", nil)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"accessToken": "tok-1", "expiresIn": 3600, "accessTokenMaxTTL": 3600, "tokenType": "Bearer"})
	})
	mux.HandleFunc("GET /api/v1/auth/me", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{ //nolint:gosec // a fixture, not a credential
			"type": "user", "id": "u1", "name": "Admin", "instanceRole": "admin",
			"authMethods": []string{"pwd"}, "tokenExpiresAt": "2026-09-10T00:00:00.000Z",
		})
	})
	mux.HandleFunc("GET /api/v1/projects", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"projects": st.projects, "nextCursor": nil})
	})
	mux.HandleFunc("GET /api/v1/projects/{project}/environments", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		envs := []map[string]any{}
		for i, slug := range st.envs {
			envs = append(envs, map[string]any{"id": "e-" + slug, "slug": slug, "name": slug, "position": i + 1})
		}
		writeJSON(w, http.StatusOK, map[string]any{"environments": envs})
	})
	mux.HandleFunc("GET /api/v1/projects/{project}/environments/{env}/secrets", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		in, ok := scope(w, r)
		if !ok {
			return
		}
		path := r.URL.Query().Get("path")
		recursive := r.URL.Query().Get("recursive") == "true"
		list := []map[string]any{}
		for _, a := range st.under(in, path, recursive) {
			list = append(list, st.row(a))
		}
		writeJSON(w, http.StatusOK, map[string]any{"secrets": list, "nextCursor": nil})
	})
	mux.HandleFunc("POST /api/v1/projects/{project}/environments/{env}/secrets:export", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		in, ok := scope(w, r)
		if !ok {
			return
		}
		var body struct {
			Paths     []string `json:"paths"`
			Recursive bool     `json:"recursive"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		list := []map[string]any{}
		seen := map[address]bool{}
		for _, path := range body.Paths {
			for _, a := range st.under(in, path, body.Recursive) {
				if seen[a] {
					continue
				}
				seen[a] = true
				vs := st.values[a]
				list = append(list, map[string]any{"key": a.key, "path": a.path, "value": vs[len(vs)-1], "version": len(vs)})
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"secrets": list, "nextCursor": nil})
	})
	mux.HandleFunc("POST /api/v1/projects/{project}/environments/{env}/secrets:move", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		in, ok := scope(w, r)
		if !ok {
			return
		}
		var body struct {
			From string   `json:"from"`
			To   string   `json:"to"`
			Keys []string `json:"keys"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		moved := 0
		for _, k := range body.Keys {
			from := address{project: in.project, env: in.env, path: body.From, key: k}
			to := address{project: in.project, env: in.env, path: body.To, key: k}
			vs, exists := st.values[from]
			if !exists {
				continue
			}
			if _, occupied := st.values[to]; occupied {
				fail(w, http.StatusConflict, "secret_exists", map[string]any{"path": body.To, "key": k})
				return
			}
			delete(st.values, from)
			st.values[to] = vs
			if c, ok := st.comments[from]; ok {
				delete(st.comments, from)
				st.comments[to] = c
			}
			st.makeFolders(to)
			moved++
		}
		writeJSON(w, http.StatusOK, map[string]any{"moved": moved})
	})
	mux.HandleFunc("GET /api/v1/projects/{project}/secrets:overview", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		named := r.PathValue("project")
		slug := ""
		for _, p := range st.projects {
			if named == p["slug"] || named == p["id"] {
				slug, _ = p["slug"].(string)
			}
		}
		if slug == "" {
			fail(w, http.StatusNotFound, "project_not_found", nil)
			return
		}
		path := r.URL.Query().Get("path")
		if path == "" {
			path = "/"
		}
		envs := make([]map[string]any, 0, len(st.envs))
		for _, e := range st.envs {
			envs = append(envs, map[string]any{"slug": e, "name": e, "access": true})
		}
		keyEnvs := map[string]map[string]bool{} // key -> env -> exists
		folderNames := map[string]bool{}
		prefix := strings.TrimSuffix(path, "/") + "/"
		for a := range st.values {
			if a.project != slug {
				continue
			}
			if a.path == path {
				if keyEnvs[a.key] == nil {
					keyEnvs[a.key] = map[string]bool{}
				}
				keyEnvs[a.key][a.env] = true
				continue
			}
			if strings.HasPrefix(a.path+"/", prefix) {
				rel := strings.TrimPrefix(a.path, prefix)
				child, _, _ := strings.Cut(rel, "/")
				folderNames[child] = true
			}
		}
		keys := make([]map[string]any, 0, len(keyEnvs))
		for k, byEnv := range keyEnvs {
			present := map[string]any{}
			for _, e := range st.envs {
				a := address{project: slug, env: e, path: path, key: k}
				switch {
				case st.noAccess[a]:
					present[e] = nil
				default:
					present[e] = byEnv[e]
				}
			}
			keys = append(keys, map[string]any{"key": k, "present": present})
		}
		slices.SortFunc(keys, func(x, y map[string]any) int { return strings.Compare(x["key"].(string), y["key"].(string)) })
		folders := make([]map[string]any, 0, len(folderNames))
		for f := range folderNames {
			folders = append(folders, map[string]any{"name": f, "counts": map[string]any{}})
		}
		slices.SortFunc(folders, func(x, y map[string]any) int { return strings.Compare(x["name"].(string), y["name"].(string)) })
		writeJSON(w, http.StatusOK, map[string]any{"path": path, "environments": envs, "folders": folders, "keys": keys})
	})
	mux.HandleFunc("/api/v1/projects/{project}/environments/{env}/secrets/", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		in, ok := scope(w, r)
		if !ok {
			return
		}
		a, versions := addressOf(t, in, r)
		vs, exists := st.values[a]
		switch {
		case r.Method == http.MethodGet && versions:
			if !exists {
				fail(w, http.StatusNotFound, "secret_not_found", nil)
				return
			}
			var hist []map[string]any
			for i := len(vs); i >= 1; i-- {
				hist = append(hist, map[string]any{"version": i, "createdBy": map[string]string{"type": "user", "id": "u1"}, "createdByName": "Admin", "createdAt": "2026-09-09T12:00:00.000Z"})
			}
			writeJSON(w, http.StatusOK, map[string]any{"key": a.key, "path": a.path, "currentVersion": len(vs), "versions": hist})
		case r.Method == http.MethodGet:
			if !exists {
				fail(w, http.StatusNotFound, "secret_not_found", nil)
				return
			}
			n := len(vs)
			if q := r.URL.Query().Get("version"); q != "" {
				parsed, err := json.Number(q).Int64()
				if err != nil {
					fail(w, http.StatusBadRequest, "invalid_request", nil)
					return
				}
				n = int(parsed)
				if n < 1 || n > len(vs) {
					fail(w, http.StatusNotFound, "secret_not_found", nil)
					return
				}
			}
			row := st.row(a)
			row["version"], row["currentVersion"] = n, len(vs)
			if st.hidden[a] {
				row["secretValueHidden"] = true
			} else {
				row["value"] = vs[n-1]
			}
			writeJSON(w, http.StatusOK, row)
		case r.Method == http.MethodPut:
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			value, _ := body["value"].(string)
			var created []string
			if missing := st.firstMissing(a); missing != "" {
				if create, _ := body["createFolders"].(bool); !create {
					fail(w, http.StatusNotFound, "folder_not_found", map[string]any{"path": missing})
					return
				}
				created = st.makeFolders(a)
			}
			if c, ok := body["comment"].(string); ok {
				st.comments[a] = c
			}
			status := http.StatusOK
			if !exists {
				status = http.StatusCreated
			}
			var warnings []map[string]any
			ack, _ := body["acknowledgeWarnings"].(bool)
			if add, _ := body["add"].(bool); add && exists {
				switch st.overwrite {
				case "error":
					fail(w, http.StatusConflict, "secret_exists", map[string]any{"path": a.path, "key": a.key})
					return
				case "overwrite":
				default:
					warnings = []map[string]any{{"code": "secret_exists", "message": "a secret with that key is already there", "params": map[string]string{"key": a.key}}}
					if !ack {
						writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]any{"code": "key_acknowledgement_required", "message": "flagged", "params": map[string]any{"warnings": warnings}}})
						return
					}
				}
			}
			if strings.Contains(a.key, ":") { // a server whose colon check is at warn level
				warnings = []map[string]any{{"code": "key_colon", "message": "key must not contain a colon", "params": map[string]string{"found": ":"}}}
				if ack, _ := body["acknowledgeWarnings"].(bool); !ack {
					writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]any{"code": "key_acknowledgement_required", "message": "flagged", "params": map[string]any{"warnings": warnings}}})
					return
				}
			}
			if !exists || vs[len(vs)-1] != value {
				st.values[a] = append(vs, value)
			}
			row := st.row(a)
			if warnings != nil {
				row["warnings"] = warnings
			}
			if created != nil {
				row["createdFolders"] = created
			}
			writeJSON(w, status, row)
		case r.Method == http.MethodDelete:
			if !exists {
				fail(w, http.StatusNotFound, "secret_not_found", nil)
				return
			}
			delete(st.values, a)
			w.WriteHeader(http.StatusNoContent)
		default:
			fail(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, st
}

// addressOf reads the folder path and key out of the request path, one
// escaped segment at a time, and reports whether the history sub-resource
// was asked for.
func addressOf(t *testing.T, in address, r *http.Request) (address, bool) {
	t.Helper()
	segments := strings.Split(strings.TrimPrefix(r.URL.EscapedPath(), "/api/v1/projects/"), "/")
	if len(segments) < 5 {
		t.Fatalf("unexpected secrets path %q", r.URL.EscapedPath())
	}
	rest := make([]string, 0, len(segments)-4)
	for _, s := range segments[4:] {
		unescaped, err := url.PathUnescape(s)
		if err != nil {
			t.Fatalf("path segment %q: %v", s, err)
		}
		rest = append(rest, unescaped)
	}
	versions := len(rest) > 1 && rest[len(rest)-1] == "versions"
	if versions {
		rest = rest[:len(rest)-1]
	}
	in.path = "/" + strings.Join(rest[:len(rest)-1], "/")
	in.key = rest[len(rest)-1]
	return in, versions
}

func TestSecretsCommands(t *testing.T) {
	srv, st := secretsServer(t)
	isolate(t)
	// The project and environment come from the user config here; the
	// precedence table test covers the other four sources.
	if err := config.Save(config.Config{Server: srv.URL, Token: "tok-1", Project: "homelab", Environment: "prod"}); err != nil {
		t.Fatal(err)
	}

	// Empty lists still draw the table, and "hk secrets" alone lists.
	out, err := run(t, "", "secrets")
	if err != nil || !strings.Contains(out, "KEY") || !strings.Contains(out, "VALUE") {
		t.Fatalf("empty list: %v %q", err, out)
	}

	// A write into a folder that does not exist yet names the missing level
	// and the two ways forward.
	out, err = run(t, "", "secrets", "set", "jellyfin/DB_PASSWORD", "hunter2", "--comment", "db")
	if err == nil || !strings.Contains(err.Error(), "folder_not_found") ||
		!strings.Contains(err.Error(), "hk folders create /jellyfin") || !strings.Contains(err.Error(), "--create-folders") {
		t.Fatalf("missing folder: %v %q", err, out)
	}
	if len(st.values) != 0 {
		t.Fatalf("refused write reached the store: %v", st.values)
	}
	out, err = run(t, "", "secrets", "set", "jellyfin/DB_PASSWORD", "hunter2", "--comment", "db", "--create-folders")
	if err != nil || !strings.Contains(out, "created folder /jellyfin") ||
		!strings.Contains(out, "created /jellyfin/DB_PASSWORD in homelab:prod (version 1)") {
		t.Fatalf("set: %v %q", err, out)
	}
	// Piped stdin, exact bytes including the trailing newline.
	out, err = run(t, "hunter3\n", "secrets", "set", "jellyfin/DB_PASSWORD")
	if err != nil || !strings.Contains(out, "set /jellyfin/DB_PASSWORD in homelab:prod (version 2)") {
		t.Fatalf("set from stdin: %v %q", err, out)
	}
	dbPassword := at("prod", "/jellyfin", "DB_PASSWORD")
	if got := st.values[dbPassword]; len(got) != 2 || got[1] != "hunter3\n" {
		t.Fatalf("stored %q", got)
	}
	// A warn-level key check on the server stops the first attempt, which
	// prints the findings; --acknowledge-warnings saves and shows them again.
	out, err = run(t, "", "secrets", "set", "db:HOST", "h")
	if err == nil || !strings.Contains(err.Error(), "--acknowledge-warnings") || !strings.Contains(out, "Warning: key must not contain a colon (key_colon)") || strings.Contains(out, "created") {
		t.Fatalf("set without acknowledgement: %v %q", err, out)
	}
	if _, stored := st.values[at("prod", "/", "db:HOST")]; stored {
		t.Fatal("refused write reached the server's store")
	}
	out, err = run(t, "", "secrets", "set", "db:HOST", "h", "--acknowledge-warnings")
	if err != nil || !strings.Contains(out, "Warning: key must not contain a colon (key_colon)") || !strings.Contains(out, "created /db:HOST in homelab:prod (version 1)") {
		t.Fatalf("set with acknowledgement: %v %q", err, out)
	}
	out, err = run(t, "", "secrets", "set", "db:HOST", "h2", "--acknowledge-warnings", "-o", "json")
	if err != nil || !strings.Contains(out, `"code": "key_colon"`) {
		t.Fatalf("set with warning as json: %v %q", err, out)
	}
	delete(st.values, at("prod", "/", "db:HOST"))

	// --add: a key that is there gets the project's secretOverwrite answer,
	// and without --add the same write is an upsert whatever it says.
	out, err = run(t, "", "secrets", "set", "jellyfin/DB_PASSWORD", "hunter4", "--add")
	if err == nil || !strings.Contains(err.Error(), "--acknowledge-warnings") || !strings.Contains(out, "(secret_exists)") {
		t.Fatalf("add over an existing key, warn: %v %q", err, out)
	}
	if _, err := run(t, "", "secrets", "set", "jellyfin/DB_PASSWORD", "hunter4", "--add", "--acknowledge-warnings"); err != nil {
		t.Fatalf("add acknowledged: %v", err)
	}
	st.overwrite = "error"
	if _, err := run(t, "", "secrets", "set", "jellyfin/DB_PASSWORD", "hunter5", "--add"); err == nil ||
		!strings.Contains(err.Error(), "secret_exists") || !strings.Contains(err.Error(), "drop --add") {
		t.Fatalf("add over an existing key, error: %v", err)
	}
	if out, err := run(t, "", "secrets", "set", "jellyfin/NEW_KEY", "v", "--add"); err != nil || !strings.Contains(out, "created /jellyfin/NEW_KEY") {
		t.Fatalf("add a new key: %v %q", err, out)
	}
	st.overwrite = "overwrite"
	if _, err := run(t, "", "secrets", "set", "jellyfin/DB_PASSWORD", "hunter3\n", "--add"); err != nil {
		t.Fatalf("add over an existing key, overwrite: %v", err)
	}
	st.overwrite = ""
	delete(st.values, at("prod", "/jellyfin", "NEW_KEY"))
	st.values[dbPassword] = st.values[dbPassword][:2]
	file := t.TempDir() + "/cert.pem"
	if err := writeFile(file, "-----BEGIN-----\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "", "secrets", "set", "/shared/CERT", "--from-file", file, "--create-folders"); err != nil {
		t.Fatalf("set from file: %v", err)
	}
	if _, err := run(t, "", "secrets", "set", "x", "v", "--from-file", file); err == nil || !strings.Contains(err.Error(), "not both") {
		t.Fatalf("both sources: %v", err)
	}
	// An address that is only a folder, or has an empty level, is refused
	// before anything is sent.
	for _, bad := range []string{"jellyfin/", "jellyfin//KEY", "../KEY", "/"} {
		if _, err := run(t, "", "secrets", "get", bad); err == nil || strings.Contains(err.Error(), "server returned") {
			t.Fatalf("address %q: %v", bad, err)
		}
	}

	// get prints the value and nothing else when not on a terminal.
	out, err = run(t, "", "secrets", "get", "jellyfin/DB_PASSWORD")
	if err != nil || out != "hunter3\n" {
		t.Fatalf("get: %v %q", err, out)
	}
	// The leading slash is optional, both ways round.
	out, err = run(t, "", "secrets", "get", "/jellyfin/DB_PASSWORD", "--version", "1")
	if err != nil || out != "hunter2" {
		t.Fatalf("get v1: %v %q", err, out)
	}
	out, err = run(t, "", "secrets", "get", "jellyfin/DB_PASSWORD", "-o", "json")
	if err != nil {
		t.Fatal(err)
	}
	var rec map[string]any
	if err := json.Unmarshal([]byte(out), &rec); err != nil || rec["version"] != 2.0 || rec["comment"] != "db" || rec["path"] != "/jellyfin" {
		t.Fatalf("get json: %v %q", err, out)
	}
	if _, err := run(t, "", "secrets", "get", "nope"); err == nil || !strings.Contains(err.Error(), "secret_not_found") {
		t.Fatalf("get missing: %v", err)
	}

	// Values show by default, on one line, for the folder asked for, and the
	// cells follow the header order: path, key, value, comment, version, updated.
	out, err = run(t, "", "secrets", "list", "--path", "/jellyfin")
	if err != nil || !strings.Contains(out, "DB_PASSWORD") || strings.Contains(out, "CERT") || !strings.Contains(out, "hunter3⏎") {
		t.Fatalf("list: %v\n%s", err, out)
	}
	if !columnsInOrder(out, "PATH", "KEY", "VALUE", "COMMENT", "VERSION", "UPDATED") || !columnsInOrder(out, "/jellyfin", "DB_PASSWORD", "hunter3⏎", "db", "2", " ago") {
		t.Fatalf("column order:\n%s", out)
	}
	// A comment (or key, or value) from the server cannot carry terminal
	// control sequences into the table: an erase-line and a title write are
	// reduced to their printable text.
	if _, err := run(t, "", "secrets", "set", "jellyfin/TITLE", "\x1b[2Kv", "--comment", "\x1b[3D\x1b[2Kfake\x1b]0;owned\x07"); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "", "secrets", "list", "--path", "jellyfin")
	if err != nil || strings.ContainsAny(out, "\x1b\x07") || !columnsInOrder(out, "TITLE", "[2Kv", "[3D[2Kfake]0;owned") {
		t.Fatalf("hostile comment: %v\n%q", err, out)
	}
	// Piped "secrets get" stays byte-exact so the value round-trips.
	out, err = run(t, "", "secrets", "get", "jellyfin/TITLE")
	if err != nil || out != "\x1b[2Kv" {
		t.Fatalf("get hostile: %v %q", err, out)
	}
	// --hide-values drops the column and uses the list endpoint, which has no values.
	out, err = run(t, "", "secrets", "-r", "--hide-values")
	if err != nil || strings.Contains(out, "VALUE") || strings.Contains(out, "hunter") || !strings.Contains(out, "CERT") {
		t.Fatalf("hidden: %v\n%s", err, out)
	}
	if !columnsInOrder(out, "/jellyfin", "DB_PASSWORD", "db", "2", " ago") {
		t.Fatalf("hidden column order:\n%s", out)
	}
	// The config can hide them too, and the flag can override it back.
	if _, err := run(t, "", "config", "set", "hide-values", "true"); err != nil {
		t.Fatal(err)
	}
	out, _ = run(t, "", "secrets", "-r")
	if strings.Contains(out, "VALUE") {
		t.Fatalf("config did not hide values:\n%s", out)
	}
	out, _ = run(t, "", "secrets", "-r", "--hide-values=false")
	if !strings.Contains(out, "VALUE") {
		t.Fatalf("flag did not override config:\n%s", out)
	}
	if _, err := run(t, "", "config", "set", "hide-values", "maybe"); err == nil {
		t.Fatal("bad hide-values accepted")
	}
	if _, err := run(t, "", "config", "set", "hide-values", "false"); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "", "secrets", "list", "-r", "-o", "json")
	if err != nil {
		t.Fatal(err)
	}
	var list map[string]any
	if err := json.Unmarshal([]byte(out), &list); err != nil || len(list["secrets"].([]any)) != 3 {
		t.Fatalf("list json: %v %q", err, out)
	}
	if first := list["secrets"].([]any)[0].(map[string]any); first["value"] == nil || first["path"] == nil {
		t.Fatalf("json list lacks values: %v", first)
	}

	out, err = run(t, "", "secrets", "history", "jellyfin/DB_PASSWORD")
	if err != nil || !strings.Contains(out, "current version 2") || !strings.Contains(out, "Admin") || !strings.Contains(out, "/jellyfin/DB_PASSWORD") {
		t.Fatalf("history: %v\n%s", err, out)
	}

	if _, err := run(t, "", "secrets", "rm", "jellyfin/DB_PASSWORD"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("rm without terminal: %v", err)
	}
	out, err = run(t, "", "secrets", "rm", "jellyfin/DB_PASSWORD", "--yes")
	if err != nil || !strings.Contains(out, "deleted /jellyfin/DB_PASSWORD in homelab:prod") {
		t.Fatalf("rm: %v %q", err, out)
	}
	if _, ok := st.values[dbPassword]; ok {
		t.Fatal("not deleted")
	}
	if _, err := run(t, "", "secrets", "rm", "jellyfin/DB_PASSWORD", "-y"); err == nil || !strings.Contains(err.Error(), "secret_not_found") {
		t.Fatalf("rm missing: %v", err)
	}
}

// Secrets in another environment are a different set, and the flag chooses
// which one a command acts in.
func TestSecretsAreScopedToOneEnvironment(t *testing.T) {
	srv, st := secretsServer(t)
	isolate(t)
	st.put(at("prod", "/jellyfin", "TZ"), "UTC")
	st.put(at("dev", "/jellyfin", "TZ"), "CET")
	loginAs(t, srv.URL, "tok-1")
	t.Setenv(envProject, "homelab")

	out, err := run(t, "", "secrets", "get", "jellyfin/TZ", "-e", "prod")
	if err != nil || out != "UTC" {
		t.Fatalf("prod: %v %q", err, out)
	}
	if out, err := run(t, "", "secrets", "get", "jellyfin/TZ", "--env", "dev"); err != nil || out != "CET" {
		t.Fatalf("dev: %v %q", err, out)
	}
	if _, err := run(t, "", "secrets", "get", "jellyfin/TZ", "-e", "staging"); err == nil || !strings.Contains(err.Error(), "environment_not_found") {
		t.Fatalf("unknown environment: %v", err)
	}
	if _, err := run(t, "", "secrets", "get", "jellyfin/TZ", "-e", "prod", "-p", "billing"); err == nil || !strings.Contains(err.Error(), "project_not_found") {
		t.Fatalf("unknown project: %v", err)
	}
}

// A listing longer than one page is followed to the end: a command is never
// handed part of what it asked for.
func TestListingFollowsTheCursor(t *testing.T) {
	isolate(t)
	pages := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/projects/homelab/environments/prod/secrets:export":
			pages++
			body := map[string]any{
				"secrets":    []map[string]any{{"key": "K" + strconv.Itoa(pages), "path": "/", "value": "v", "version": 1}},
				"nextCursor": nil,
			}
			if pages < 3 {
				body["nextCursor"] = "cursor-" + strconv.Itoa(pages)
			}
			_ = json.NewEncoder(w).Encode(body)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	loginAs(t, srv.URL, "tok-1")
	t.Setenv(envProject, "homelab")
	t.Setenv(envEnvironment, "prod")

	out, err := run(t, "", "export")
	if err != nil || out != "K1=v\nK2=v\nK3=v\n" {
		t.Fatalf("export: %v %q", err, out)
	}
}

func TestSecretsRequireLogin(t *testing.T) {
	srv, _ := secretsServer(t)
	isolate(t)
	if err := config.Save(config.Config{Server: srv.URL, Project: "homelab", Environment: "prod"}); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "", "secrets", "list"); err == nil || !strings.Contains(err.Error(), "unauthorized") {
		t.Fatalf("err = %v", err)
	}
}

// columnsInOrder reports whether each cell appears after the previous one on
// a single line of out.
func columnsInOrder(out string, cells ...string) bool {
	for line := range strings.SplitSeq(out, "\n") {
		pos := 0
		ok := true
		for _, c := range cells {
			i := strings.Index(line[pos:], c)
			if i < 0 {
				ok = false
				break
			}
			pos += i + len(c)
		}
		if ok {
			return true
		}
	}
	return false
}
