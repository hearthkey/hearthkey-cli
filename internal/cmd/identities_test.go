package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-cli/internal/config"
)

// identitiesServer is an in-memory identities API with the real routes. An
// identity starts with no access of its own; there is nothing here for
// "allow" to read or write any more.
func identitiesServer(t *testing.T) *httptest.Server {
	t.Helper()
	type identity struct {
		ID          string  `json:"id"`
		Name        string  `json:"name"`
		ClientID    string  `json:"clientId"`
		LastLoginAt *string `json:"lastLoginAt"`
		CreatedAt   string  `json:"createdAt"`
		UpdatedAt   string  `json:"updatedAt"`
		secret      string
	}
	var ids []*identity
	n := 0
	writeJSON := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	fail := func(w http.ResponseWriter, status int, code string) {
		writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": code}})
	}
	withSecret := func(i *identity) map[string]any {
		return map[string]any{"id": i.ID, "name": i.Name, "clientId": i.ClientID,
			"lastLoginAt": i.LastLoginAt, "createdAt": i.CreatedAt, "updatedAt": i.UpdatedAt, "clientSecret": i.secret}
	}
	find := func(id string) *identity {
		for _, i := range ids {
			if i.ID == id {
				return i
			}
		}
		return nil
	}
	mux := http.NewServeMux()
	authed := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer tok-1" {
				fail(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			h(w, r)
		}
	}
	mux.HandleFunc("GET /api/v1/auth/me", authed(instanceMe))
	mux.HandleFunc("GET /api/v1/identities", authed(func(w http.ResponseWriter, _ *http.Request) {
		list := []*identity{}
		list = append(list, ids...)
		writeJSON(w, http.StatusOK, map[string]any{"identities": list})
	}))
	mux.HandleFunc("POST /api/v1/identities", authed(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if _, sentAllow := body["allowPatterns"]; sentAllow {
			t.Fatalf("create sent allowPatterns: %v", body)
		}
		name, _ := body["name"].(string)
		for _, i := range ids {
			if i.Name == name {
				fail(w, http.StatusConflict, "conflict")
				return
			}
		}
		n++
		i := &identity{ID: fmt.Sprintf("00000000-0000-0000-0000-%012d", n), Name: name,
			ClientID:  fmt.Sprintf("10000000-0000-0000-0000-%012d", n),
			CreatedAt: "2026-09-09T12:00:00.000Z", UpdatedAt: "2026-09-09T12:00:00.000Z", secret: "secret-" + name}
		ids = append(ids, i)
		writeJSON(w, http.StatusCreated, withSecret(i))
	}))
	mux.HandleFunc("PATCH /api/v1/identities/{id}", authed(func(w http.ResponseWriter, r *http.Request) {
		i := find(r.PathValue("id"))
		if i == nil {
			fail(w, http.StatusNotFound, "not_found")
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if _, sentAllow := body["allowPatterns"]; sentAllow {
			t.Fatalf("update sent allowPatterns: %v", body)
		}
		if name, ok := body["name"].(string); ok {
			i.Name = name
		}
		writeJSON(w, http.StatusOK, i)
	}))
	mux.HandleFunc("POST /api/v1/identities/{id}/rotate", authed(func(w http.ResponseWriter, r *http.Request) {
		i := find(r.PathValue("id"))
		if i == nil {
			fail(w, http.StatusNotFound, "not_found")
			return
		}
		i.secret += "-rotated"
		writeJSON(w, http.StatusOK, withSecret(i))
	}))
	mux.HandleFunc("DELETE /api/v1/identities/{id}", authed(func(w http.ResponseWriter, r *http.Request) {
		for k, i := range ids {
			if i.ID == r.PathValue("id") {
				ids = append(ids[:k], ids[k+1:]...)
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		fail(w, http.StatusNotFound, "not_found")
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestIdentitiesCommands(t *testing.T) {
	srv := identitiesServer(t)
	isolate(t)
	if err := config.Save(config.Config{Server: srv.URL, Token: "tok-1"}); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, "", "identities")
	if err != nil || !strings.Contains(out, "NAME") || !strings.Contains(out, "CLIENT ID") || strings.Contains(out, "ALLOW") {
		t.Fatalf("empty list: %v %q", err, out)
	}

	// Create sends no allowPatterns (checked by the fake server), prints the
	// secret once as ready-to-paste variables, and ends with the "no access
	// yet" hint naming the next step.
	out, err = run(t, "", "identities", "create", "jellyfin")
	if err != nil {
		t.Fatalf("create: %v\n%s", err, out)
	}
	for _, want := range []string{"created identity jellyfin", "HEARTHKEY_SERVER", srv.URL,
		"HEARTHKEY_CLIENT_ID", "10000000-0000-0000-0000-000000000001", "HEARTHKEY_CLIENT_SECRET", "secret-jellyfin",
		"only this once", "It has no access yet.", "hk members add --identity jellyfin --role ROLE"} {
		if !strings.Contains(out, want) {
			t.Fatalf("create output lacks %q:\n%s", want, out)
		}
	}
	if _, err := run(t, "", "identities", "create", "jellyfin"); err == nil || !strings.Contains(err.Error(), "conflict") {
		t.Fatalf("duplicate: %v", err)
	}
	out, err = run(t, "", "identities", "create", "homeassistant", "-o", "json")
	if err != nil {
		t.Fatal(err)
	}
	var rec map[string]any
	if err := json.Unmarshal([]byte(out), &rec); err != nil || rec["clientSecret"] != "secret-homeassistant" {
		t.Fatalf("create json: %v %q", err, out)
	}
	if _, has := rec["allowPatterns"]; has {
		t.Fatalf("create json still carries allowPatterns: %q", out)
	}

	// No --allow flag exists any more.
	if _, err := run(t, "", "identities", "create", "sonarr", "--allow", "sonarr/*"); err == nil {
		t.Fatal("--allow accepted")
	}
	// Nor does the "allow" subcommand.
	if _, err := run(t, "", "identities", "allow", "jellyfin", "*"); err == nil {
		t.Fatal("\"identities allow\" still exists")
	}

	// The list has no ALLOW column and never shows a secret.
	out, err = run(t, "", "identities", "list")
	if err != nil || strings.Contains(out, "secret-") || strings.Contains(out, "ALLOW") || !strings.Contains(out, "never") {
		t.Fatalf("list: %v\n%s", err, out)
	}
	if !columnsInOrder(out, "jellyfin", "10000000-0000-0000-0000-000000000001", "never") {
		t.Fatalf("list columns:\n%s", out)
	}

	// Identities resolve by name, id or client id.
	out, err = run(t, "", "identities", "rename", "JELLYFIN", "Jellyfin Server")
	if err != nil || !strings.Contains(out, "renamed jellyfin to Jellyfin Server") {
		t.Fatalf("rename: %v %q", err, out)
	}
	if _, err := run(t, "", "identities", "rename", "nope", "x"); err == nil || !strings.Contains(err.Error(), `no identity named "nope"`) {
		t.Fatalf("unknown: %v", err)
	}

	// rotate and rm need --yes off a terminal.
	if _, err := run(t, "", "identities", "rotate", "Jellyfin Server"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("rotate without confirmation: %v", err)
	}
	out, err = run(t, "", "identities", "rotate", "Jellyfin Server", "--yes")
	if err != nil || !strings.Contains(out, "rotated the client secret for Jellyfin Server") || !strings.Contains(out, "secret-jellyfin-rotated") {
		t.Fatalf("rotate: %v\n%s", err, out)
	}
	if _, err := run(t, "", "identities", "rm", "homeassistant"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("rm without confirmation: %v", err)
	}
	out, err = run(t, "", "identities", "rm", "homeassistant", "-y")
	if err != nil || !strings.Contains(out, "deleted homeassistant") {
		t.Fatalf("rm: %v %q", err, out)
	}
	out, _ = run(t, "", "identities", "-o", "json")
	var list map[string][]map[string]any
	if err := json.Unmarshal(envelopeRows(t, out, "identities"), &list); err != nil || len(list["identities"]) != 1 || list["identities"][0]["name"] != "Jellyfin Server" {
		t.Fatalf("list json: %v %q", err, out)
	}
	if _, has := list["identities"][0]["allowPatterns"]; has {
		t.Fatalf("list json still carries allowPatterns: %q", out)
	}
}
