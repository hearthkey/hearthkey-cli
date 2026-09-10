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

// identitiesServer is an in-memory identities API with the real routes.
func identitiesServer(t *testing.T) *httptest.Server {
	t.Helper()
	type identity struct {
		ID            string   `json:"id"`
		Name          string   `json:"name"`
		ClientID      string   `json:"clientId"`
		AllowPatterns []string `json:"allowPatterns"`
		LastLoginAt   *string  `json:"lastLoginAt"`
		CreatedAt     string   `json:"createdAt"`
		UpdatedAt     string   `json:"updatedAt"`
		secret        string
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
		return map[string]any{"id": i.ID, "name": i.Name, "clientId": i.ClientID, "allowPatterns": i.AllowPatterns,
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
	mux.HandleFunc("GET /api/v1/identities", authed(func(w http.ResponseWriter, _ *http.Request) {
		list := []*identity{}
		list = append(list, ids...)
		writeJSON(w, http.StatusOK, map[string]any{"identities": list})
	}))
	mux.HandleFunc("POST /api/v1/identities", authed(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name          string   `json:"name"`
			AllowPatterns []string `json:"allowPatterns"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		for _, i := range ids {
			if i.Name == body.Name {
				fail(w, http.StatusConflict, "conflict")
				return
			}
		}
		n++
		i := &identity{ID: fmt.Sprintf("00000000-0000-0000-0000-%012d", n), Name: body.Name,
			ClientID: fmt.Sprintf("10000000-0000-0000-0000-%012d", n), AllowPatterns: body.AllowPatterns,
			CreatedAt: "2026-09-09T12:00:00.000Z", UpdatedAt: "2026-09-09T12:00:00.000Z", secret: "secret-" + body.Name}
		if i.AllowPatterns == nil {
			i.AllowPatterns = []string{}
		}
		ids = append(ids, i)
		writeJSON(w, http.StatusCreated, withSecret(i))
	}))
	mux.HandleFunc("PATCH /api/v1/identities/{id}", authed(func(w http.ResponseWriter, r *http.Request) {
		i := find(r.PathValue("id"))
		if i == nil {
			fail(w, http.StatusNotFound, "not_found")
			return
		}
		var body struct {
			Name          *string   `json:"name"`
			AllowPatterns *[]string `json:"allowPatterns"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Name != nil {
			i.Name = *body.Name
		}
		if body.AllowPatterns != nil {
			i.AllowPatterns = *body.AllowPatterns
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
	if err != nil || !strings.Contains(out, "NAME") || !strings.Contains(out, "CLIENT ID") {
		t.Fatalf("empty list: %v %q", err, out)
	}

	// Create prints the secret once as ready-to-paste variables.
	out, err = run(t, "", "identities", "create", "jellyfin", "--allow", "jellyfin/*", "--allow", "shared/TZ")
	if err != nil {
		t.Fatalf("create: %v\n%s", err, out)
	}
	for _, want := range []string{"created jellyfin (allow: jellyfin/*, shared/TZ)", "HEARTHKEY_SERVER", srv.URL,
		"HEARTHKEY_CLIENT_ID", "10000000-0000-0000-0000-000000000001", "HEARTHKEY_CLIENT_SECRET", "secret-jellyfin", "only this once"} {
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
	if err := json.Unmarshal([]byte(out), &rec); err != nil || rec["clientSecret"] != "secret-homeassistant" || len(rec["allowPatterns"].([]any)) != 0 {
		t.Fatalf("create json: %v %q", err, out)
	}

	// The list never shows secrets; an empty pattern list is called out.
	out, err = run(t, "", "identities", "list")
	if err != nil || strings.Contains(out, "secret-") || !strings.Contains(out, "never") || !strings.Contains(out, "(nothing)") {
		t.Fatalf("list: %v\n%s", err, out)
	}
	if !columnsInOrder(out, "jellyfin", "10000000-0000-0000-0000-000000000001", "jellyfin/*, shared/TZ", "never") {
		t.Fatalf("list columns:\n%s", out)
	}

	// allow replaces the list; identities resolve by name, id or client id.
	out, err = run(t, "", "identities", "allow", "jellyfin", "jellyfin/*", "shared/*")
	if err != nil || !strings.Contains(out, "jellyfin may read: jellyfin/*, shared/*") {
		t.Fatalf("allow: %v %q", err, out)
	}
	out, err = run(t, "", "identities", "allow", "00000000-0000-0000-0000-000000000001")
	if err != nil || !strings.Contains(out, "jellyfin may read: (nothing)") {
		t.Fatalf("allow by id: %v %q", err, out)
	}
	out, err = run(t, "", "identities", "allow", "10000000-0000-0000-0000-000000000001", "*")
	if err != nil || !strings.Contains(out, "jellyfin may read: *") {
		t.Fatalf("allow by client id: %v %q", err, out)
	}
	if _, err := run(t, "", "identities", "allow", "nope", "*"); err == nil || !strings.Contains(err.Error(), `no identity named "nope"`) {
		t.Fatalf("unknown: %v", err)
	}
	out, err = run(t, "", "identities", "rename", "JELLYFIN", "Jellyfin Server")
	if err != nil || !strings.Contains(out, "renamed jellyfin to Jellyfin Server") {
		t.Fatalf("rename: %v %q", err, out)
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
	if err := json.Unmarshal([]byte(out), &list); err != nil || len(list["identities"]) != 1 || list["identities"][0]["name"] != "Jellyfin Server" {
		t.Fatalf("list json: %v %q", err, out)
	}
}
