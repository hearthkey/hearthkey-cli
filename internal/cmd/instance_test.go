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

// instanceFixtureUser is one row of the fake instance test's user list.
type instanceFixtureUser struct {
	id, email, firstName, lastName, instanceRole, status string
	totp                                                 bool
}

func (u instanceFixtureUser) toJSON() map[string]any {
	return map[string]any{
		"id": u.id, "email": u.email, "firstName": u.firstName, "lastName": u.lastName,
		"displayName": "", "name": strings.TrimSpace(u.firstName + " " + u.lastName), "photoUrl": nil,
		"status": u.status, "instanceRole": u.instanceRole, "canCreateProjects": u.instanceRole == "admin",
		"mfa": map[string]any{"totp": u.totp, "passkeys": 0}, "groups": []map[string]any{},
		"inviteExpiresAt": nil, "lastLoginAt": nil,
		"createdAt": "2026-09-01T00:00:00.000Z", "updatedAt": "2026-09-01T00:00:00.000Z",
	}
}

// instanceCalls records the requests the tests need to check, beyond output.
type instanceCalls struct {
	patchSettings map[string]any
	grant         map[string]any
	revoked       []string
	usersQueries  []string
	licenseKey    string
}

// instanceServer is an in-memory instance-admin API: status, settings,
// privileges, users and groups, starting with no privilege grants.
func instanceServer(t *testing.T) (srv *httptest.Server, calls *instanceCalls) {
	t.Helper()
	users := []instanceFixtureUser{
		{id: "00000000-0000-0000-0000-000000000e01", email: "erik@example.com", firstName: "Erik", lastName: "Steinke", instanceRole: "admin", status: "active", totp: true},
		{id: "00000000-0000-0000-0000-000000000e06", email: "nina@example.com", firstName: "Nina", lastName: "Adeyemi", instanceRole: "admin", status: "active"},
		{id: "00000000-0000-0000-0000-000000000e02", email: "sam@example.com", firstName: "Sam", lastName: "Whitfield", instanceRole: "member", status: "active"},
		{id: "00000000-0000-0000-0000-000000000e03", email: "dana@example.com", firstName: "Dana", lastName: "Okafor", instanceRole: "member", status: "active"},
		// Mia has not accepted her invitation yet, so the server has no name
		// for her: the NAME and GRANTED BY columns fall back to "invited"
		// rather than leaving the cell blank.
		{id: "00000000-0000-0000-0000-000000000e04", email: "mia@example.com", instanceRole: "member", status: "invited"},
		{id: "00000000-0000-0000-0000-000000000e05", email: "lee@example.com", firstName: "Lee", lastName: "Marchetti", instanceRole: "member", status: "disabled"},
	}
	groups := []map[string]any{{"id": "g-platform", "slug": "platform", "name": "Platform", "memberCount": 5}}
	requireMfa := "off"
	var hiddenRoles []string
	type priv struct {
		id, subjectType, subjectID string
		temporaryRange             string
		permissions                any
	}
	var privileges []priv
	c := &instanceCalls{}
	n := 0

	writeJSON := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	fail := func(w http.ResponseWriter, status int, code string) {
		writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": code}})
	}
	authed := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer tok-1" {
				fail(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			h(w, r)
		}
	}
	findUser := func(ref string) *instanceFixtureUser {
		for i := range users {
			if users[i].id == ref || strings.EqualFold(users[i].email, ref) {
				return &users[i]
			}
		}
		return nil
	}
	privJSON := func(p priv) map[string]any {
		out := map[string]any{
			"id":          p.id,
			"subject":     map[string]string{"type": p.subjectType, "id": p.subjectID},
			"user":        nil,
			"group":       nil,
			"permissions": p.permissions,
			"isTemporary": p.temporaryRange != "", "temporaryMode": "relative", "temporaryRange": p.temporaryRange,
			"temporaryAccessStartTime": "2026-09-20T15:47:00.000Z",
			"temporaryAccessEndTime":   nil,
			"expired":                  false,
			"createdBy":                map[string]any{"id": "00000000-0000-0000-0000-000000000e01", "email": "erik@example.com", "name": "Erik Steinke", "photoUrl": nil, "status": "active"},
			"createdAt":                "2026-09-20T15:47:00.000Z",
		}
		if p.temporaryRange != "" {
			out["temporaryAccessEndTime"] = "2026-09-27T15:47:00.000Z"
		}
		if p.subjectType == "user" {
			if u := findUser(p.subjectID); u != nil {
				out["user"] = map[string]any{"id": u.id, "email": u.email, "name": strings.TrimSpace(u.firstName + " " + u.lastName), "photoUrl": nil, "status": u.status}
			}
		} else {
			for _, g := range groups {
				if g["id"] == p.subjectID {
					out["group"] = g
				}
			}
		}
		return out
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/status", authed(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"name": "hearthkey", "version": "1.0.0", "database": "ok", "setupRequired": false, "dataKeyVersion": 1,
			"publicUrl": "https://hearthkey.lan", "mailConfigured": false, "passkeysAvailable": true,
		})
	}))
	mux.HandleFunc("GET /api/v1/groups", authed(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"groups": groups, "nextCursor": nil})
	}))
	mux.HandleFunc("GET /api/v1/users", authed(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		c.usersQueries = append(c.usersQueries, r.URL.RawQuery)
		out := []map[string]any{}
		for _, u := range users {
			if s := q.Get("status"); s != "" && u.status != s {
				continue
			}
			if role := q.Get("role"); role != "" && u.instanceRole != role {
				continue
			}
			if search := q.Get("search"); search != "" && !strings.EqualFold(u.email, search) {
				continue
			}
			out = append(out, u.toJSON())
		}
		writeJSON(w, http.StatusOK, map[string]any{"users": out, "nextCursor": nil})
	}))
	mux.HandleFunc("GET /api/v1/users/{id}", authed(func(w http.ResponseWriter, r *http.Request) {
		u := findUser(r.PathValue("id"))
		if u == nil {
			fail(w, http.StatusNotFound, "user_not_found")
			return
		}
		writeJSON(w, http.StatusOK, u.toJSON())
	}))
	mux.HandleFunc("GET /api/v1/instance/settings", authed(func(w http.ResponseWriter, r *http.Request) {
		without := 0
		for _, u := range users {
			if u.status != "active" || u.totp {
				continue
			}
			if scope := r.URL.Query().Get("for"); scope == "admins" && u.instanceRole != "admin" {
				continue
			}
			without++
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id": "5d0e7c1a-0000-0000-0000-000000009b42", "requireMfa": requireMfa,
			"hiddenBuiltInRoles": hiddenRoles, "usersWithoutMfa": without,
			"hiddenRoleAssignments": map[string]int{"viewer": 3, "member": 0, "no-access": 0},
		})
	}))
	mux.HandleFunc("PATCH /api/v1/instance/settings", authed(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		c.patchSettings = body
		if v, ok := body["requireMfa"].(string); ok {
			requireMfa = v
		}
		if v, ok := body["hiddenBuiltInRoles"].([]any); ok {
			hiddenRoles = nil
			for _, r := range v {
				hiddenRoles = append(hiddenRoles, r.(string))
			}
			if hiddenRoles == nil {
				hiddenRoles = []string{}
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"id": "5d0e7c1a-0000-0000-0000-000000009b42", "requireMfa": requireMfa,
			"hiddenBuiltInRoles": hiddenRoles, "usersWithoutMfa": 0, "hiddenRoleAssignments": map[string]int{},
		})
	}))
	mux.HandleFunc("GET /api/v1/instance/privileges", authed(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		out := []map[string]any{}
		for _, p := range privileges {
			if t := q.Get("type"); t != "" && t != p.subjectType {
				continue
			}
			if id := q.Get("subjectId"); id != "" && id != p.subjectID {
				continue
			}
			out = append(out, privJSON(p))
		}
		writeJSON(w, http.StatusOK, map[string]any{"privileges": out, "nextCursor": nil})
	}))
	mux.HandleFunc("POST /api/v1/instance/privileges", authed(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		c.grant = body
		subject, _ := body["subject"].(map[string]any)
		n++
		p := priv{id: fmt.Sprintf("priv-%d", n), subjectType: subject["type"].(string), subjectID: subject["id"].(string)}
		if tr, ok := body["temporaryRange"].(string); ok {
			p.temporaryRange = tr
		}
		p.permissions = body["permissions"]
		privileges = append(privileges, p)
		writeJSON(w, http.StatusCreated, privJSON(p))
	}))
	mux.HandleFunc("DELETE /api/v1/instance/privileges/{id}", authed(func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		for i, p := range privileges {
			if p.id == id {
				privileges = append(privileges[:i], privileges[i+1:]...)
				c.revoked = append(c.revoked, id)
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		fail(w, http.StatusNotFound, "instance_privilege_not_found")
	}))
	licenseKey := ""
	license := func() map[string]any {
		out := map[string]any{
			"state": "community", "licensed": false, "features": map[string]bool{"organizations": false},
			"keyFromEnvironment": false, "licenseId": nil,
			"subscriptionEndsAt": nil, "leaseIssuedAt": nil, "leaseValidUntil": nil, "revokedAt": nil, "graceEndsAt": nil, "lastCheckIn": nil,
		}
		if licenseKey != "" {
			out["state"], out["licensed"], out["licenseId"] = "grace", true, "lic-0042"
			out["features"] = map[string]bool{"organizations": true}
			out["subscriptionEndsAt"] = "2026-09-30T12:00:00.000Z"
			out["leaseValidUntil"] = "2026-10-08T12:00:00.000Z"
			out["graceEndsAt"] = "2026-10-30T12:00:00.000Z"
			out["lastCheckIn"] = map[string]any{"at": "2026-10-01T09:00:00.000Z", "outcome": "ok",
				"counts": map[string]int{"organizations": 2, "activePeople": 14, "identities": 5}}
		}
		return out
	}
	mux.HandleFunc("GET /api/v1/instance/license", authed(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, license())
	}))
	mux.HandleFunc("PUT /api/v1/instance/license", authed(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch body["key"] {
		case "hkl_elsewhere":
			fail(w, http.StatusConflict, "license_bound_elsewhere")
			return
		case "hkl_env":
			fail(w, http.StatusConflict, "license_read_only")
			return
		case "":
			fail(w, http.StatusBadRequest, "license_invalid")
			return
		}
		c.licenseKey = body["key"]
		licenseKey = body["key"]
		writeJSON(w, http.StatusOK, license())
	}))
	mux.HandleFunc("POST /api/v1/instance/license:check-in", authed(func(w http.ResponseWriter, _ *http.Request) {
		if licenseKey == "hkl_offline" {
			fail(w, http.StatusBadGateway, "license_service_unreachable")
			return
		}
		writeJSON(w, http.StatusOK, license())
	}))
	mux.HandleFunc("DELETE /api/v1/instance/license", authed(func(w http.ResponseWriter, _ *http.Request) {
		licenseKey = ""
		w.WriteHeader(http.StatusNoContent)
	}))
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, c
}

func TestInstanceCommands(t *testing.T) {
	srv, calls := instanceServer(t)
	isolate(t)
	if err := config.Save(config.Config{Server: srv.URL, Token: "tok-1"}); err != nil {
		t.Fatal(err)
	}

	// show, before anything is changed.
	out, err := run(t, "", "instance", "show")
	if err != nil {
		t.Fatalf("show: %v\n%s", err, out)
	}
	for _, want := range []string{"instance id", "5d0e7c1a", "public url", "https://hearthkey.lan", "mail", "not configured",
		"passkeys", "available", "require-mfa", "off", "hidden-roles", "none", "may create projects", "admins",
		"4 active", "1 invited", "1 disabled"} {
		if !strings.Contains(out, want) {
			t.Fatalf("show output lacks %q:\n%s", want, out)
		}
	}

	// set require-mfa: the "N of M active users" block only when the count
	// is non-zero for the level asked for, and the names always match the
	// count's own population, not every active user regardless of level.
	if _, err := run(t, "", "instance", "set", "require-mfa", "everyone"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("require-mfa without confirmation: %v", err)
	}
	out, err = run(t, "", "instance", "set", "require-mfa", "everyone", "--yes")
	if err != nil {
		t.Fatalf("require-mfa everyone: %v\n%s", err, out)
	}
	for _, want := range []string{"3 of 4 active users have no second step", "nina@example.com, sam@example.com, dana@example.com", "require-mfa = everyone"} {
		if !strings.Contains(out, want) {
			t.Fatalf("require-mfa everyone output lacks %q:\n%s", want, out)
		}
	}
	if calls.patchSettings["requireMfa"] != "everyone" {
		t.Fatalf("require-mfa request: %v", calls.patchSettings)
	}
	if q := calls.usersQueries[len(calls.usersQueries)-1]; !strings.Contains(q, "status=active") || strings.Contains(q, "role=") {
		t.Fatalf("require-mfa everyone users query: %q", q)
	}
	// admins: the count and the names it prints are both scoped to admins,
	// so Sam and Dana (members without a factor) are never named here even
	// though Nina (an admin without one) is.
	out, err = run(t, "", "instance", "set", "require-mfa", "admins", "--yes")
	if err != nil {
		t.Fatalf("require-mfa admins: %v\n%s", err, out)
	}
	for _, want := range []string{"1 of 2 active users have no second step", "nina@example.com", "require-mfa = admins"} {
		if !strings.Contains(out, want) {
			t.Fatalf("require-mfa admins output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "sam@example.com") || strings.Contains(out, "dana@example.com") {
		t.Fatalf("require-mfa admins named a member without a factor:\n%s", out)
	}
	if q := calls.usersQueries[len(calls.usersQueries)-1]; !strings.Contains(q, "status=active") || !strings.Contains(q, "role=admin") {
		t.Fatalf("require-mfa admins users query: %q", q)
	}
	if _, err := run(t, "", "instance", "set", "require-mfa", "sometimes", "--yes"); err == nil || !strings.Contains(err.Error(), "off, admins or everyone") {
		t.Fatalf("require-mfa bad value: %v", err)
	}

	// set hidden-roles: developer normalizes to member, admin is refused
	// before the request, and the confirmation reports the membership count.
	out, err = run(t, "", "instance", "set", "hidden-roles", "viewer,no-access", "--yes")
	if err != nil || !strings.Contains(out, "hidden-roles = viewer,no-access") {
		t.Fatalf("hidden-roles: %v\n%s", err, out)
	}
	if roles, _ := calls.patchSettings["hiddenBuiltInRoles"].([]any); len(roles) != 2 || roles[0] != "viewer" || roles[1] != "no-access" {
		t.Fatalf("hidden-roles request: %v", calls.patchSettings)
	}
	out, err = run(t, "", "instance", "set", "hidden-roles", "developer", "--yes")
	if err != nil || !strings.Contains(out, "hidden-roles = member") {
		t.Fatalf("hidden-roles developer alias: %v\n%s", err, out)
	}
	if roles, _ := calls.patchSettings["hiddenBuiltInRoles"].([]any); len(roles) != 1 || roles[0] != "member" {
		t.Fatalf("hidden-roles developer request: %v", calls.patchSettings)
	}
	out, err = run(t, "", "instance", "set", "hidden-roles", "none", "--yes")
	if err != nil || !strings.Contains(out, "hidden-roles = none") {
		t.Fatalf("hidden-roles none: %v\n%s", err, out)
	}
	if _, err := run(t, "", "instance", "set", "hidden-roles", "admin", "--yes"); err == nil || !strings.Contains(err.Error(), "never be hidden") {
		t.Fatalf("hidden-roles admin: %v", err)
	}
	if _, err := run(t, "", "instance", "set", "hidden-roles", "bogus", "--yes"); err == nil || !strings.Contains(err.Error(), "member (also developer)") {
		t.Fatalf("hidden-roles bogus: %v", err)
	}
	if _, err := run(t, "", "instance", "set", "nonsense", "x"); err == nil || !strings.Contains(err.Error(), "unknown key") {
		t.Fatalf("set unknown key: %v", err)
	}

	// grant: by user with --for, and by group without.
	if _, err := run(t, "", "instance", "grant", "--user", "dana@example.com", "--group", "platform", "--permission", "project:create"); err == nil || !strings.Contains(err.Error(), "exactly one") {
		t.Fatalf("grant both: %v", err)
	}
	if _, err := run(t, "", "instance", "grant", "--user", "dana@example.com", "--permission", "secrets:read"); err == nil || !strings.Contains(err.Error(), "choose one of project:create, identity:create, organization:create") {
		t.Fatalf("grant unknown privilege: %v", err)
	}
	out, err = run(t, "", "instance", "grant", "--user", "dana@example.com", "--permission", "project:create", "--for", "7d")
	if err != nil || !strings.Contains(out, "Dana Okafor holds project:create until 20") || !strings.Contains(out, "(7d).") {
		t.Fatalf("grant user: %v\n%s", err, out)
	}
	if calls.grant["temporaryRange"] != "7d" {
		t.Fatalf("grant request temporaryRange: %v", calls.grant)
	}
	subj, _ := calls.grant["subject"].(map[string]any)
	if subj["type"] != "user" || subj["id"] != "00000000-0000-0000-0000-000000000e03" {
		t.Fatalf("grant request subject: %v", subj)
	}
	if got := bodyJSON(t, calls.grant["permissions"]); got != `[{"action":["create"],"subject":"project"}]` {
		t.Fatalf("grant request permissions: %s", got)
	}
	out, err = run(t, "", "instance", "grant", "--group", "platform", "--permission", "project:create")
	if err != nil || !strings.Contains(out, "group platform holds project:create.") || strings.Contains(out, "until") {
		t.Fatalf("grant group: %v\n%s", err, out)
	}

	// show again: both grants show up in the summary.
	out, err = run(t, "", "instance", "show")
	if err != nil || !strings.Contains(out, "admins · group platform · 1 user") {
		t.Fatalf("show after grants: %v\n%s", err, out)
	}

	// privileges lists both.
	out, err = run(t, "", "instance", "privileges")
	if err != nil || !columnsInOrder(out, "TYPE", "NAME", "PERMISSIONS", "UNTIL", "GRANTED BY") ||
		!columnsInOrder(out, "group", "platform", "project:create", "-", "Erik Steinke") ||
		!columnsInOrder(out, "user", "Dana Okafor", "project:create", "20", "Erik Steinke") {
		t.Fatalf("privileges: %v\n%s", err, out)
	}

	// revoke: asks first, deletes every grant held by the subject, and
	// refuses when there is none.
	if _, err := run(t, "", "instance", "revoke", "--user", "dana@example.com", "--permission", "project:create"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("revoke without confirmation: %v", err)
	}
	out, err = run(t, "", "instance", "revoke", "--user", "dana@example.com", "--permission", "project:create", "--yes")
	if err != nil || !strings.Contains(out, "revoked project:create from Dana Okafor (1 grant)") {
		t.Fatalf("revoke user: %v\n%s", err, out)
	}
	if _, err := run(t, "", "instance", "revoke", "--user", "dana@example.com", "--permission", "project:create", "--yes"); err == nil || !strings.Contains(err.Error(), "holds no project:create grant") {
		t.Fatalf("revoke nothing held: %v", err)
	}
	out, err = run(t, "", "instance", "revoke", "--group", "platform", "--permission", "project:create", "--yes")
	if err != nil || !strings.Contains(out, "revoked project:create from group platform (1 grant)") {
		t.Fatalf("revoke group: %v\n%s", err, out)
	}
	if len(calls.revoked) != 2 {
		t.Fatalf("revoked calls: %v", calls.revoked)
	}

	out, err = run(t, "", "instance", "show", "-o", "json")
	if err != nil {
		t.Fatalf("show json: %v\n%s", err, out)
	}
	var shown map[string]any
	if err := json.Unmarshal([]byte(out), &shown); err != nil || shown["settings"] == nil {
		t.Fatalf("show json body: %v %q", err, out)
	}
}

// TestInstancePrivilegesInvitedGrantee is the NAME column for a grant
// held by a user who has not accepted their invitation: no name in the
// UserRef, so the table says "invited" instead of a blank cell rather
// than the email, which it has no column for.
func TestInstancePrivilegesInvitedGrantee(t *testing.T) {
	srv, _ := instanceServer(t)
	isolate(t)
	if err := config.Save(config.Config{Server: srv.URL, Token: "tok-1"}); err != nil {
		t.Fatal(err)
	}

	if _, err := run(t, "", "instance", "grant", "--user", "mia@example.com", "--permission", "project:create"); err != nil {
		t.Fatalf("grant: %v", err)
	}
	out, err := run(t, "", "instance", "privileges")
	if err != nil || !columnsInOrder(out, "user", "invited", "project:create") {
		t.Fatalf("privileges: %v\n%s", err, out)
	}
}

// The three instance permissions are granted one grant each, and "instance
// show" summarises who holds each.
func TestInstanceGrantPermissions(t *testing.T) {
	srv, calls := instanceServer(t)
	isolate(t)
	if err := config.Save(config.Config{Server: srv.URL, Token: "tok-1"}); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "", "instance", "grant", "--group", "platform", "--permission", "identity:create", "--permission", "organization:create")
	if err != nil || !strings.Contains(out, "group platform holds identity:create.") || !strings.Contains(out, "group platform holds organization:create.") {
		t.Fatalf("grant two: %v\n%s", err, out)
	}
	if got := bodyJSON(t, calls.grant["permissions"]); got != `[{"action":["create"],"subject":"organization"}]` {
		t.Fatalf("last grant: %s", got)
	}
	out, err = run(t, "", "instance", "show")
	if err != nil || columnsInOrder(out, "may create projects", "platform") ||
		!columnsInOrder(out, "may create identities", "admins · group platform") ||
		!columnsInOrder(out, "may create organizations", "admins · group platform") {
		t.Fatalf("show: %v\n%s", err, out)
	}
	out, err = run(t, "", "instance", "privileges")
	if err != nil || !columnsInOrder(out, "group", "platform", "identity:create") || !columnsInOrder(out, "group", "platform", "organization:create") {
		t.Fatalf("privileges: %v\n%s", err, out)
	}
	if _, err := run(t, "", "instance", "grant", "--group", "platform"); err == nil || !strings.Contains(err.Error(), "--permission") {
		t.Fatalf("grant without a permission: %v", err)
	}
}

func TestInstanceLicense(t *testing.T) {
	srv, calls := instanceServer(t)
	isolate(t)
	if err := config.Save(config.Config{Server: srv.URL, Token: "tok-1"}); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "", "instance", "license")
	if err != nil || !columnsInOrder(out, "state", "community (no licence)") || !columnsInOrder(out, "last check-in", "never") {
		t.Fatalf("show community: %v\n%s", err, out)
	}

	// set: "-" reads the key from standard input, so it never shows in
	// the process list.
	out, err = run(t, "hkl_0042\n", "instance", "license", "set", "-")
	if err != nil || calls.licenseKey != "hkl_0042" {
		t.Fatalf("set -: %v (%q)\n%s", err, calls.licenseKey, out)
	}
	for _, row := range [][]string{
		{"installed the licence"},
		{"state", "grace: renew before 2026-10-30"},
		{"licence id", "lic-0042"},
		{"organizations", "enabled"},
		{"last check-in", "ok"},
		{"reported", "2 organizations · 14 active people · 5 identities"},
	} {
		if !columnsInOrder(out, row...) {
			t.Fatalf("set output %v:\n%s", row, out)
		}
	}
	if strings.Contains(out, "hkl_0042") {
		t.Fatalf("the key was printed:\n%s", out)
	}

	_, err = run(t, "", "instance", "license", "set", "hkl_elsewhere")
	if err == nil || !strings.Contains(err.Error(), "license_bound_elsewhere") || !strings.Contains(err.Error(), "licence portal") {
		t.Fatalf("bound elsewhere: %v", err)
	}
	if out, err := run(t, "", "instance", "license", "check-in", "-o", "json"); err != nil || !strings.Contains(out, `"state": "grace"`) {
		t.Fatalf("check-in: %v\n%s", err, out)
	}
	if _, err := run(t, "", "instance", "license", "rm"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("rm without confirmation: %v", err)
	}
	if out, err := run(t, "", "instance", "license", "rm", "--yes"); err != nil || !strings.Contains(out, "removed the licence key") {
		t.Fatalf("rm: %v\n%s", err, out)
	}
	// With no key, a check-in contacts nothing and answers community.
	if out, err := run(t, "", "instance", "license", "check-in"); err != nil || !columnsInOrder(out, "state", "community") {
		t.Fatalf("check-in without a key: %v\n%s", err, out)
	}
	_, err = run(t, "", "instance", "license", "set", "hkl_env")
	if err == nil || !strings.Contains(err.Error(), "license_read_only") || !strings.Contains(err.Error(), "HEARTHKEY_LICENSE_KEY") {
		t.Fatalf("read only: %v", err)
	}
	if _, err := run(t, "", "instance", "license", "set", "hkl_offline"); err != nil {
		t.Fatal(err)
	}
	_, err = run(t, "", "instance", "license", "check-in")
	if err == nil || !strings.Contains(err.Error(), "license_service_unreachable") || !strings.Contains(err.Error(), "HTTPS_PROXY") {
		t.Fatalf("check-in unreachable: %v", err)
	}
}
