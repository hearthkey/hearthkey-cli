package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// principalsState is what principalsServer was asked, and who the caller
// is: owner is the slug of the organization that owns them, or "".
type principalsState struct {
	owner    string
	requests []request
}

func (s *principalsState) last(t *testing.T, method, suffix string) request {
	t.Helper()
	for i := len(s.requests) - 1; i >= 0; i-- {
		if s.requests[i].method == method && strings.HasSuffix(s.requests[i].path, suffix) {
			return s.requests[i]
		}
	}
	t.Fatalf("no %s request ending in %q; saw %v", method, suffix, s.requests)
	return request{}
}

// principalsServer answers the users, identities and groups routes of the
// instance and of the organization acme, and the three transfers.
func principalsServer(t *testing.T) (*httptest.Server, *principalsState) {
	t.Helper()
	st := &principalsState{}
	acme := map[string]any{"id": idAcme, "slug": "acme", "name": "Acme"}
	dana := map[string]any{
		"id": idDana, "email": "dana@example.com", "name": "Dana Okafor", "firstName": "Dana", "status": "active",
		"instanceRole": nil, "organization": acme, "mfa": map[string]any{"totp": true, "passkeys": 0}, "groups": []any{},
		"createdAt": "2026-10-01T12:00:00.000Z", "updatedAt": "2026-10-01T12:00:00.000Z",
	}
	sam := map[string]any{
		"id": idSam, "email": "sam@example.com", "name": "Sam Whitfield", "status": "active",
		"instanceRole": "member", "organization": nil, "mfa": map[string]any{"totp": false, "passkeys": 0}, "groups": []any{},
		"createdAt": "2026-10-01T12:00:00.000Z", "updatedAt": "2026-10-01T12:00:00.000Z",
	}
	orgUser := func(u map[string]any, external bool) map[string]any {
		row := map[string]any{"external": external}
		for k, v := range u {
			row[k] = v
		}
		row["instanceRole"] = nil
		return row
	}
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
	mux := http.NewServeMux()
	handle := func(pattern string, h func(w http.ResponseWriter, r *http.Request, rec request)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer tok-1" {
				fail(w, http.StatusUnauthorized, "unauthorized", nil)
				return
			}
			rec := request{method: r.Method, path: r.URL.Path, query: r.URL.Query()}
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body) == nil {
				rec.body = body
			}
			st.requests = append(st.requests, rec)
			h(w, r, rec)
		})
	}
	handle("GET /api/v1/auth/me", func(w http.ResponseWriter, _ *http.Request, _ request) {
		var owner any
		if st.owner != "" {
			owner = acme
		}
		writeJSON(w, http.StatusOK, map[string]any{"type": "user", "id": idErik, "name": "Erik", "organization": owner, "organizations": []any{}})
	})
	handle("GET /api/v1/organizations/{org}", func(w http.ResponseWriter, r *http.Request, _ request) {
		if r.PathValue("org") != "acme" {
			fail(w, http.StatusNotFound, "organization_not_found", nil)
			return
		}
		writeJSON(w, http.StatusOK, acme)
	})
	handle("GET /api/v1/users", func(w http.ResponseWriter, _ *http.Request, _ request) {
		writeJSON(w, http.StatusOK, map[string]any{"users": []any{dana, sam}, "nextCursor": nil})
	})
	handle("GET /api/v1/organizations/acme/users", func(w http.ResponseWriter, _ *http.Request, _ request) {
		writeJSON(w, http.StatusOK, map[string]any{"users": []any{orgUser(dana, false), orgUser(sam, true)}, "nextCursor": nil})
	})
	handle("GET /api/v1/organizations/acme/users/{id}", func(w http.ResponseWriter, r *http.Request, _ request) {
		u := orgUser(dana, false)
		if r.PathValue("id") == idSam {
			u = orgUser(sam, true)
		}
		writeJSON(w, http.StatusOK, u)
	})
	handle("POST /api/v1/organizations/acme/users", func(w http.ResponseWriter, _ *http.Request, rec request) {
		u := orgUser(map[string]any{"id": "u-new", "email": rec.body["email"], "firstName": "", "status": "invited"}, false)
		writeJSON(w, http.StatusCreated, map[string]any{"user": u, "link": "/invite/xyz", "linkExpiresAt": "2026-10-04T12:00:00.000Z", "mailSent": false})
	})
	identity := map[string]any{"id": idJellyfin, "name": "jellyfin", "clientId": "11111111-0000-0000-0000-000000000005",
		"organization": acme, "createdBy": map[string]any{"id": idErik, "email": "erik@example.com", "name": "Erik Steinke", "status": "active"}}
	// operator is instance-level: only the instance's list shows it.
	operator := map[string]any{"id": idOperator, "name": "operator", "clientId": "11111111-0000-0000-0000-000000000006", "organization": nil, "createdBy": nil}
	for _, prefix := range []string{"/api/v1", "/api/v1/organizations/acme"} {
		handle("GET "+prefix+"/identities", func(w http.ResponseWriter, _ *http.Request, _ request) {
			list := []any{identity}
			if prefix == "/api/v1" {
				list = append(list, operator)
			}
			writeJSON(w, http.StatusOK, map[string]any{"identities": list, "nextCursor": nil})
		})
		handle("POST "+prefix+"/identities", func(w http.ResponseWriter, _ *http.Request, _ request) {
			fail(w, http.StatusForbidden, "permission_denied", map[string]any{"subject": "identity", "action": "create"})
		})
		handle("GET "+prefix+"/groups", func(w http.ResponseWriter, _ *http.Request, _ request) {
			writeJSON(w, http.StatusOK, map[string]any{"groups": []any{
				map[string]any{"id": idPlatform, "slug": "platform", "name": "Platform", "organization": acme, "instanceRole": nil, "memberCount": 2},
			}, "nextCursor": nil})
		})
	}
	handle("GET /api/v1/directory/users", func(w http.ResponseWriter, _ *http.Request, rec request) {
		rows := []any{}
		if strings.Contains("lee@example.com", rec.query.Get("query")) {
			rows = append(rows, map[string]any{"id": idLee, "email": "lee@example.com", "name": "Lee Park", "status": "active"})
		}
		writeJSON(w, http.StatusOK, map[string]any{"users": rows})
	})
	handle("PATCH /api/v1/organizations/acme/users/{id}", func(w http.ResponseWriter, r *http.Request, _ request) {
		if r.PathValue("id") == idSam {
			fail(w, http.StatusForbidden, "permission_denied", map[string]any{"subject": "member", "action": "edit"})
			return
		}
		writeJSON(w, http.StatusOK, orgUser(dana, false))
	})
	handle("POST /api/v1/organizations/acme/users/{action}", func(w http.ResponseWriter, _ *http.Request, _ request) {
		writeJSON(w, http.StatusOK, map[string]any{"link": "/reset-password/xyz", "linkExpiresAt": "2026-10-04T12:00:00.000Z", "mailSent": false})
	})
	group := map[string]any{"id": idPlatform, "slug": "platform", "name": "Platform", "description": "", "organization": acme, "instanceRole": nil, "memberCount": 2,
		"createdAt": "2026-10-01T12:00:00.000Z", "updatedAt": "2026-10-01T12:00:00.000Z"}
	handle("GET /api/v1/organizations/acme/groups/{id}", func(w http.ResponseWriter, _ *http.Request, _ request) {
		detail := map[string]any{"projects": []any{
			map[string]any{"id": "p-1", "slug": "billing", "name": "Billing", "roles": []any{map[string]any{"role": "member"}}, "inherited": false, "organization": nil},
			map[string]any{"id": "p-1", "slug": "billing", "name": "Billing", "roles": []any{map[string]any{"role": "viewer"}}, "inherited": true, "organization": acme},
		}}
		for k, v := range group {
			detail[k] = v
		}
		writeJSON(w, http.StatusOK, detail)
	})
	handle("GET /api/v1/organizations/acme/groups/{id}/members", func(w http.ResponseWriter, _ *http.Request, _ request) {
		writeJSON(w, http.StatusOK, map[string]any{"members": []any{
			map[string]any{"id": "gm-1", "subject": map[string]any{"type": "identity", "id": idOperator},
				"identity": map[string]any{"id": idOperator, "name": "operator"}, "createdAt": "2026-10-01T12:00:00.000Z"},
		}, "nextCursor": nil})
	})
	handle("POST /api/v1/organizations/acme/groups/{id}/members", func(w http.ResponseWriter, _ *http.Request, rec request) {
		writeJSON(w, http.StatusCreated, map[string]any{"id": "gm-new", "subject": rec.body["subject"], "createdAt": "2026-10-01T12:00:00.000Z"})
	})
	handle("DELETE /api/v1/organizations/acme/groups/{id}/members/{member}", func(w http.ResponseWriter, _ *http.Request, _ request) {
		w.WriteHeader(http.StatusNoContent)
	})
	for _, kind := range []string{"users", "identities", "groups"} {
		handle("POST /api/v1/"+kind+"/{action}", func(w http.ResponseWriter, r *http.Request, rec request) {
			id, _, _ := strings.Cut(r.PathValue("action"), ":")
			if id == idSam {
				fail(w, http.StatusConflict, "principal_has_outside_access", map[string]any{"memberships": 2, "privileges": 0, "groups": 1, "instanceAdmin": false})
				return
			}
			if id == idJellyfin && rec.body["organizationId"] != nil {
				fail(w, http.StatusBadRequest, "nothing_to_change", nil)
				return
			}
			if id == idPlatform && rec.body["organizationId"] == nil {
				fail(w, http.StatusBadRequest, "principal_out_of_scope", map[string]any{"members": 2})
				return
			}
			var owner any
			if rec.body["organizationId"] != nil {
				owner = acme
			}
			writeJSON(w, http.StatusOK, map[string]any{"id": id, "organization": owner})
		})
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, st
}

func TestUsersOrg(t *testing.T) {
	srv, st := principalsServer(t)
	loggedIn(t, srv)

	// On the instance, the list says who an organization owns.
	out, err := run(t, "", "users")
	if err != nil || !columnsInOrder(out, "Dana Okafor", "dana@example.com", "-", "acme", "active") ||
		!columnsInOrder(out, "Sam Whitfield", "sam@example.com", "member", "-", "active") {
		t.Fatalf("instance list: %v\n%s", err, out)
	}

	// --org lists the organization's people, external members marked.
	out, err = run(t, "", "users", "--org", "acme")
	if err != nil || st.last(t, "GET", "/users").path != "/api/v1/organizations/acme/users" ||
		!columnsInOrder(out, "NAME", "EMAIL", "STATUS", "2-STEP", "LAST LOGIN", "EXTERNAL") ||
		!columnsInOrder(out, "Sam Whitfield", "sam@example.com", "active", "-", "-", "yes") {
		t.Fatalf("org list: %v\n%s", err, out)
	}
	// A user an organization owns acts on it without saying so.
	st.owner = "acme"
	if _, err := run(t, "", "users", "list"); err != nil || st.last(t, "GET", "/users").path != "/api/v1/organizations/acme/users" {
		t.Fatalf("owned default: %v", err)
	}
	st.owner = ""

	out, err = run(t, "", "users", "show", "--org", "acme", "sam@example.com")
	if err != nil || !columnsInOrder(out, "external member", "yes") || strings.Contains(out, "role") {
		t.Fatalf("show: %v\n%s", err, out)
	}

	// invite: the organization's role, not an instance one.
	out, err = run(t, "", "users", "invite", "--org", "acme", "new@acme.example", "--role", "no-access", "--no-mail")
	if err != nil || !strings.Contains(out, "invited new@acme.example to acme as no-access") ||
		!strings.Contains(out, "hk users resend-invite --org acme new@acme.example") {
		t.Fatalf("invite: %v\n%s", err, out)
	}
	sent := st.last(t, "POST", "/users")
	if sent.path != "/api/v1/organizations/acme/users" || sent.body["orgRole"] != "no-access" {
		t.Fatalf("invite request: %s %v", sent.path, sent.body)
	}
	if _, ok := sent.body["instanceRole"]; ok {
		t.Fatalf("an organization invite sent an instance role: %v", sent.body)
	}

	before := len(st.requests)
	for args, want := range map[string]string{
		"users invite --org acme x@acme.example --role developer": "choose one of admin, member, no-access",
		"users update --org acme dana@example.com --role admin":   "holds no instance role",
		"users list --org acme --role admin":                      "hold no instance role",
		"users remove-photo --org acme dana@example.com":          "drop --org",
	} {
		if _, err := run(t, "", strings.Fields(args)...); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: %v", args, err)
		}
	}
	for _, r := range st.requests[before:] {
		if r.method != "GET" {
			t.Fatalf("a refusal sent %s %s", r.method, r.path)
		}
	}
}

func TestIdentitiesAndGroupsOrg(t *testing.T) {
	srv, st := principalsServer(t)
	loggedIn(t, srv)

	out, err := run(t, "", "identities", "--org", "acme")
	if err != nil || st.last(t, "GET", "/identities").path != "/api/v1/organizations/acme/identities" ||
		!columnsInOrder(out, "jellyfin", "11111111-0000-0000-0000-000000000005", "acme", "Erik Steinke", "never") {
		t.Fatalf("identities --org: %v\n%s", err, out)
	}
	_, err = run(t, "", "identities", "create", "--org", "acme", "sonarr")
	if err == nil || st.last(t, "POST", "/identities").path != "/api/v1/organizations/acme/identities" ||
		!strings.Contains(err.Error(), "needs its identity:create permission") || !strings.Contains(err.Error(), "--org acme") {
		t.Fatalf("create --org refused: %v", err)
	}
	_, err = run(t, "", "identities", "create", "sonarr")
	if err == nil || !strings.Contains(err.Error(), "hk instance grant --user USER --permission identity:create") {
		t.Fatalf("create refused: %v", err)
	}

	out, err = run(t, "", "groups", "--org", "acme")
	if err != nil || st.last(t, "GET", "/groups").path != "/api/v1/organizations/acme/groups" || !columnsInOrder(out, "Platform", "platform", "acme", "none", "2") {
		t.Fatalf("groups --org: %v\n%s", err, out)
	}
	if _, err := run(t, "", "groups", "create", "--org", "acme", "ops", "--role", "member"); err == nil || !strings.Contains(err.Error(), "holds no instance role") {
		t.Fatalf("group instance role: %v", err)
	}
}

func TestTransfers(t *testing.T) {
	srv, st := principalsServer(t)
	loggedIn(t, srv)

	out, err := run(t, "", "users", "transfer", "dana@example.com", "--org", "acme")
	if err != nil || !strings.Contains(out, "moved dana@example.com to the organization acme") {
		t.Fatalf("in: %v\n%s", err, out)
	}
	sent := st.last(t, "POST", ":transfer")
	if sent.path != "/api/v1/users/"+idDana+":transfer" || bodyString(t, sent, "organizationId") != `"`+idAcme+`"` {
		t.Fatalf("in request: %s %v", sent.path, sent.body)
	}
	// Out sends an explicit null.
	if _, err := run(t, "", "users", "transfer", "dana@example.com", "--no-org"); err != nil {
		t.Fatal(err)
	}
	if got := bodyString(t, st.last(t, "POST", ":transfer"), "organizationId"); got != "null" {
		t.Fatalf("out sent %s", got)
	}
	_, err = run(t, "", "users", "transfer", "sam@example.com", "--org", "acme")
	if err == nil || !strings.Contains(err.Error(), "It holds 2 memberships of a project or organization outside it, 1 seat in a group outside it;") {
		t.Fatalf("outside access: %v", err)
	}
	if _, err := run(t, "", "identities", "transfer", "jellyfin", "--no-org"); err != nil || st.last(t, "POST", ":transfer").path != "/api/v1/identities/"+idJellyfin+":transfer" {
		t.Fatalf("identity: %v", err)
	}
	if _, err := run(t, "", "groups", "transfer", "platform", "--org", "acme"); err != nil || st.last(t, "POST", ":transfer").path != "/api/v1/groups/"+idPlatform+":transfer" {
		t.Fatalf("group: %v", err)
	}
	for _, args := range [][]string{
		{"users", "transfer", "dana@example.com"},
		{"users", "transfer", "dana@example.com", "--org", "acme", "--no-org"},
	} {
		if _, err := run(t, "", args...); err == nil || !strings.Contains(err.Error(), "--no-org") {
			t.Fatalf("%v: %v", args, err)
		}
	}
	if _, err := run(t, "", "users", "transfer", "dana@example.com", "--org", "globex"); err == nil || !strings.Contains(err.Error(), "organization_not_found") {
		t.Fatalf("unknown organization: %v", err)
	}
}

func TestOrganizationGroupsSeatExternals(t *testing.T) {
	srv, st := principalsServer(t)
	loggedIn(t, srv)

	// An instance-level person and identity, neither the organization's,
	// are named the way its own are: the directory and the instance's list.
	out, err := run(t, "", "groups", "add", "platform", "--org", "acme", "--user", "lee@example.com", "--identity", "operator")
	if err != nil || !strings.Contains(out, "added lee@example.com, operator to platform") {
		t.Fatalf("add externals: %v\n%s", err, out)
	}
	var added []string
	for _, r := range st.requests {
		if r.method == "POST" && r.path == "/api/v1/organizations/acme/groups/"+idPlatform+"/members" {
			added = append(added, bodyString(t, r, "subject", "id"))
		}
	}
	if strings.Join(added, " ") != `"`+idLee+`" "`+idOperator+`"` {
		t.Fatalf("seated %v", added)
	}
	if _, err := run(t, "", "groups", "add", "platform", "--org", "acme", "--identity", "nobody"); err == nil ||
		!strings.Contains(err.Error(), `"hk identities --org acme" lists them`) {
		t.Fatalf("unknown identity: %v", err)
	}
	if _, err := run(t, "", "groups", "add", "nope", "--org", "acme", "--user", "lee@example.com"); err == nil ||
		!strings.Contains(err.Error(), `"hk groups --org acme" lists them`) {
		t.Fatalf("unknown group: %v", err)
	}

	// Removing one is answered from the group's own member list.
	if out, err := run(t, "", "groups", "remove", "platform", "--org", "acme", "--identity", "operator", "-y"); err != nil || !strings.Contains(out, "removed operator") {
		t.Fatalf("remove: %v\n%s", err, out)
	}
	if got := st.last(t, "DELETE", "/members/gm-1").path; got != "/api/v1/organizations/acme/groups/"+idPlatform+"/members/gm-1" {
		t.Fatalf("removed %s", got)
	}

	// show: the organization owns it, and a project reached both ways is
	// listed twice, once direct and once through the organization.
	out, err = run(t, "", "groups", "show", "platform", "--org", "acme")
	if err != nil || !columnsInOrder(out, "organization", "managed by Acme (acme)") || strings.Contains(out, "instance role") ||
		!columnsInOrder(out, "PROJECT", "ROLES", "VIA") || !columnsInOrder(out, "billing", "member", "direct") ||
		!columnsInOrder(out, "billing", "viewer", "org acme") {
		t.Fatalf("show: %v\n%s", err, out)
	}
}

func TestOrganizationPeopleFollowUps(t *testing.T) {
	srv, st := principalsServer(t)
	loggedIn(t, srv)

	if _, err := run(t, "", "users", "--org", "acme", "--external"); err != nil || st.last(t, "GET", "/users").query.Get("external") != "true" {
		t.Fatalf("--external: %v", err)
	}
	if _, err := run(t, "", "users", "list", "--org", "acme", "--external=false"); err != nil || st.last(t, "GET", "/users").query.Get("external") != "false" {
		t.Fatalf("--external=false: %v", err)
	}
	if _, err := run(t, "", "users", "--external"); err == nil || !strings.Contains(err.Error(), "add --org ORG") {
		t.Fatalf("--external without --org: %v", err)
	}

	// An external member's account is the instance's.
	_, err := run(t, "", "users", "disable", "--org", "acme", "sam@example.com", "-y")
	if err == nil || !strings.Contains(err.Error(), "an external member of acme, is the instance's") ||
		!strings.Contains(err.Error(), "hk members rm --org acme --user sam@example.com") {
		t.Fatalf("external account: %v", err)
	}
	// A link command repeats itself with --org.
	_, errOut, err := runSplit(t, "users", "reset-password", "--org", "acme", "dana@example.com", "-y")
	if err != nil || !strings.Contains(errOut, "hk users reset-password --org acme dana@example.com") {
		t.Fatalf("reset-password: %v\n%s", err, errOut)
	}
}

func TestTransferRefusalsWorded(t *testing.T) {
	srv, _ := principalsServer(t)
	loggedIn(t, srv)

	if _, err := run(t, "", "identities", "transfer", "jellyfin", "--org", "acme"); err == nil || !strings.Contains(err.Error(), "The identity is already there") {
		t.Fatalf("same place: %v", err)
	}
	_, err := run(t, "", "groups", "transfer", "platform", "--no-org")
	if err == nil || !strings.Contains(err.Error(), "still holds 2 members the organization owns") || strings.Contains(err.Error(), "two transfers") {
		t.Fatalf("group holding owned people: %v", err)
	}
}
