package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-cli/internal/config"
)

// secretsServer is a small in-memory secrets API keyed like the real one.
func secretsServer(t *testing.T) (*httptest.Server, map[string][]string) {
	t.Helper()
	values := map[string][]string{} // key -> versions, oldest first
	comments := map[string]string{}
	mux := http.NewServeMux()
	writeJSON := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	fail := func(w http.ResponseWriter, status int, code string) {
		writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": code}})
	}
	keyOf := func(r *http.Request) (string, bool) {
		rest := strings.TrimPrefix(r.URL.RawPath, "/api/v1/secrets/")
		if r.URL.RawPath == "" {
			rest = strings.TrimPrefix(r.URL.Path, "/api/v1/secrets/")
		}
		versions := strings.HasSuffix(rest, "/versions")
		rest = strings.TrimSuffix(rest, "/versions")
		key, _ := url.PathUnescape(rest)
		return key, versions
	}
	mux.HandleFunc("POST /api/v1/auth/identity/login", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["clientId"] != "cid-1" || body["clientSecret"] != "csec-1" {
			fail(w, http.StatusUnauthorized, "invalid_credentials")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"accessToken": "tok-1", "expiresIn": 3600, "accessTokenMaxTTL": 3600, "tokenType": "Bearer"})
	})
	mux.HandleFunc("POST /api/v1/secrets:export", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok-1" {
			fail(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		var body struct {
			Prefixes []string `json:"prefixes"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		list := []map[string]any{}
		for k, vs := range values {
			match := len(body.Prefixes) == 0
			for _, p := range body.Prefixes {
				match = match || strings.HasPrefix(k, p)
			}
			if match {
				list = append(list, map[string]any{"key": k, "value": vs[len(vs)-1], "currentVersion": len(vs), "version": len(vs), "comment": comments[k], "updatedAt": "2026-09-09T12:00:00.000Z"})
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"secrets": list, "limit": 1000, "truncated": false})
	})
	mux.HandleFunc("/api/v1/secrets", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok-1" {
			fail(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		prefix := r.URL.Query().Get("prefix")
		var list []map[string]any
		for k, vs := range values {
			if strings.HasPrefix(k, prefix) {
				list = append(list, map[string]any{"key": k, "version": len(vs), "comment": comments[k], "updatedAt": "2026-09-09T12:00:00.000Z"})
			}
		}
		if list == nil {
			list = []map[string]any{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"secrets": list, "limit": 1000, "truncated": false})
	})
	mux.HandleFunc("/api/v1/secrets/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok-1" {
			fail(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		key, versions := keyOf(r)
		vs, ok := values[key]
		switch {
		case r.Method == http.MethodGet && versions:
			if !ok {
				fail(w, http.StatusNotFound, "not_found")
				return
			}
			var hist []map[string]any
			for i := len(vs); i >= 1; i-- {
				hist = append(hist, map[string]any{"version": i, "createdBy": map[string]string{"type": "user", "id": "u1"}, "createdByName": "Admin", "createdAt": "2026-09-09T12:00:00.000Z"})
			}
			writeJSON(w, http.StatusOK, map[string]any{"key": key, "currentVersion": len(vs), "versions": hist})
		case r.Method == http.MethodGet:
			if !ok {
				fail(w, http.StatusNotFound, "not_found")
				return
			}
			n := len(vs)
			if q := r.URL.Query().Get("version"); q != "" {
				if _, err := json.Number(q).Int64(); err != nil {
					fail(w, http.StatusBadRequest, "invalid_request")
					return
				}
				n = int(mustInt(q))
				if n < 1 || n > len(vs) {
					fail(w, http.StatusNotFound, "not_found")
					return
				}
			}
			writeJSON(w, http.StatusOK, map[string]any{"key": key, "value": vs[n-1], "version": n, "currentVersion": len(vs), "comment": comments[key]})
		case r.Method == http.MethodPut:
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			value, _ := body["value"].(string)
			if c, ok := body["comment"].(string); ok {
				comments[key] = c
			}
			status := http.StatusOK
			if !ok {
				status = http.StatusCreated
			}
			var warnings []map[string]any
			if strings.Contains(key, ":") { // a server whose colon check is at warn level
				warnings = []map[string]any{{"code": "key_colon", "message": "key must not contain a colon", "params": map[string]string{"found": ":"}}}
				if ack, _ := body["acknowledgeWarnings"].(bool); !ack {
					writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]any{"code": "key_acknowledgement_required", "message": "flagged", "params": map[string]any{"warnings": warnings}}})
					return
				}
			}
			if !ok || vs[len(vs)-1] != value {
				values[key] = append(vs, value)
			}
			res := map[string]any{"key": key, "version": len(values[key]), "comment": comments[key]}
			if warnings != nil {
				res["warnings"] = warnings
			}
			writeJSON(w, status, res)
		case r.Method == http.MethodDelete:
			if !ok {
				fail(w, http.StatusNotFound, "not_found")
				return
			}
			delete(values, key)
			w.WriteHeader(http.StatusNoContent)
		default:
			fail(w, http.StatusMethodNotAllowed, "method_not_allowed")
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, values
}

func mustInt(s string) int64 {
	n, _ := json.Number(s).Int64()
	return n
}

func TestSecretsCommands(t *testing.T) {
	srv, values := secretsServer(t)
	isolate(t)
	if err := config.Save(config.Config{Server: srv.URL, Token: "tok-1"}); err != nil {
		t.Fatal(err)
	}

	// Empty lists still draw the table, and "hk secrets" alone lists.
	out, err := run(t, "", "secrets")
	if err != nil || !strings.Contains(out, "KEY") || !strings.Contains(out, "VALUE") {
		t.Fatalf("empty list: %v %q", err, out)
	}

	out, err = run(t, "", "secrets", "set", "jellyfin/DB_PASSWORD", "hunter2", "--comment", "db")
	if err != nil || !strings.Contains(out, "created jellyfin/DB_PASSWORD (version 1)") {
		t.Fatalf("set: %v %q", err, out)
	}
	// Piped stdin, exact bytes including the trailing newline.
	out, err = run(t, "hunter3\n", "secrets", "set", "jellyfin/DB_PASSWORD")
	if err != nil || !strings.Contains(out, "set jellyfin/DB_PASSWORD (version 2)") {
		t.Fatalf("set from stdin: %v %q", err, out)
	}
	if got := values["jellyfin/DB_PASSWORD"]; len(got) != 2 || got[1] != "hunter3\n" {
		t.Fatalf("stored %q", got)
	}
	// A warn-level key check on the server stops the first attempt, which
	// prints the findings; --acknowledge-warnings saves and shows them again.
	out, err = run(t, "", "secrets", "set", "db:HOST", "h")
	if err == nil || !strings.Contains(err.Error(), "--acknowledge-warnings") || !strings.Contains(out, "Warning: key must not contain a colon (key_colon)") || strings.Contains(out, "created") {
		t.Fatalf("set without acknowledgement: %v %q", err, out)
	}
	if _, stored := values["db:HOST"]; stored {
		t.Fatal("refused write reached the server's store")
	}
	out, err = run(t, "", "secrets", "set", "db:HOST", "h", "--acknowledge-warnings")
	if err != nil || !strings.Contains(out, "Warning: key must not contain a colon (key_colon)") || !strings.Contains(out, "created db:HOST (version 1)") {
		t.Fatalf("set with acknowledgement: %v %q", err, out)
	}
	out, err = run(t, "", "secrets", "set", "db:HOST", "h2", "--acknowledge-warnings", "-o", "json")
	if err != nil || !strings.Contains(out, `"code": "key_colon"`) {
		t.Fatalf("set with warning as json: %v %q", err, out)
	}
	delete(values, "db:HOST")
	file := t.TempDir() + "/cert.pem"
	if err := writeFile(file, "-----BEGIN-----\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "", "secrets", "set", "shared/CERT", "--from-file", file); err != nil {
		t.Fatalf("set from file: %v", err)
	}
	if _, err := run(t, "", "secrets", "set", "x", "v", "--from-file", file); err == nil || !strings.Contains(err.Error(), "not both") {
		t.Fatalf("both sources: %v", err)
	}
	// The key "app/versions" is percent-encoded on the wire.
	if _, err := run(t, "", "secrets", "set", "app/versions", "1.0"); err != nil {
		t.Fatalf("set app/versions: %v", err)
	}
	if _, ok := values["app/versions"]; !ok {
		t.Fatalf("keys stored: %v", values)
	}

	// get prints the value and nothing else when not on a terminal.
	out, err = run(t, "", "secrets", "get", "jellyfin/DB_PASSWORD")
	if err != nil || out != "hunter3\n" {
		t.Fatalf("get: %v %q", err, out)
	}
	out, err = run(t, "", "secrets", "get", "jellyfin/DB_PASSWORD", "--version", "1")
	if err != nil || out != "hunter2" {
		t.Fatalf("get v1: %v %q", err, out)
	}
	out, err = run(t, "", "secrets", "get", "jellyfin/DB_PASSWORD", "-o", "json")
	if err != nil {
		t.Fatal(err)
	}
	var rec map[string]any
	if err := json.Unmarshal([]byte(out), &rec); err != nil || rec["version"] != 2.0 || rec["comment"] != "db" {
		t.Fatalf("get json: %v %q", err, out)
	}
	if _, err := run(t, "", "secrets", "get", "nope"); err == nil || !strings.Contains(err.Error(), "not_found") {
		t.Fatalf("get missing: %v", err)
	}

	// Values show by default, on one line, with the prefix applied, and the
	// cells follow the header order: key, value, comment, version, updated.
	out, err = run(t, "", "secrets", "list", "--prefix", "jellyfin/")
	if err != nil || !strings.Contains(out, "jellyfin/DB_PASSWORD") || strings.Contains(out, "shared/CERT") || !strings.Contains(out, "hunter3⏎") {
		t.Fatalf("list: %v\n%s", err, out)
	}
	if !columnsInOrder(out, "KEY", "VALUE", "COMMENT", "VERSION", "UPDATED") || !columnsInOrder(out, "jellyfin/DB_PASSWORD", "hunter3⏎", "db", "2", " ago") {
		t.Fatalf("column order:\n%s", out)
	}
	// A comment (or key, or value) from the server cannot carry terminal
	// control sequences into the table: an erase-line and a title write are
	// reduced to their printable text.
	if _, err := run(t, "", "secrets", "set", "jellyfin/TITLE", "\x1b[2Kv", "--comment", "\x1b[3D\x1b[2Kfake\x1b]0;owned\x07"); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "", "secrets", "list", "--prefix", "jellyfin/TITLE")
	if err != nil || strings.ContainsAny(out, "\x1b\x07") || !columnsInOrder(out, "jellyfin/TITLE", "[2Kv", "[3D[2Kfake]0;owned") {
		t.Fatalf("hostile comment: %v\n%q", err, out)
	}
	// Piped "secrets get" stays byte-exact so the value round-trips.
	out, err = run(t, "", "secrets", "get", "jellyfin/TITLE")
	if err != nil || out != "\x1b[2Kv" {
		t.Fatalf("get hostile: %v %q", err, out)
	}
	// --hide-values drops the column and uses the list endpoint, which has no values.
	out, err = run(t, "", "secrets", "--hide-values")
	if err != nil || strings.Contains(out, "VALUE") || strings.Contains(out, "hunter") || !strings.Contains(out, "shared/CERT") {
		t.Fatalf("hidden: %v\n%s", err, out)
	}
	if !columnsInOrder(out, "jellyfin/DB_PASSWORD", "db", "2", " ago") {
		t.Fatalf("hidden column order:\n%s", out)
	}
	// The config can hide them too, and the flag can override it back.
	if _, err := run(t, "", "config", "set", "hide-values", "true"); err != nil {
		t.Fatal(err)
	}
	out, _ = run(t, "", "secrets")
	if strings.Contains(out, "VALUE") {
		t.Fatalf("config did not hide values:\n%s", out)
	}
	out, _ = run(t, "", "secrets", "--hide-values=false")
	if !strings.Contains(out, "VALUE") {
		t.Fatalf("flag did not override config:\n%s", out)
	}
	if _, err := run(t, "", "config", "set", "hide-values", "maybe"); err == nil {
		t.Fatal("bad hide-values accepted")
	}
	if _, err := run(t, "", "config", "set", "hide-values", "false"); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "", "secrets", "list", "-o", "json")
	if err != nil {
		t.Fatal(err)
	}
	var list map[string]any
	if err := json.Unmarshal([]byte(out), &list); err != nil || len(list["secrets"].([]any)) != 4 {
		t.Fatalf("list json: %v %q", err, out)
	}
	if first := list["secrets"].([]any)[0].(map[string]any); first["value"] == nil {
		t.Fatalf("json list lacks values: %v", first)
	}

	out, err = run(t, "", "secrets", "history", "jellyfin/DB_PASSWORD")
	if err != nil || !strings.Contains(out, "current version 2") || !strings.Contains(out, "Admin") {
		t.Fatalf("history: %v\n%s", err, out)
	}

	if _, err := run(t, "", "secrets", "rm", "jellyfin/DB_PASSWORD"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("rm without terminal: %v", err)
	}
	out, err = run(t, "", "secrets", "rm", "jellyfin/DB_PASSWORD", "--yes")
	if err != nil || !strings.Contains(out, "deleted jellyfin/DB_PASSWORD") {
		t.Fatalf("rm: %v %q", err, out)
	}
	if _, ok := values["jellyfin/DB_PASSWORD"]; ok {
		t.Fatal("not deleted")
	}
	if _, err := run(t, "", "secrets", "rm", "jellyfin/DB_PASSWORD", "-y"); err == nil || !strings.Contains(err.Error(), "not_found") {
		t.Fatalf("rm missing: %v", err)
	}
}

func TestSecretsRequireLogin(t *testing.T) {
	srv, _ := secretsServer(t)
	isolate(t)
	if err := config.Save(config.Config{Server: srv.URL}); err != nil {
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
