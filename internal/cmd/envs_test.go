package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// estore is envsServer's contents: one project, homelab, with a handful of
// environments the caller may reorder, rename and delete.
type estore struct {
	envs []map[string]any // slug, name, position (float64 once through JSON)
}

func (s *estore) find(slug string) map[string]any {
	for _, e := range s.envs {
		if e["slug"] == slug {
			return e
		}
	}
	return nil
}

// envsServer is a small in-memory environments API, scoped to one project
// "homelab" with dev, staging and prod, each with one folder holding one
// secret so "envs list" has something to count.
func envsServer(t *testing.T) (*httptest.Server, *estore) {
	t.Helper()
	st := &estore{envs: []map[string]any{
		{"id": "e-dev", "slug": "dev", "name": "Development", "position": 1},
		{"id": "e-staging", "slug": "staging", "name": "Staging", "position": 2},
		{"id": "e-prod", "slug": "prod", "name": "Production", "position": 3},
	}}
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
	renumber := func() {
		slices.SortFunc(st.envs, func(a, b map[string]any) int {
			pa, pb := a["position"].(int), b["position"].(int)
			return pa - pb
		})
		for i, e := range st.envs {
			e["position"] = i + 1
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/projects", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"projects":   []map[string]any{{"id": "p-homelab", "slug": "homelab", "name": "Homelab", "isMember": true}},
			"nextCursor": nil,
		})
	})
	mux.HandleFunc("GET /api/v1/projects/{project}/environments", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		if r.PathValue("project") != "homelab" {
			fail(w, http.StatusNotFound, "project_not_found", nil)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"environments": st.envs})
	})
	mux.HandleFunc("POST /api/v1/projects/{project}/environments", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		var body struct {
			Slug     string
			Name     string
			Position *int
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if st.find(body.Slug) != nil {
			fail(w, http.StatusConflict, "environment_slug_taken", nil)
			return
		}
		name := body.Name
		if name == "" {
			name = body.Slug
		}
		pos := len(st.envs) + 1
		if body.Position != nil {
			pos = *body.Position
			for _, x := range st.envs {
				if x["position"].(int) >= pos {
					x["position"] = x["position"].(int) + 1
				}
			}
		}
		e := map[string]any{"id": "e-" + body.Slug, "slug": body.Slug, "name": name, "position": pos}
		st.envs = append(st.envs, e)
		renumber()
		writeJSON(w, http.StatusOK, st.find(body.Slug))
	})
	mux.HandleFunc("PATCH /api/v1/projects/{project}/environments/{env}", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		e := st.find(r.PathValue("env"))
		if e == nil {
			fail(w, http.StatusNotFound, "environment_not_found", nil)
			return
		}
		var body struct {
			Name         *string
			Slug         *string
			Position     *int
			RewriteRules bool `json:"rewriteRules"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Slug != nil && *body.Slug == "prod" && r.PathValue("env") != "prod" {
			fail(w, http.StatusConflict, "environment_slug_taken", nil)
			return
		}
		if body.Slug != nil && *body.Slug == "old-name" && !body.RewriteRules {
			fail(w, http.StatusConflict, "environment_slug_in_use", map[string]any{"roles": 2, "privileges": 1, "organizationRoles": 0, "organizationPrivileges": 0, "guardrails": 0})
			return
		}
		if body.Slug != nil && *body.Slug == "org-named" {
			fail(w, http.StatusConflict, "environment_slug_in_use", map[string]any{"roles": 0, "privileges": 0, "organizationRoles": 1, "organizationPrivileges": 0, "guardrails": 2})
			return
		}
		if body.Name != nil {
			e["name"] = *body.Name
		}
		if body.Slug != nil {
			e["slug"] = *body.Slug
		}
		if body.Position != nil {
			for _, x := range st.envs {
				if x["slug"] != e["slug"] && x["position"].(int) >= *body.Position {
					x["position"] = x["position"].(int) + 1
				}
			}
			e["position"] = *body.Position
			renumber()
		}
		writeJSON(w, http.StatusOK, e)
	})
	mux.HandleFunc("DELETE /api/v1/projects/{project}/environments/{env}", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		e := st.find(r.PathValue("env"))
		if e == nil {
			fail(w, http.StatusNotFound, "environment_not_found", nil)
			return
		}
		if r.URL.Query().Get("confirm") != e["slug"] {
			fail(w, http.StatusBadRequest, "confirmation_mismatch", nil)
			return
		}
		for i, x := range st.envs {
			if x["slug"] == e["slug"] {
				st.envs = append(st.envs[:i], st.envs[i+1:]...)
				break
			}
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /api/v1/projects/{project}/environments/{env}/secrets", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		if st.find(r.PathValue("env")) == nil {
			fail(w, http.StatusNotFound, "environment_not_found", nil)
			return
		}
		secrets := []map[string]any{}
		if r.PathValue("env") == "prod" {
			secrets = append(secrets, map[string]any{
				"id": "s1", "key": "TZ", "path": "/jellyfin", "comment": "", "version": 1, "secretValueHidden": false,
				"updatedBy": map[string]string{"type": "user", "id": "u1"}, "updatedByName": "Admin",
				"createdAt": "2026-09-09T12:00:00.000Z", "updatedAt": "2026-09-09T12:00:00.000Z",
			}, map[string]any{
				"id": "s2", "key": "PUID", "path": "/jellyfin", "comment": "", "version": 1, "secretValueHidden": false,
				"updatedBy": map[string]string{"type": "user", "id": "u1"}, "updatedByName": "Admin",
				"createdAt": "2026-09-09T12:00:00.000Z", "updatedAt": "2026-09-09T12:00:00.000Z",
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{"secrets": secrets, "nextCursor": nil})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, st
}

func TestEnvsCommands(t *testing.T) {
	srv, st := envsServer(t)
	isolate(t)
	loginAs(t, srv.URL, "tok-1")
	t.Setenv(envProject, "homelab")

	// list: SECRETS is the total across the whole environment, computed
	// from the secret listing. There is no FOLDERS column: the folders are
	// the project's, the same in every environment.
	out, err := run(t, "", "envs")
	if err != nil || !columnsInOrder(out, "#", "SLUG", "NAME", "SECRETS") || strings.Contains(out, "FOLDERS") ||
		!columnsInOrder(out, "1", "dev", "Development", "0") ||
		!columnsInOrder(out, "3", "prod", "Production", "2") {
		t.Fatalf("list: %v\n%s", err, out)
	}
	// hk environments and hk env are the same group.
	if out2, err := run(t, "", "environments", "list", "-p", "homelab"); err != nil || out2 != out {
		t.Fatalf("alias environments: %v %q", err, out2)
	}
	if _, err := run(t, "", "envs", "list", "-p", "nope"); err == nil || !strings.Contains(err.Error(), "project_not_found") {
		t.Fatalf("unknown project: %v", err)
	}

	// create: appended by default, or inserted at a position.
	out, err = run(t, "", "envs", "create", "qa", "--name", "QA", "--position", "2")
	if err != nil || !strings.Contains(out, "created environment qa (QA) in homelab") {
		t.Fatalf("create: %v %q", err, out)
	}
	if got := st.find("qa")["position"]; got != 2 {
		t.Fatalf("qa position = %v", got)
	}
	if got := st.find("staging")["position"]; got != 3 {
		t.Fatalf("staging pushed back = %v", got)
	}
	if _, err := run(t, "", "envs", "create", "qa"); err == nil || !strings.Contains(err.Error(), "environment_slug_taken") {
		t.Fatalf("duplicate: %v", err)
	}

	// update: renaming a display name is unconditional; a slug collision or
	// one still in use by a role or privilege is refused with a hint.
	out, err = run(t, "", "envs", "update", "qa", "--name", "Quality")
	if err != nil || !strings.Contains(out, "updated qa") {
		t.Fatalf("update name: %v %q", err, out)
	}
	if _, err := run(t, "", "envs", "update", "qa", "--slug", "prod"); err == nil || !strings.Contains(err.Error(), "environment_slug_taken") {
		t.Fatalf("update slug taken: %v", err)
	}
	if _, err := run(t, "", "envs", "update", "qa"); err == nil || !strings.Contains(err.Error(), "nothing to change") {
		t.Fatalf("update nothing: %v", err)
	}
	if _, err := run(t, "", "envs", "update", "qa", "--rewrite-rules"); err == nil || !strings.Contains(err.Error(), "--slug") {
		t.Fatalf("rewrite-rules alone: %v", err)
	}
	// The fake server treats a rename to "old-name" as one a role or
	// privilege already names, the way a real rename check would.
	out, err = run(t, "", "envs", "update", "qa", "--slug", "old-name")
	if err == nil || !strings.Contains(err.Error(), "environment_slug_in_use") ||
		!strings.Contains(err.Error(), "This project's 2 roles and 1 privilege still name the old slug") || !strings.Contains(err.Error(), "--rewrite-rules") ||
		strings.Contains(err.Error(), "organization") {
		t.Fatalf("slug in use: %v %q", err, out)
	}
	// What the project's organization names is never rewritten from it.
	_, err = run(t, "", "envs", "update", "qa", "--slug", "org-named", "--rewrite-rules")
	if err == nil || !strings.Contains(err.Error(), "Its organization names it too (1 custom role, 2 guardrails)") ||
		strings.Contains(err.Error(), "This project's") {
		t.Fatalf("slug named by the organization: %v", err)
	}
	out, err = run(t, "", "envs", "update", "qa", "--slug", "old-name", "--rewrite-rules")
	if err != nil || !strings.Contains(out, "updated old-name") {
		t.Fatalf("slug in use with rewrite-rules: %v %q", err, out)
	}

	// move: --before, --after and --position all land it at the same spot.
	out, err = run(t, "", "envs", "move", "old-name", "--before", "dev")
	if err != nil || !strings.Contains(out, "moved old-name to position 1") {
		t.Fatalf("move before: %v %q", err, out)
	}
	out, err = run(t, "", "envs", "move", "old-name", "--after", "dev")
	if err != nil || !strings.Contains(out, "moved old-name to position 2") {
		t.Fatalf("move after: %v %q", err, out)
	}
	if _, err := run(t, "", "envs", "move", "old-name"); err == nil || !strings.Contains(err.Error(), "exactly one") {
		t.Fatalf("move nothing: %v", err)
	}
	if _, err := run(t, "", "envs", "move", "old-name", "--position", "1", "--before", "dev"); err == nil || !strings.Contains(err.Error(), "exactly one") {
		t.Fatalf("move both: %v", err)
	}
	if _, err := run(t, "", "envs", "move", "old-name", "--before", "nope"); err == nil || !strings.Contains(err.Error(), `no environment "nope"`) {
		t.Fatalf("move unknown reference: %v", err)
	}

	// rm needs --confirm to equal the slug.
	if _, err := run(t, "", "envs", "rm", "old-name"); err == nil || !strings.Contains(err.Error(), "confirm") {
		t.Fatalf("rm without confirm: %v", err)
	}
	if _, err := run(t, "", "envs", "rm", "old-name", "--confirm", "wrong"); err == nil || !strings.Contains(err.Error(), "confirmation_mismatch") {
		t.Fatalf("rm wrong confirm: %v", err)
	}
	out, err = run(t, "", "envs", "rm", "old-name", "--confirm", "old-name")
	if err != nil || !strings.Contains(out, "deleted old-name") {
		t.Fatalf("rm: %v %q", err, out)
	}
	if st.find("old-name") != nil {
		t.Fatal("not deleted")
	}
}
