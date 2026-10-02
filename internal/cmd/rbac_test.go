package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/hearthkey/hearthkey-cli/internal/config"
)

// The ids the fake server hands out, so a test can name one.
const (
	idErik     = "00000000-0000-0000-0000-000000000001"
	idDana     = "00000000-0000-0000-0000-000000000002"
	idSam      = "00000000-0000-0000-0000-000000000003"
	idPlatform = "00000000-0000-0000-0000-000000000004"
	idJellyfin = "00000000-0000-0000-0000-000000000005"
	idOperator = "00000000-0000-0000-0000-000000000006"

	memErik     = "10000000-0000-0000-0000-000000000001"
	memDana     = "10000000-0000-0000-0000-000000000002"
	memSam      = "10000000-0000-0000-0000-000000000003"
	memPlatform = "10000000-0000-0000-0000-000000000004"
	memJellyfin = "10000000-0000-0000-0000-000000000005"

	idLee  = "00000000-0000-0000-0000-000000000007"
	idAcme = "00000000-0000-0000-0000-0000000000ac"
	memLee = "10000000-0000-0000-0000-000000000007"
)

// operatorRules is a sample custom role: a Jellyfin operator.
const operatorRules = `[
  {"subject": "secrets", "action": ["describeSecret", "readValue"],
   "conditions": {"environment": {"$in": ["dev", "staging"]}, "secretPath": {"$glob": "/jellyfin/**"}}},
  {"subject": "secrets", "action": ["describeSecret", "readValue", "create", "edit"],
   "conditions": {"environment": "dev"}},
  {"subject": "secrets", "inverted": true, "action": ["readValue"],
   "conditions": {"secretName": {"$glob": "*_ROOT_*"}}},
  {"subject": "secret-folders", "action": ["read", "create"]}
]`

// request is one call the CLI made, as the fake server saw it.
type request struct {
	method string
	path   string
	query  url.Values
	body   map[string]any
}

// rbacState is what the fake server holds and what it was asked.
type rbacState struct {
	roles      []map[string]any
	members    []map[string]any
	privileges map[string][]map[string]any
	requests   []request
	// organization owns the project when set; guardrails are its
	// guardrails, nil meaning the caller may not read them.
	organization map[string]any
	guardrails   []map[string]any
}

// last is the most recent request whose path ends in suffix.
func (s *rbacState) last(t *testing.T, method, suffix string) request {
	t.Helper()
	for i := len(s.requests) - 1; i >= 0; i-- {
		if s.requests[i].method == method && strings.HasSuffix(s.requests[i].path, suffix) {
			return s.requests[i]
		}
	}
	t.Fatalf("no %s request ending in %q; saw %v", method, suffix, s.requests)
	return request{}
}

// count is how many requests were made to a path ending in suffix.
func (s *rbacState) count(method, suffix string) int {
	n := 0
	for _, r := range s.requests {
		if r.method == method && strings.HasSuffix(r.path, suffix) {
			n++
		}
	}
	return n
}

// role builds one role row.
func role(id, slug, name string, builtIn bool, rules string, assigned int, hiddenBy string) map[string]any {
	row := map[string]any{
		"slug": slug, "name": name, "description": "", "builtIn": builtIn,
		"permissions": json.RawMessage(rules), "assignedCount": assigned,
		"hidden": hiddenBy != "", "hiddenBy": nil,
		"createdAt": "2026-09-01T12:00:00.000Z", "updatedAt": "2026-09-01T12:00:00.000Z",
	}
	if id != "" {
		row["id"] = id
	}
	if hiddenBy != "" {
		row["hiddenBy"] = hiddenBy
	}
	return row
}

// assignment builds one role assignment of a membership.
func assignment(slug string, until *time.Time) map[string]any {
	row := map[string]any{"id": "a-" + slug, "role": slug, "isTemporary": until != nil, "expired": false}
	if until != nil {
		row["temporaryMode"] = "relative"
		row["temporaryRange"] = "4h"
		row["temporaryAccessEndTime"] = until.Format(time.RFC3339)
	}
	return row
}

// membership builds one membership row around whatever describes its
// subject.
func membership(id, kind, subject string, roles []map[string]any, privileges int, via []map[string]any) map[string]any {
	return map[string]any{
		"id": id, "subject": map[string]string{"type": kind, "id": subject},
		"roles": roles, "privilegeCount": privileges, "viaGroups": via,
		"createdAt": "2026-09-01T12:00:00.000Z",
	}
}

// rbacServer is an in-memory roles, memberships and access API on the real
// routes. It records every request so a test can assert on what was sent.
func rbacServer(t *testing.T) (*httptest.Server, *rbacState) {
	t.Helper()
	until := time.Now().Add(4 * time.Hour)
	state := &rbacState{
		roles: []map[string]any{
			role("", "admin", "Admin", true, `[{"subject": "*", "action": ["*"]}]`, 1, ""),
			role("", "member", "Developer", true, `[{"subject": "secrets", "action": ["describeSecret", "readValue", "create", "edit", "delete"]}]`, 1, ""),
			role("", "viewer", "Viewer", true, `[{"subject": "secrets", "action": ["describeSecret", "readValue"]}]`, 2, "instance"),
			role("", "no-access", "No access", true, `[]`, 1, ""),
			role(idOperator, "jellyfin-operator", "Jellyfin operator", false, operatorRules, 2, ""),
		},
		members: []map[string]any{
			membership(memErik, "user", idErik, []map[string]any{assignment("admin", nil)}, 0, nil),
			membership(memDana, "user", idDana, []map[string]any{assignment("member", &until)}, 0, nil),
			membership(memSam, "user", idSam, nil, 0, []map[string]any{{"slug": "platform", "roles": []string{"viewer"}}}),
			membership(memPlatform, "group", idPlatform, []map[string]any{assignment("viewer", nil)}, 1, nil),
			membership(memJellyfin, "identity", idJellyfin, []map[string]any{assignment("no-access", nil)}, 2, nil),
		},
		privileges: map[string][]map[string]any{},
	}
	state.members[0]["user"] = map[string]any{"id": idErik, "name": "Erik Steinke", "status": "active"}
	state.members[1]["user"] = map[string]any{"id": idDana, "name": "Dana Okafor", "status": "active"}
	state.members[2]["user"] = map[string]any{"id": idSam, "name": "Sam Whitfield", "status": "active"}
	state.members[3]["group"] = map[string]any{"id": idPlatform, "slug": "platform", "name": "Platform", "memberCount": 3}
	state.members[4]["identity"] = map[string]any{"id": idJellyfin, "name": "jellyfin"}
	state.privileges[memPlatform] = []map[string]any{
		{"id": "p-3", "slug": "platform-logs", "expired": false, "isTemporary": false,
			"permissions": json.RawMessage(`[{"subject": "audit-logs", "action": ["read"]}]`)},
	}
	state.privileges[memJellyfin] = []map[string]any{
		{"id": "p-1", "slug": "legacy-tz", "expired": false, "isTemporary": false,
			"permissions": json.RawMessage(`[{"subject": "secrets", "action": ["describeSecret", "readValue"],
				"conditions": {"environment": "prod", "secretPath": "/shared", "secretName": "TZ"}}]`)},
		{"id": "p-2", "slug": "legacy-db", "expired": true, "isTemporary": true,
			"permissions": json.RawMessage(`[{"subject": "secret-folders", "action": ["read"]}]`)},
	}

	writeJSON := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	fail := func(w http.ResponseWriter, status int, code, message string, params map[string]any) {
		body := map[string]any{"code": code, "message": message}
		if params != nil {
			body["params"] = params
		}
		writeJSON(w, status, map[string]any{"error": body})
	}
	record := func(r *http.Request) request {
		rec := request{method: r.Method, path: r.URL.Path, query: r.URL.Query()}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err == nil {
			rec.body = body
		}
		state.requests = append(state.requests, rec)
		return rec
	}
	findRoleRow := func(slug string) map[string]any {
		for _, r := range state.roles {
			if r["slug"] == slug {
				return r
			}
		}
		return nil
	}
	findMember := func(id string) map[string]any {
		for _, m := range state.members {
			if m["id"] == id {
				return m
			}
		}
		return nil
	}

	mux := http.NewServeMux()
	// Every project route is also an organization's: the organization
	// commands send the same requests under /organizations/{org}, and the
	// fake answers them from the same state.
	handle := func(pattern string, h http.HandlerFunc) {
		mux.HandleFunc(pattern, h)
		if strings.Contains(pattern, " /api/v1/projects/{project}/") {
			mux.HandleFunc(strings.Replace(pattern, " /api/v1/projects/{project}/", " /api/v1/organizations/{project}/", 1), h)
		}
	}
	authed := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer tok-1" {
				fail(w, http.StatusUnauthorized, "unauthorized", "unauthorized", nil)
				return
			}
			h(w, r)
		}
	}

	handle("GET /api/v1/projects/{project}/roles", authed(func(w http.ResponseWriter, r *http.Request) {
		record(r)
		writeJSON(w, http.StatusOK, map[string]any{"roles": state.roles, "nextCursor": nil})
	}))
	handle("POST /api/v1/projects/{project}/roles", authed(func(w http.ResponseWriter, r *http.Request) {
		rec := record(r)
		slug, _ := rec.body["slug"].(string)
		if findRoleRow(slug) != nil {
			fail(w, http.StatusConflict, "role_slug_taken", "That slug is already used.", nil)
			return
		}
		doc, _ := json.Marshal(rec.body["permissions"])
		if strings.Contains(string(doc), "$wrong") {
			fail(w, http.StatusBadRequest, "permissions_invalid", "The permissions document is not valid.",
				map[string]any{"index": float64(0), "reason": "unknown_operator"})
			return
		}
		name, _ := rec.body["name"].(string)
		if name == "" {
			fail(w, http.StatusBadRequest, "name_empty", "name must not be empty", nil)
			return
		}
		row := role("r-"+slug, slug, name, false, string(doc), 0, "")
		state.roles = append(state.roles, row)
		writeJSON(w, http.StatusCreated, row)
	}))
	handle("PATCH /api/v1/projects/{project}/roles/{slug}", authed(func(w http.ResponseWriter, r *http.Request) {
		rec := record(r)
		row := findRoleRow(r.PathValue("slug"))
		// An organization's role is read-only in its projects.
		if row != nil && row["organization"] != nil && strings.HasPrefix(r.URL.Path, "/api/v1/projects/") {
			row = nil
		}
		if row == nil {
			fail(w, http.StatusNotFound, "role_not_found", "No such role.", nil)
			return
		}
		if hidden, ok := rec.body["hidden"].(bool); ok {
			if !hidden && row["hiddenBy"] == "instance" {
				fail(w, http.StatusConflict, "role_hidden", "The instance hides that role.", map[string]any{"role": row["slug"]})
				return
			}
			row["hidden"] = hidden
			row["hiddenBy"] = nil
			if hidden {
				row["hiddenBy"] = "project"
			}
			writeJSON(w, http.StatusOK, row)
			return
		}
		if doc, ok := rec.body["permissions"]; ok {
			raw, _ := json.Marshal(doc)
			if strings.Contains(string(raw), "$wrong") {
				fail(w, http.StatusBadRequest, "permissions_invalid", "The permissions document is not valid.",
					map[string]any{"index": float64(1), "reason": "unknown_operator"})
				return
			}
			row["permissions"] = json.RawMessage(raw)
		}
		for _, field := range []string{"name", "description", "slug"} {
			if v, ok := rec.body[field]; ok {
				row[field] = v
			}
		}
		writeJSON(w, http.StatusOK, row)
	}))
	handle("DELETE /api/v1/projects/{project}/roles/{slug}", authed(func(w http.ResponseWriter, r *http.Request) {
		record(r)
		row := findRoleRow(r.PathValue("slug"))
		// An organization's role is read-only in its projects.
		if row != nil && row["organization"] != nil && strings.HasPrefix(r.URL.Path, "/api/v1/projects/") {
			row = nil
		}
		if row == nil {
			fail(w, http.StatusNotFound, "role_not_found", "No such role.", nil)
			return
		}
		if count, _ := row["assignedCount"].(int); count > 0 {
			fail(w, http.StatusConflict, "role_in_use", "That role is still assigned.", map[string]any{"count": count})
			return
		}
		for i, r := range state.roles {
			if r["slug"] == row["slug"] {
				state.roles = append(state.roles[:i], state.roles[i+1:]...)
				break
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	handle("GET /api/v1/projects/{project}/memberships", authed(func(w http.ResponseWriter, r *http.Request) {
		rec := record(r)
		kind := rec.query.Get("type")
		if ext := rec.query.Get("external"); ext != "" {
			rows := []map[string]any{}
			for _, m := range state.members {
				if fmt.Sprint(m["external"] == true) == ext {
					rows = append(rows, m)
				}
			}
			writeJSON(w, http.StatusOK, map[string]any{"memberships": rows, "nextCursor": nil})
			return
		}
		rows := []map[string]any{}
		for _, m := range state.members {
			subject, _ := m["subject"].(map[string]string)
			if kind == "" || subject["type"] == kind {
				rows = append(rows, m)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"memberships": rows, "nextCursor": nil})
	}))
	handle("POST /api/v1/projects/{project}/memberships", authed(func(w http.ResponseWriter, r *http.Request) {
		rec := record(r)
		subject, _ := rec.body["subject"].(map[string]any)
		kind, _ := subject["type"].(string)
		id, _ := subject["id"].(string)
		if id == idSam && strings.HasPrefix(r.URL.Path, "/api/v1/organizations/") {
			fail(w, http.StatusConflict, "external_members_not_allowed", "The organization does not allow external members.",
				map[string]any{"organizationId": idAcme, "organizationSlug": "acme", "organizationName": "Acme"})
			return
		}
		roles := []map[string]any{}
		for _, raw := range rec.body["roles"].([]any) {
			ask, _ := raw.(map[string]any)
			slug, _ := ask["role"].(string)
			row := map[string]any{"id": "a-new", "role": slug, "expired": false}
			if rng, ok := ask["temporaryRange"].(string); ok {
				row["isTemporary"] = true
				row["temporaryRange"] = rng
				row["temporaryAccessEndTime"] = until.Format(time.RFC3339)
			}
			if slug == "custom" {
				row["customRoleId"] = ask["customRoleId"]
				row["customRoleSlug"] = "jellyfin-operator"
			}
			roles = append(roles, row)
		}
		row := membership("20000000-0000-0000-0000-000000000001", kind, id, roles, 0, nil)
		if asked, ok := rec.body["projectRoles"].([]any); ok {
			projectRoles := []map[string]any{}
			for _, raw := range asked {
				ask, _ := raw.(map[string]any)
				projectRoles = append(projectRoles, map[string]any{"id": "a-pr", "role": ask["role"], "expired": false})
			}
			row["projectRoles"] = projectRoles
		}
		switch kind {
		case "user":
			row["user"] = map[string]any{"id": id, "name": "Dana Okafor", "status": "active"}
		case "identity":
			row["identity"] = map[string]any{"id": id, "name": "jellyfin"}
		case "group":
			row["group"] = map[string]any{"id": id, "slug": "platform", "name": "Platform"}
		}
		state.members = append(state.members, row)
		writeJSON(w, http.StatusCreated, row)
	}))
	handle("PATCH /api/v1/projects/{project}/memberships/{id}", authed(func(w http.ResponseWriter, r *http.Request) {
		rec := record(r)
		row := findMember(r.PathValue("id"))
		if row == nil {
			fail(w, http.StatusNotFound, "membership_not_found", "No such membership.", nil)
			return
		}
		for _, field := range []string{"roles", "projectRoles"} {
			asked, ok := rec.body[field].([]any)
			if !ok {
				continue
			}
			roles := []map[string]any{}
			for _, raw := range asked {
				ask, _ := raw.(map[string]any)
				slug, _ := ask["role"].(string)
				roles = append(roles, map[string]any{"id": "a-set", "role": slug, "expired": false})
			}
			row[field] = roles
		}
		writeJSON(w, http.StatusOK, row)
	}))
	handle("DELETE /api/v1/projects/{project}/memberships/{id}", authed(func(w http.ResponseWriter, r *http.Request) {
		record(r)
		for i, m := range state.members {
			if m["id"] == r.PathValue("id") {
				state.members = append(state.members[:i], state.members[i+1:]...)
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		fail(w, http.StatusNotFound, "membership_not_found", "No such membership.", nil)
	}))
	handle("GET /api/v1/projects/{project}/memberships/{id}/privileges", authed(func(w http.ResponseWriter, r *http.Request) {
		record(r)
		rows := state.privileges[r.PathValue("id")]
		if rows == nil {
			rows = []map[string]any{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"privileges": rows, "nextCursor": nil})
	}))
	handle("POST /api/v1/projects/{project}/memberships/{id}/privileges", authed(func(w http.ResponseWriter, r *http.Request) {
		rec := record(r)
		id := r.PathValue("id")
		doc, _ := json.Marshal(rec.body["permissions"])
		row := map[string]any{"id": "p-new", "slug": rec.body["slug"], "target": rec.body["target"], "permissions": json.RawMessage(doc), "expired": false}
		if rng, ok := rec.body["temporaryRange"].(string); ok {
			row["isTemporary"] = true
			row["temporaryRange"] = rng
			row["temporaryAccessEndTime"] = until.Format(time.RFC3339)
		}
		state.privileges[id] = append(state.privileges[id], row)
		writeJSON(w, http.StatusCreated, row)
	}))
	handle("DELETE /api/v1/projects/{project}/memberships/{id}/privileges/{slug}", authed(func(w http.ResponseWriter, r *http.Request) {
		record(r)
		id, slug := r.PathValue("id"), r.PathValue("slug")
		for i, p := range state.privileges[id] {
			if p["slug"] == slug {
				state.privileges[id] = append(state.privileges[id][:i], state.privileges[id][i+1:]...)
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		fail(w, http.StatusNotFound, "privilege_not_found", "No such privilege.", nil)
	}))

	handle("POST /api/v1/projects/{project}/permissions:check", authed(func(w http.ResponseWriter, r *http.Request) {
		rec := record(r)
		name, _ := rec.body["secretName"].(string)
		if strings.HasPrefix(r.URL.Path, "/api/v1/organizations/") {
			writeJSON(w, http.StatusOK, map[string]any{
				"allowed": true, "reason": "allowed",
				"matched": []map[string]any{
					{"effect": "allow", "source": "role", "slug": "member", "via": "group:platform", "ruleIndex": 1,
						"rule": json.RawMessage(`{"subject": "member", "action": ["read"]}`)},
				},
			})
			return
		}
		if strings.Contains(name, "GUARDED") {
			writeJSON(w, http.StatusOK, map[string]any{
				"allowed": false, "reason": "forbidden",
				"matched": []map[string]any{
					{"effect": "allow", "source": "role", "slug": "viewer", "via": "organization:acme group:platform", "ruleIndex": 0,
						"rule": json.RawMessage(`{"subject": "secrets", "action": ["describeSecret", "readValue"]}`)},
					{"effect": "forbid", "source": "guardrail", "slug": "prod-human-only", "via": "guardrail:acme/prod-human-only", "ruleIndex": 0,
						"rule": json.RawMessage(`{"subject": "secrets", "inverted": true, "action": ["readValue"], "conditions": {"environment": "prod"}}`)},
				},
			})
			return
		}
		if strings.Contains(name, "DEV_ONLY") {
			writeJSON(w, http.StatusOK, map[string]any{
				"allowed": true, "reason": "allowed",
				"matched": []map[string]any{
					{"effect": "allow", "source": "role", "slug": "member", "via": "direct", "ruleIndex": 0,
						"rule": json.RawMessage(`{"subject": "secrets", "action": ["describeSecret", "readValue"]}`)},
				},
			})
			return
		}
		if strings.Contains(name, "_ROOT_") {
			writeJSON(w, http.StatusOK, map[string]any{
				"allowed": false, "reason": "forbidden",
				"matched": []map[string]any{
					{"effect": "allow", "source": "role", "slug": "viewer", "via": "group:platform", "ruleIndex": 0,
						"rule": json.RawMessage(`{"subject": "secrets", "action": ["describeSecret", "readValue"]}`)},
					{"effect": "forbid", "source": "role", "slug": "jellyfin-operator", "via": "direct", "ruleIndex": 2,
						"rule": json.RawMessage(`{"subject": "secrets", "inverted": true, "action": ["readValue"],
							"conditions": {"secretName": {"$glob": "*_ROOT_*"}}}`)},
				},
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"allowed": true, "reason": "allowed",
			"matched": []map[string]any{
				{"effect": "allow", "source": "role", "slug": "jellyfin-operator", "via": "direct", "ruleIndex": 0,
					"rule": json.RawMessage(`{"subject": "secrets", "action": ["describeSecret", "readValue"],
						"conditions": {"secretPath": {"$glob": "/jellyfin/**"}}}`)},
			},
		})
	}))

	handle("GET /api/v1/projects/{project}", authed(func(w http.ResponseWriter, r *http.Request) {
		record(r)
		writeJSON(w, http.StatusOK, map[string]any{"id": "30000000-0000-0000-0000-000000000001", "slug": r.PathValue("project"),
			"name": "Homelab", "organization": state.organization})
	}))
	handle("GET /api/v1/organizations/{org}/guardrails", authed(func(w http.ResponseWriter, r *http.Request) {
		record(r)
		if state.guardrails == nil {
			fail(w, http.StatusForbidden, "permission_denied", "Permission denied.", map[string]any{"subject": "policy", "action": "read"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"guardrails": state.guardrails, "nextCursor": nil})
	}))
	handle("GET /api/v1/identities", authed(func(w http.ResponseWriter, r *http.Request) {
		record(r)
		writeJSON(w, http.StatusOK, map[string]any{"identities": []map[string]any{
			{"id": idJellyfin, "name": "jellyfin", "clientId": "11111111-0000-0000-0000-000000000005", "allowPatterns": []string{}},
		}})
	}))
	handle("GET /api/v1/directory/users", authed(func(w http.ResponseWriter, r *http.Request) {
		rec := record(r)
		rows := []map[string]any{}
		for _, u := range []map[string]any{
			{"id": idDana, "name": "Dana Okafor", "email": "dana@example.com", "status": "active"},
			{"id": idSam, "name": "Sam Whitfield", "email": "sam@example.com", "status": "active"},
		} {
			if strings.Contains(u["email"].(string), rec.query.Get("query")) {
				rows = append(rows, u)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"users": rows})
	}))
	handle("GET /api/v1/groups", authed(func(w http.ResponseWriter, r *http.Request) {
		record(r)
		writeJSON(w, http.StatusOK, map[string]any{"groups": []map[string]any{
			{"id": idPlatform, "slug": "platform", "name": "Platform", "memberCount": 3},
		}, "nextCursor": nil})
	}))

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, state
}

// inProject points the CLI at the fake server, logged in, with homelab as
// the project every command acts in.
func inProject(t *testing.T, srv *httptest.Server) {
	t.Helper()
	isolate(t)
	if err := config.Save(config.Config{Server: srv.URL, Token: "tok-1", Project: "homelab"}); err != nil {
		t.Fatal(err)
	}
}

// bodyString reads a recorded request's field as text, whatever its shape.
func bodyString(t *testing.T, r request, path ...string) string {
	t.Helper()
	var node any = r.body
	for _, key := range path {
		m, ok := node.(map[string]any)
		if !ok {
			t.Fatalf("%v is not an object in %v", path, r.body)
		}
		node = m[key]
	}
	raw, err := json.Marshal(node)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
