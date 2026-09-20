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

// groupsServer is an in-memory groups API with the real routes.
func groupsServer(t *testing.T) *httptest.Server {
	t.Helper()

	type member struct {
		id, kind, refID, refName, createdAt string
	}
	type group struct {
		id, name, slug, description string
		instanceRole                *string
		createdAt, updatedAt        string
		members                     []*member
		projects                    []map[string]any
	}
	groups := []*group{{
		id: "g-1", name: "Platform", slug: "platform", description: "Infra folks",
		createdAt: "2026-09-01T00:00:00.000Z", updatedAt: "2026-09-01T00:00:00.000Z",
		members: []*member{{id: "m-1", kind: "user", refID: "u-1", refName: "Dana Okafor", createdAt: "2026-09-01T00:00:00.000Z"}},
		projects: []map[string]any{{
			"id": "p-1", "slug": "homelab", "name": "Homelab",
			"roles": []map[string]any{{"id": "ra-1", "role": "admin", "isTemporary": false, "expired": false}},
		}},
	}}
	groupN := 1

	writeJSON := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	fail := func(w http.ResponseWriter, status int, code string) {
		writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": code}})
	}
	findGroup := func(id string) *group {
		for _, g := range groups {
			if g.id == id {
				return g
			}
		}
		return nil
	}
	groupJSON := func(g *group) map[string]any {
		var role any
		if g.instanceRole != nil {
			role = *g.instanceRole
		}
		return map[string]any{
			"id": g.id, "name": g.name, "slug": g.slug, "description": g.description,
			"instanceRole": role, "canCreateProjects": false, "source": "local",
			"memberCount": len(g.members), "createdAt": g.createdAt, "updatedAt": g.updatedAt,
		}
	}
	memberJSON := func(m *member) map[string]any {
		row := map[string]any{"id": m.id, "createdAt": m.createdAt, "user": nil, "identity": nil}
		ref := map[string]any{"id": m.refID, "name": m.refName}
		if m.kind == "user" {
			ref["photoUrl"] = nil
			ref["status"] = "active"
			row["user"] = ref
		} else {
			row["identity"] = ref
		}
		return row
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

	mux.HandleFunc("GET /api/v1/groups", authed(func(w http.ResponseWriter, _ *http.Request) {
		list := make([]map[string]any, 0, len(groups))
		for _, g := range groups {
			list = append(list, groupJSON(g))
		}
		writeJSON(w, http.StatusOK, map[string]any{"groups": list, "nextCursor": nil})
	}))
	mux.HandleFunc("POST /api/v1/groups", authed(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name, Slug, Description string
			InstanceRole            *string `json:"instanceRole"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		slug := body.Slug
		if slug == "" {
			slug = strings.ToLower(body.Name)
		}
		for _, g := range groups {
			if g.slug == slug {
				fail(w, http.StatusConflict, "group_slug_taken")
				return
			}
		}
		groupN++
		g := &group{id: fmt.Sprintf("g-%d", groupN), name: body.Name, slug: slug, description: body.Description,
			instanceRole: body.InstanceRole, createdAt: "2026-09-10T00:00:00.000Z", updatedAt: "2026-09-10T00:00:00.000Z"}
		groups = append(groups, g)
		writeJSON(w, http.StatusCreated, groupJSON(g))
	}))
	mux.HandleFunc("GET /api/v1/groups/{id}", authed(func(w http.ResponseWriter, r *http.Request) {
		g := findGroup(r.PathValue("id"))
		if g == nil {
			fail(w, http.StatusNotFound, "group_not_found")
			return
		}
		body := groupJSON(g)
		body["projects"] = g.projects
		writeJSON(w, http.StatusOK, body)
	}))
	mux.HandleFunc("PATCH /api/v1/groups/{id}", authed(func(w http.ResponseWriter, r *http.Request) {
		g := findGroup(r.PathValue("id"))
		if g == nil {
			fail(w, http.StatusNotFound, "group_not_found")
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if v, ok := body["name"]; ok {
			g.name = v.(string)
		}
		if v, ok := body["slug"]; ok {
			g.slug = v.(string)
		}
		if v, ok := body["description"]; ok {
			g.description = v.(string)
		}
		if raw, ok := body["instanceRole"]; ok {
			if raw == nil {
				g.instanceRole = nil
			} else {
				s := raw.(string)
				g.instanceRole = &s
			}
		}
		writeJSON(w, http.StatusOK, groupJSON(g))
	}))
	mux.HandleFunc("GET /api/v1/groups/{id}/members", authed(func(w http.ResponseWriter, r *http.Request) {
		g := findGroup(r.PathValue("id"))
		if g == nil {
			fail(w, http.StatusNotFound, "group_not_found")
			return
		}
		list := make([]map[string]any, 0, len(g.members))
		for _, m := range g.members {
			list = append(list, memberJSON(m))
		}
		writeJSON(w, http.StatusOK, map[string]any{"members": list, "nextCursor": nil})
	}))

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestGroupsListShow(t *testing.T) {
	srv := groupsServer(t)
	isolate(t)
	if err := config.Save(config.Config{Server: srv.URL, Token: "tok-1"}); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, "", "groups")
	if err != nil || !columnsInOrder(out, "Platform", "platform", "none", "1") {
		t.Fatalf("list: %v\n%s", err, out)
	}

	out, err = run(t, "", "groups", "show", "platform")
	if err != nil {
		t.Fatalf("show: %v\n%s", err, out)
	}
	for _, want := range []string{"Platform", "platform", "Infra folks", "Dana Okafor", "user", "homelab", "admin"} {
		if !strings.Contains(out, want) {
			t.Fatalf("show output lacks %q:\n%s", want, out)
		}
	}

	out, err = run(t, "", "group", "show", "platform", "-o", "json")
	if err != nil {
		t.Fatalf("show json: %v\n%s", err, out)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got["slug"] != "platform" {
		t.Fatalf("show json slug: %v", got)
	}
	members, _ := got["members"].([]any)
	if len(members) != 1 {
		t.Fatalf("show json members: %v", got["members"])
	}
	projects, _ := got["projects"].([]any)
	if len(projects) != 1 {
		t.Fatalf("show json projects: %v", got["projects"])
	}

	if _, err := run(t, "", "groups", "show", "nope"); err == nil || !strings.Contains(err.Error(), `no group "nope"`) {
		t.Fatalf("unknown group: %v", err)
	}
}

func TestGroupsCreateAndUpdate(t *testing.T) {
	srv := groupsServer(t)
	isolate(t)
	if err := config.Save(config.Config{Server: srv.URL, Token: "tok-1"}); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, "", "groups", "create", "Ops", "--description", "On call", "--role", "member")
	if err != nil || !strings.Contains(out, "created ops") {
		t.Fatalf("create: %v %q", err, out)
	}
	out, err = run(t, "", "groups", "create", "Storage", "--slug", "storage-team", "-o", "json")
	if err != nil {
		t.Fatalf("create json: %v\n%s", err, out)
	}
	var rec map[string]any
	if err := json.Unmarshal([]byte(out), &rec); err != nil || rec["slug"] != "storage-team" || rec["instanceRole"] != nil {
		t.Fatalf("create json: %v %q", err, out)
	}
	if _, err := run(t, "", "groups", "create", "Bad", "--role", "owner"); err == nil || !strings.Contains(err.Error(), "--role must be admin or member") {
		t.Fatalf("bad role: %v", err)
	}
	if _, err := run(t, "", "groups", "create", "Ops"); err == nil || !strings.Contains(err.Error(), "group_slug_taken") {
		t.Fatalf("duplicate slug: %v", err)
	}

	out, err = run(t, "", "groups", "update", "ops", "--description", "Site reliability")
	if err != nil || !strings.Contains(out, "updated ops") {
		t.Fatalf("update: %v %q", err, out)
	}
	out, err = run(t, "", "groups", "update", "ops", "--name", "Operations", "--role", "admin", "-o", "json")
	if err != nil {
		t.Fatalf("update json: %v\n%s", err, out)
	}
	if err := json.Unmarshal([]byte(out), &rec); err != nil || rec["name"] != "Operations" || rec["instanceRole"] != "admin" {
		t.Fatalf("update result: %v %q", err, out)
	}
	out, err = run(t, "", "groups", "update", "ops", "--role", "none", "-o", "json")
	if err != nil {
		t.Fatalf("clear role: %v\n%s", err, out)
	}
	if err := json.Unmarshal([]byte(out), &rec); err != nil || rec["instanceRole"] != nil {
		t.Fatalf("cleared role: %v %q", err, out)
	}
	if _, err := run(t, "", "groups", "update", "ops"); err == nil || !strings.Contains(err.Error(), "nothing to change") {
		t.Fatalf("no fields: %v", err)
	}
	if _, err := run(t, "", "groups", "update", "ops", "--role", "boss"); err == nil || !strings.Contains(err.Error(), "--role must be admin, member or none") {
		t.Fatalf("bad role on update: %v", err)
	}
}
