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

// groupsServer is an in-memory groups API with the real routes, plus the
// slice of identities and users that group membership resolves against.
func groupsServer(t *testing.T) *httptest.Server {
	t.Helper()

	type member struct {
		id, kind, refID, refName, refEmail, refStatus, createdAt string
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
		members: []*member{
			{id: "m-1", kind: "user", refID: "u-1", refName: "Dana Okafor", refEmail: "dana@example.com", refStatus: "active", createdAt: "2026-09-01T00:00:00.000Z"},
			// Sam has not accepted the invitation yet: no name, so the NAME
			// fallback to "invited" is what a table shows instead.
			{id: "m-2", kind: "user", refID: "u-2", refName: "", refEmail: "sam@example.com", refStatus: "invited", createdAt: "2026-09-05T00:00:00.000Z"},
		},
		projects: []map[string]any{{
			"id": "p-1", "slug": "homelab", "name": "Homelab",
			"roles": []map[string]any{{"id": "ra-1", "role": "admin", "isTemporary": false, "expired": false}},
		}},
	}}
	users := []map[string]string{{"id": "u-1", "email": "dana@example.com", "name": "Dana Okafor"}}
	identities := []map[string]string{{"id": "i-1", "name": "jellyfin"}}
	groupN, memberN := 1, 2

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
		row := map[string]any{"id": m.id, "subject": map[string]string{"type": m.kind, "id": m.refID},
			"createdAt": m.createdAt, "user": nil, "identity": nil}
		ref := map[string]any{"id": m.refID, "name": m.refName}
		if m.kind == "user" {
			ref["email"], ref["photoUrl"] = m.refEmail, nil
			status := m.refStatus
			if status == "" {
				status = "active"
			}
			ref["status"] = status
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
	mux.HandleFunc("GET /api/v1/auth/me", authed(instanceMe))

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
	mux.HandleFunc("DELETE /api/v1/groups/{id}", authed(func(w http.ResponseWriter, r *http.Request) {
		for k, g := range groups {
			if g.id == r.PathValue("id") {
				groups = append(groups[:k], groups[k+1:]...)
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		fail(w, http.StatusNotFound, "group_not_found")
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
	mux.HandleFunc("POST /api/v1/groups/{id}/members", authed(func(w http.ResponseWriter, r *http.Request) {
		g := findGroup(r.PathValue("id"))
		if g == nil {
			fail(w, http.StatusNotFound, "group_not_found")
			return
		}
		var body struct {
			Subject struct{ Type, ID string } `json:"subject"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		m := &member{kind: body.Subject.Type, createdAt: "2026-09-11T00:00:00.000Z"}
		switch body.Subject.Type {
		case "user":
			var found bool
			for _, u := range users {
				if u["id"] == body.Subject.ID {
					m.refID, m.refName, m.refEmail, found = u["id"], u["name"], u["email"], true
				}
			}
			if !found {
				fail(w, http.StatusNotFound, "user_not_found")
				return
			}
		case "identity":
			var found bool
			for _, i := range identities {
				if i["id"] == body.Subject.ID {
					m.refID, m.refName, found = i["id"], i["name"], true
				}
			}
			if !found {
				fail(w, http.StatusNotFound, "identity_not_found")
				return
			}
		}
		memberN++
		m.id = fmt.Sprintf("m-%d", memberN)
		g.members = append(g.members, m)
		writeJSON(w, http.StatusCreated, memberJSON(m))
	}))
	mux.HandleFunc("DELETE /api/v1/groups/{id}/members/{memberId}", authed(func(w http.ResponseWriter, r *http.Request) {
		g := findGroup(r.PathValue("id"))
		if g == nil {
			fail(w, http.StatusNotFound, "group_not_found")
			return
		}
		for k, m := range g.members {
			if m.id == r.PathValue("memberId") {
				g.members = append(g.members[:k], g.members[k+1:]...)
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		fail(w, http.StatusNotFound, "membership_not_found")
	}))
	mux.HandleFunc("GET /api/v1/identities", authed(func(w http.ResponseWriter, _ *http.Request) {
		list := make([]map[string]any, 0, len(identities))
		for _, i := range identities {
			list = append(list, map[string]any{"id": i["id"], "name": i["name"], "clientId": "c-" + i["id"],
				"allowPatterns": []string{}, "lastLoginAt": nil, "createdAt": "2026-09-01T00:00:00.000Z", "updatedAt": "2026-09-01T00:00:00.000Z"})
		}
		writeJSON(w, http.StatusOK, map[string]any{"identities": list})
	}))
	mux.HandleFunc("GET /api/v1/users", authed(func(w http.ResponseWriter, r *http.Request) {
		search := r.URL.Query().Get("search")
		list := []map[string]any{}
		for _, u := range users {
			if strings.EqualFold(u["email"], search) {
				list = append(list, map[string]any{"id": u["id"], "email": u["email"]})
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"users": list, "nextCursor": nil})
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
	if err != nil || !columnsInOrder(out, "Platform", "platform", "none", "2") {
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
	// A member who has not accepted their invitation has no name and
	// UserRef carries no email, so the table says "invited" instead of
	// leaving the cell blank.
	if !columnsInOrder(out, "invited", "user") {
		t.Fatalf("show output lacks the invited member's row:\n%s", out)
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
	if len(members) != 2 {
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

func TestGroupsAddAndRemove(t *testing.T) {
	srv := groupsServer(t)
	isolate(t)
	if err := config.Save(config.Config{Server: srv.URL, Token: "tok-1"}); err != nil {
		t.Fatal(err)
	}

	if _, err := run(t, "", "groups", "add", "platform"); err == nil || !strings.Contains(err.Error(), "give at least one --user or --identity") {
		t.Fatalf("add with nothing: %v", err)
	}
	out, err := run(t, "", "groups", "add", "platform", "--user", "dana@example.com", "--identity", "jellyfin")
	if err != nil || !strings.Contains(out, "added dana@example.com, jellyfin to platform") {
		t.Fatalf("add: %v %q", err, out)
	}
	if _, err := run(t, "", "groups", "add", "platform", "--user", "ghost@example.com"); err == nil || !strings.Contains(err.Error(), `no user with email "ghost@example.com"`) {
		t.Fatalf("unknown user: %v", err)
	}
	if _, err := run(t, "", "groups", "add", "platform", "--user", "not-an-email"); err == nil || !strings.Contains(err.Error(), "--user must be an email or id") {
		t.Fatalf("bad user ref: %v", err)
	}

	out, err = run(t, "", "groups", "show", "platform", "-o", "json")
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if members, _ := got["members"].([]any); len(members) != 4 {
		t.Fatalf("expected 4 members after add: %v", got["members"])
	}

	if _, err := run(t, "", "groups", "remove", "platform", "--identity", "jellyfin"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("remove without confirmation: %v", err)
	}
	out, err = run(t, "", "groups", "remove", "platform", "--identity", "jellyfin", "--yes")
	if err != nil || !strings.Contains(out, "removed jellyfin from platform") {
		t.Fatalf("remove: %v %q", err, out)
	}
	if _, err := run(t, "", "groups", "remove", "platform", "--identity", "jellyfin", "-y"); err == nil || !strings.Contains(err.Error(), "is not a member of platform") {
		t.Fatalf("remove non-member: %v", err)
	}
}

func TestGroupsRm(t *testing.T) {
	srv := groupsServer(t)
	isolate(t)
	if err := config.Save(config.Config{Server: srv.URL, Token: "tok-1"}); err != nil {
		t.Fatal(err)
	}

	if _, err := run(t, "", "groups", "rm", "platform"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("rm without confirmation: %v", err)
	}
	out, err := run(t, "", "groups", "rm", "platform", "--yes")
	if err != nil || !strings.Contains(out, "This removes platform's access from:") || !strings.Contains(out, "homelab") || !strings.Contains(out, "deleted platform") {
		t.Fatalf("rm: %v\n%s", err, out)
	}
	if _, err := run(t, "", "groups", "show", "platform"); err == nil || !strings.Contains(err.Error(), `no group "platform"`) {
		t.Fatalf("group still exists: %v", err)
	}
}
