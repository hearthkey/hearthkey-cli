package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-cli/internal/config"
)

// orgsState is what orgsServer holds and was asked.
type orgsState struct {
	orgs       []map[string]any
	policy     map[string]any
	guardrails []map[string]any
	requests   []request
	// owned makes DELETE refuse with organization_not_empty.
	owned bool
	// door is the code every read of an organization answers with, as an
	// organization whose policy refuses the session would; off is
	// organizations turned off in the server, which refuses creating one.
	door string
	off  bool
	// leave is the code :leave answers with, when set.
	leave string
	// lockOut refuses turning requireMfa on, as for a session without a
	// second step.
	lockOut bool
}

func (s *orgsState) last(t *testing.T, method, suffix string) request {
	t.Helper()
	for i := len(s.requests) - 1; i >= 0; i-- {
		if s.requests[i].method == method && strings.HasSuffix(s.requests[i].path, suffix) {
			return s.requests[i]
		}
	}
	t.Fatalf("no %s request ending in %q; saw %v", method, suffix, s.requests)
	return request{}
}

func orgRow(slug, name string) map[string]any {
	return map[string]any{
		"id": "00000000-0000-0000-0000-0000000000" + slug[:2], "slug": slug, "name": name, "description": "",
		"roles": []string{"admin"}, "privileges": json.RawMessage(`[{"subject": "project", "action": ["create"]}]`),
		"projectRoles": []string{"member"}, "viaGroups": []string{}, "isMember": true,
		"counts":    map[string]int{"projects": 3, "users": 12, "identities": 4, "groups": 2},
		"deletedAt": nil, "createdBy": nil,
		"createdAt": "2026-10-01T12:00:00.000Z", "updatedAt": "2026-10-01T12:00:00.000Z",
	}
}

// orgsServer is an in-memory organizations API on the real routes.
func orgsServer(t *testing.T) (*httptest.Server, *orgsState) {
	t.Helper()
	st := &orgsState{
		orgs: []map[string]any{orgRow("acme", "Acme")},
		policy: map[string]any{
			"requireMfa": "admins", "sessionIdleTimeout": nil, "sessionMaxLifetime": 604800, "identityTokenTtl": nil,
			"allowExternalMembers": true, "hiddenRoles": []string{"viewer"}, "externalMemberCount": 2,
			"instanceLimits": map[string]int{"sessionIdleTimeout": 43200, "sessionMaxLifetime": 2592000, "identityTokenTtl": 3600, "identityTokenTtlMin": 300},
			"updatedAt":      "2026-10-01T12:00:00.000Z",
		},
		guardrails: []map[string]any{{
			"id": "g-1", "slug": "prod-human-only", "name": "prod-human-only", "description": "", "appliesTo": "identities",
			"permissions": json.RawMessage(`[{"subject": "secrets", "inverted": true, "action": ["readValue"], "conditions": {"environment": "prod"}}]`),
			"createdBy":   nil, "createdAt": "2026-10-01T12:00:00.000Z", "updatedAt": "2026-10-01T12:00:00.000Z",
		}},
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
	find := func(ref string) map[string]any {
		for _, o := range st.orgs {
			if o["slug"] == ref || o["id"] == ref {
				return o
			}
		}
		return nil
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
			if org := r.PathValue("org"); org != "" && find(org) == nil {
				fail(w, http.StatusNotFound, "organization_not_found", nil)
				return
			}
			h(w, r, rec)
		})
	}
	handle("GET /api/v1/organizations", func(w http.ResponseWriter, _ *http.Request, rec request) {
		rows := st.orgs
		if rec.query.Get("all") == "true" {
			rows = nil
			for _, o := range st.orgs {
				row := map[string]any{}
				for k, v := range o {
					row[k] = v
				}
				row["admins"] = []map[string]any{{"id": "u-1", "email": "ops@acme.example", "name": "Ops", "photoUrl": nil, "status": "active"}}
				rows = append(rows, row)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"organizations": rows, "nextCursor": nil, "totalCount": len(rows)})
	})
	handle("GET /api/v1/status", func(w http.ResponseWriter, _ *http.Request, _ request) {
		writeJSON(w, http.StatusOK, map[string]any{"name": "hearthkey", "features": map[string]bool{"organizations": !st.off}})
	})
	handle("POST /api/v1/organizations", func(w http.ResponseWriter, _ *http.Request, rec request) {
		if st.off {
			fail(w, http.StatusForbidden, "organizations_disabled", nil)
			return
		}
		name, _ := rec.body["name"].(string)
		row := orgRow(strings.ToLower(name), name)
		st.orgs = append(st.orgs, row)
		var invite any
		if admin, _ := rec.body["firstAdmin"].(map[string]any); admin["type"] == "email" {
			invite = map[string]any{
				"user":          map[string]any{"id": "u-new", "email": admin["email"], "firstName": "", "status": "invited"},
				"link":          "/invite/abc123",
				"linkExpiresAt": "2026-10-04T12:00:00.000Z", "mailSent": false,
			}
		}
		writeJSON(w, http.StatusCreated, map[string]any{"organization": row, "invite": invite})
	})
	handle("GET /api/v1/organizations/{org}", func(w http.ResponseWriter, r *http.Request, _ request) {
		if st.door != "" {
			fail(w, http.StatusForbidden, st.door, map[string]any{"organizationId": idAcme, "organizationSlug": "acme", "organizationName": "Acme"})
			return
		}
		writeJSON(w, http.StatusOK, find(r.PathValue("org")))
	})
	handle("PATCH /api/v1/organizations/{org}", func(w http.ResponseWriter, r *http.Request, rec request) {
		o := find(r.PathValue("org"))
		for k, v := range rec.body {
			o[k] = v
		}
		writeJSON(w, http.StatusOK, o)
	})
	handle("DELETE /api/v1/organizations/{org}", func(w http.ResponseWriter, r *http.Request, rec request) {
		if rec.query.Get("confirm") != r.PathValue("org") {
			fail(w, http.StatusBadRequest, "confirmation_mismatch", nil)
			return
		}
		if st.owned {
			fail(w, http.StatusConflict, "organization_not_empty", map[string]any{"projects": 3, "users": 12, "identities": 0, "groups": 0})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	// An action is a colon suffix on the organization's own segment.
	handle("POST /api/v1/organizations/{action}", func(w http.ResponseWriter, r *http.Request, rec request) {
		ref, action, _ := strings.Cut(r.PathValue("action"), ":")
		o := find(ref)
		if o == nil {
			fail(w, http.StatusNotFound, "organization_not_found", nil)
			return
		}
		if action == "leave" && st.leave != "" {
			fail(w, http.StatusConflict, st.leave, nil)
			return
		}
		if action == "restore" {
			if slug, ok := rec.body["slug"].(string); ok {
				o["slug"] = slug
			}
			writeJSON(w, http.StatusOK, o)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	handle("GET /api/v1/organizations/{org}/projects", func(w http.ResponseWriter, _ *http.Request, _ request) {
		writeJSON(w, http.StatusOK, map[string]any{"projects": []map[string]any{{
			"id": "p-1", "slug": "billing", "name": "Billing", "roles": []string{"member"}, "environments": []map[string]any{{"slug": "dev"}, {"slug": "prod"}},
			"organization": map[string]any{"id": "o", "slug": "acme", "name": "Acme"}, "createdAt": "2026-10-01T12:00:00.000Z",
		}}, "nextCursor": nil})
	})
	handle("GET /api/v1/organizations/{org}/policy", func(w http.ResponseWriter, _ *http.Request, _ request) {
		writeJSON(w, http.StatusOK, st.policy)
	})
	handle("PATCH /api/v1/organizations/{org}/policy", func(w http.ResponseWriter, _ *http.Request, rec request) {
		if st.lockOut && rec.body["requireMfa"] != nil {
			fail(w, http.StatusForbidden, "mfa_required_by_organization", map[string]any{"organizationId": idAcme, "organizationSlug": "acme", "organizationName": "Acme"})
			return
		}
		if v, ok := rec.body["sessionMaxLifetime"].(float64); ok && v > 2592000 {
			fail(w, http.StatusBadRequest, "policy_exceeds_instance", map[string]any{"setting": "sessionMaxLifetime", "max": 2592000})
			return
		}
		for k, v := range rec.body {
			st.policy[k] = v
		}
		writeJSON(w, http.StatusOK, st.policy)
	})
	handle("GET /api/v1/organizations/{org}/guardrails", func(w http.ResponseWriter, _ *http.Request, _ request) {
		writeJSON(w, http.StatusOK, map[string]any{"guardrails": st.guardrails, "nextCursor": nil})
	})
	handle("POST /api/v1/organizations/{org}/guardrails", func(w http.ResponseWriter, _ *http.Request, rec request) {
		if rec.body["slug"] == "taken" {
			fail(w, http.StatusConflict, "guardrail_slug_taken", nil)
			return
		}
		row := map[string]any{"id": "g-new", "slug": rec.body["slug"], "name": rec.body["slug"], "appliesTo": rec.body["appliesTo"],
			"permissions": rec.body["permissions"], "createdAt": "2026-10-01T12:00:00.000Z", "updatedAt": "2026-10-01T12:00:00.000Z"}
		st.guardrails = append(st.guardrails, row)
		writeJSON(w, http.StatusCreated, row)
	})
	findGuardrail := func(slug string) map[string]any {
		for _, gr := range st.guardrails {
			if gr["slug"] == slug {
				return gr
			}
		}
		return nil
	}
	handle("PATCH /api/v1/organizations/{org}/guardrails/{slug}", func(w http.ResponseWriter, r *http.Request, rec request) {
		gr := findGuardrail(r.PathValue("slug"))
		switch {
		case gr == nil:
			fail(w, http.StatusNotFound, "guardrail_not_found", nil)
			return
		case rec.body["slug"] == "taken":
			fail(w, http.StatusConflict, "guardrail_slug_taken", nil)
			return
		}
		for k, v := range rec.body {
			gr[k] = v
		}
		writeJSON(w, http.StatusOK, gr)
	})
	handle("DELETE /api/v1/organizations/{org}/guardrails/{slug}", func(w http.ResponseWriter, r *http.Request, _ request) {
		if findGuardrail(r.PathValue("slug")) == nil {
			fail(w, http.StatusNotFound, "guardrail_not_found", nil)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	handle("GET /api/v1/directory/users", func(w http.ResponseWriter, _ *http.Request, rec request) {
		rows := []map[string]any{}
		if strings.Contains("dana@example.com", rec.query.Get("query")) {
			rows = append(rows, map[string]any{"id": idDana, "email": "dana@example.com", "name": "Dana Okafor", "status": "active"})
		}
		writeJSON(w, http.StatusOK, map[string]any{"users": rows})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, st
}

// loggedIn points the CLI at srv with a stored session and no project.
func loggedIn(t *testing.T, srv *httptest.Server) {
	t.Helper()
	isolate(t)
	if err := config.Save(config.Config{Server: srv.URL, Token: "tok-1"}); err != nil {
		t.Fatal(err)
	}
}

func TestOrgsLifecycle(t *testing.T) {
	srv, st := orgsServer(t)
	loggedIn(t, srv)

	out, err := run(t, "", "orgs")
	if err != nil || !columnsInOrder(out, "acme", "Acme", "admin; projects: developer", "3", "12", "4", "2") {
		t.Fatalf("list: %v\n%s", err, out)
	}
	if strings.Contains(out, "turned off") {
		t.Fatalf("organizations turned on need no note:\n%s", out)
	}
	st.off = true
	out, err = run(t, "", "orgs", "list", "--all")
	if err != nil || !columnsInOrder(out, "ADMINS", "DELETED") || !columnsInOrder(out, "acme", "ops@acme.example") ||
		!strings.Contains(out, "organizations are turned off") || !strings.Contains(out, "HEARTHKEY_ORGANIZATIONS=true") {
		t.Fatalf("list --all: %v\n%s", err, out)
	}
	if st.last(t, "GET", "/organizations").query.Get("all") != "true" {
		t.Fatal("--all was not sent")
	}
	st.off = false
	out, err = run(t, "", "orgs", "-o", "json")
	if err != nil || !strings.Contains(out, `"organizations"`) {
		t.Fatalf("list json: %v\n%s", err, out)
	}

	// create: the first admin is the caller, an existing user (found in
	// the directory) or an invitation, whose link is shown once.
	if out, err := run(t, "", "orgs", "create", "Globex"); err != nil || !strings.Contains(out, "You are its admin.") {
		t.Fatalf("create: %v\n%s", err, out)
	}
	if _, ok := st.last(t, "POST", "/organizations").body["firstAdmin"]; ok {
		t.Fatal("create sent a first admin for me")
	}
	if _, err := run(t, "", "orgs", "create", "Initech", "--admin", "dana@example.com"); err != nil {
		t.Fatal(err)
	}
	if got := bodyString(t, st.last(t, "POST", "/organizations"), "firstAdmin"); got != `{"id":"`+idDana+`","type":"user"}` {
		t.Fatalf("existing admin: %s", got)
	}
	out, err = run(t, "", "orgs", "create", "Umbrella", "--admin", "new@umbrella.example", "--no-mail")
	if err != nil || !strings.Contains(out, "/invite/abc123") || !strings.Contains(out, "will not be shown again") {
		t.Fatalf("invited admin: %v\n%s", err, out)
	}
	sent := st.last(t, "POST", "/organizations")
	if bodyString(t, sent, "firstAdmin") != `{"email":"new@umbrella.example","type":"email"}` || bodyString(t, sent, "sendMail") != "false" {
		t.Fatalf("invited admin body: %v", sent.body)
	}
	if _, err := run(t, "", "orgs", "create", "X", "--no-mail"); err == nil || !strings.Contains(err.Error(), "invited by email") {
		t.Fatalf("--no-mail without an email: %v", err)
	}

	out, err = run(t, "", "orgs", "show", "acme")
	if err != nil || !columnsInOrder(out, "your roles", "admin") || !columnsInOrder(out, "in its projects", "developer") ||
		!columnsInOrder(out, "may create", "projects") || !columnsInOrder(out, "owns", "3 projects · 12 users · 4 identities · 2 groups") {
		t.Fatalf("show: %v\n%s", err, out)
	}
	if _, err := run(t, "", "orgs", "show", "nope"); err == nil || !strings.Contains(err.Error(), "organization_not_found") {
		t.Fatalf("show unknown: %v", err)
	}
	if out, err := run(t, "", "orgs", "update", "acme", "--description", "Widgets"); err != nil || !strings.Contains(out, "updated acme") {
		t.Fatalf("update: %v\n%s", err, out)
	}
	if got := st.last(t, "PATCH", "/organizations/acme").body; len(got) != 1 || got["description"] != "Widgets" {
		t.Fatalf("update body: %v", got)
	}
	out, err = run(t, "", "orgs", "projects", "acme")
	if err != nil || !columnsInOrder(out, "billing", "Billing", "member", "dev, prod") {
		t.Fatalf("projects: %v\n%s", err, out)
	}

	// The ways in and out: join, leave, delete (refused while it owns
	// things), restore and purge.
	if _, err := run(t, "", "orgs", "join", "acme", "-y"); err != nil || st.last(t, "POST", ":join").path != "/api/v1/organizations/acme:join" {
		t.Fatalf("join: %v", err)
	}
	if _, err := run(t, "", "orgs", "leave", "acme", "-y"); err != nil || st.last(t, "POST", ":leave").path != "/api/v1/organizations/acme:leave" {
		t.Fatalf("leave: %v", err)
	}
	st.owned = true
	_, err = run(t, "", "orgs", "rm", "acme", "--confirm", "acme")
	if err == nil || !strings.Contains(err.Error(), "It still owns 3 projects, 12 users") {
		t.Fatalf("rm not empty: %v", err)
	}
	st.owned = false
	if _, err := run(t, "", "orgs", "rm", "acme"); err == nil || !strings.Contains(err.Error(), "confirm") {
		t.Fatalf("rm without --confirm: %v", err)
	}
	if out, err := run(t, "", "orgs", "rm", "acme", "--confirm", "acme"); err != nil || !strings.Contains(out, "deleted acme") {
		t.Fatalf("rm: %v\n%s", err, out)
	}
	if _, err := run(t, "", "orgs", "purge", "acme", "--confirm", "acme"); err != nil {
		t.Fatal(err)
	}
	if got := st.last(t, "POST", ":purge"); got.query.Get("confirm") != "acme" {
		t.Fatalf("purge confirm: %v", got.query)
	}
	if _, err := run(t, "", "orgs", "restore", "acme", "--slug", "acme-2"); err != nil {
		t.Fatal(err)
	}
	if got := bodyString(t, st.last(t, "POST", ":restore"), "slug"); got != `"acme-2"` {
		t.Fatalf("restore slug: %s", got)
	}
}

func TestOrgsPolicy(t *testing.T) {
	srv, st := orgsServer(t)
	loggedIn(t, srv)

	out, err := run(t, "", "orgs", "policy", "show", "acme")
	if err != nil {
		t.Fatalf("show: %v\n%s", err, out)
	}
	for _, row := range [][]string{
		{"require-mfa", "admins"},
		{"session-idle", "default (the instance's 12h)"},
		{"session-max", "7d", "(the instance allows 30d)"},
		{"identity-token-ttl", "default (the instance's 1h)"},
		{"external-members", "allowed (2 external memberships now)"},
		{"hidden roles", "viewer"},
	} {
		if !columnsInOrder(out, row...) {
			t.Fatalf("show %v:\n%s", row, out)
		}
	}

	// Durations go as whole seconds, "default" as null; --hide-role and
	// --unhide-role send the whole set, changed from the one there now.
	_, err = run(t, "", "orgs", "policy", "set", "acme", "--require-mfa", "everyone", "--session-idle", "8h",
		"--session-max", "default", "--identity-token-ttl", "15m", "--external-members=false",
		"--hide-role", "developer", "--unhide-role", "viewer")
	if err != nil {
		t.Fatalf("set: %v", err)
	}
	sent := st.last(t, "PATCH", "/policy")
	for field, want := range map[string]string{
		"requireMfa": `"everyone"`, "sessionIdleTimeout": "28800", "sessionMaxLifetime": "null",
		"identityTokenTtl": "900", "allowExternalMembers": "false", "hiddenRoles": `["member"]`,
	} {
		if got := bodyString(t, sent, field); got != want {
			t.Fatalf("%s sent as %s, want %s", field, got, want)
		}
	}
	// Only what is given is sent.
	if _, err := run(t, "", "orgs", "policy", "set", "acme", "--session-max", "2w"); err != nil {
		t.Fatal(err)
	}
	if got := st.last(t, "PATCH", "/policy").body; len(got) != 1 || got["sessionMaxLifetime"] != float64(1209600) {
		t.Fatalf("one field: %v", got)
	}

	_, err = run(t, "", "orgs", "policy", "set", "acme", "--session-max", "60d")
	if err == nil || !strings.Contains(err.Error(), "policy_exceeds_instance") || !strings.Contains(err.Error(), "at most 30d") {
		t.Fatalf("exceeds: %v", err)
	}
	before := len(st.requests)
	for args, want := range map[string]string{
		"orgs policy set acme":                                         "nothing to change",
		"orgs policy set acme --session-idle soon":                     "a duration such as 30m",
		"orgs policy set acme --session-idle 1.5s":                     "whole number of seconds",
		"orgs policy set acme --require-mfa sometimes":                 "choose one of off, admins, everyone",
		"orgs policy set acme --hide-role admin":                       "admin cannot be hidden",
		"orgs policy set acme --hide-role auditor":                     "choose member (or developer), viewer or no-access",
		"orgs policy set acme --hide-role viewer --unhide-role viewer": "both hidden and unhidden",
	} {
		if _, err := run(t, "", strings.Fields(args)...); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: %v", args, err)
		}
	}
	if len(st.requests) != before {
		t.Fatalf("a refusal reached the server: %v", st.requests[before:])
	}
}

func TestOrgsGuardrails(t *testing.T) {
	srv, st := orgsServer(t)
	loggedIn(t, srv)

	out, err := run(t, "", "orgs", "guardrails", "list", "acme")
	if err != nil || !columnsInOrder(out, "prod-human-only", "identities", "forbid", "secrets", "readValue", "prod") {
		t.Fatalf("list: %v\n%s", err, out)
	}
	rules := `[{"subject": "environments", "action": ["delete"], "inverted": true}]`
	out, err = run(t, rules, "orgs", "guardrails", "add", "acme", "no-env-deletes", "--applies-to", "all", "--rules", "-")
	if err != nil || !strings.Contains(out, "added the guardrail no-env-deletes to acme, for everyone in its projects") {
		t.Fatalf("add: %v\n%s", err, out)
	}
	sent := st.last(t, "POST", "/guardrails")
	if bodyString(t, sent, "appliesTo") != `"all"` || !strings.Contains(bodyString(t, sent, "permissions"), `"inverted":true`) {
		t.Fatalf("add body: %v", sent.body)
	}
	// A rule that allows anything is refused before it is sent.
	before := len(st.requests)
	_, err = run(t, `[{"subject": "secrets", "action": ["readValue"]}]`, "orgs", "guardrails", "add", "acme", "x", "--applies-to", "users", "--rules", "-")
	if err == nil || !strings.Contains(err.Error(), "a guardrail only forbids") {
		t.Fatalf("allow rule: %v", err)
	}
	if _, err := run(t, rules, "orgs", "guardrails", "add", "acme", "x", "--applies-to", "robots", "--rules", "-"); err == nil || !strings.Contains(err.Error(), "choose one of users, identities, all") {
		t.Fatalf("bad applies-to: %v", err)
	}
	if len(st.requests) != before {
		t.Fatal("a refused guardrail reached the server")
	}
	if _, err := run(t, "", "orgs", "guardrails", "rm", "acme", "no-env-deletes"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("rm without confirmation: %v", err)
	}
	if out, err := run(t, "", "orgs", "guardrails", "rm", "acme", "no-env-deletes", "-y"); err != nil || !strings.Contains(out, "removed the guardrail") {
		t.Fatalf("rm: %v\n%s", err, out)
	}
	if got := st.last(t, "DELETE", "/guardrails/no-env-deletes").path; got != "/api/v1/organizations/acme/guardrails/no-env-deletes" {
		t.Fatalf("rm path: %s", got)
	}
}

func TestParseDuration(t *testing.T) {
	for raw, want := range map[string]int{"30m": 1800, "8h": 28800, "7d": 604800, "2w": 1209600, "1h30m": 5400, "300s": 300} {
		got, err := parseDuration("--x", raw)
		if err != nil || got == nil || *got != want {
			t.Fatalf("%s: %v %v", raw, got, err)
		}
		if back, err := parseDuration("--x", formatSeconds(want)); err != nil || *back != want {
			t.Fatalf("%s does not read back: %v", formatSeconds(want), err)
		}
	}
	if got, err := parseDuration("--x", "default"); got != nil || err != nil {
		t.Fatalf("default: %v %v", got, err)
	}
	for _, bad := range []string{"", "0s", "-5m", "1d12h", "soon"} {
		if _, err := parseDuration("--x", bad); err == nil {
			t.Fatalf("%q was accepted", bad)
		}
	}
}

// The refusals any command can meet say what to do next.
func TestOrgsRefusalsNextStep(t *testing.T) {
	srv, st := orgsServer(t)
	loggedIn(t, srv)

	st.off = true
	_, err := run(t, "", "orgs", "create", "Globex")
	if err == nil || !strings.Contains(err.Error(), "organizations_disabled") || !strings.Contains(err.Error(), "HEARTHKEY_ORGANIZATIONS=true") {
		t.Fatalf("organizations_disabled: %v", err)
	}
	st.off = false
	for code, want := range map[string]string{
		"mfa_required_by_organization": "Acme requires two-step verification of you",
		"organization_session_expired": "Sign in again (`hk login`) to act there; your session still works outside Acme.",
		"organization_token_expired":   "Log the identity in again",
	} {
		st.door = code
		_, err := run(t, "", "orgs", "show", "acme")
		if err == nil || !strings.Contains(err.Error(), code) || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: %v", code, err)
		}
	}
}

func TestOrgsGuardrailsUpdateAndRefusals(t *testing.T) {
	srv, st := orgsServer(t)
	loggedIn(t, srv)

	rules := `[{"subject": "secrets", "action": ["readValue", "edit"], "inverted": true, "conditions": {"environment": "prod"}}]`
	out, err := run(t, rules, "orgs", "guardrails", "update", "acme", "prod-human-only", "--applies-to", "all", "--rules", "-", "--name", "Prod")
	if err != nil || !strings.Contains(out, "updated the guardrail prod-human-only of acme, for everyone in its projects") ||
		!strings.Contains(out, "readValue edit") {
		t.Fatalf("update: %v\n%s", err, out)
	}
	sent := st.last(t, "PATCH", "/guardrails/prod-human-only")
	if sent.body["appliesTo"] != "all" || sent.body["name"] != "Prod" || sent.body["permissions"] == nil {
		t.Fatalf("update sent %v", sent.body)
	}
	if _, ok := sent.body["slug"]; ok {
		t.Fatalf("update sent a slug it was not given: %v", sent.body)
	}
	if _, err := run(t, "", "orgs", "guardrails", "update", "acme", "prod-human-only", "--slug", "prod-only"); err != nil ||
		bodyString(t, st.last(t, "PATCH", "/guardrails/prod-human-only"), "slug") != `"prod-only"` {
		t.Fatalf("rename: %v", err)
	}

	before := len(st.requests)
	for args, want := range map[string]string{
		"orgs guardrails update acme prod-only":                          "nothing to change",
		"orgs guardrails update acme prod-only --applies-to robots":      "choose one of users, identities, all",
		"orgs guardrails update acme prod-only --rules " + allowRules(t): "a guardrail only forbids",
	} {
		if _, err := run(t, "", strings.Fields(args)...); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: %v", args, err)
		}
	}
	if len(st.requests) != before {
		t.Fatal("a refused update reached the server")
	}

	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"orgs", "guardrails", "update", "acme", "nope", "--name", "x"}, "`hk orgs guardrails list acme` lists them"},
		{[]string{"orgs", "guardrails", "rm", "acme", "nope", "-y"}, "`hk orgs guardrails list acme` lists them"},
		{[]string{"orgs", "guardrails", "update", "acme", "prod-only", "--slug", "taken"}, "already called taken; choose another --slug"},
		{[]string{"orgs", "guardrails", "add", "acme", "taken", "--applies-to", "all", "--rules", "-"}, "`hk orgs guardrails update acme taken`"},
	} {
		if _, err := run(t, rules, c.args...); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Fatalf("%v: %v", c.args, err)
		}
	}
}

// allowRules writes a rule list that allows something and returns its path.
func allowRules(t *testing.T) string {
	t.Helper()
	path := t.TempDir() + "/allow.json"
	if err := os.WriteFile(path, []byte(`[{"subject": "secrets", "action": ["readValue"]}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOrgsPolicyAndLeaveRefusals(t *testing.T) {
	srv, st := orgsServer(t)
	loggedIn(t, srv)

	before := len(st.requests)
	if _, err := run(t, "", "orgs", "policy", "set", "acme", "--identity-token-ttl", "1m"); err == nil || !strings.Contains(err.Error(), "at least 5m") {
		t.Fatalf("below the floor: %v", err)
	}
	if len(st.requests) != before {
		t.Fatal("a refused policy reached the server")
	}
	st.lockOut = true
	_, err := run(t, "", "orgs", "policy", "set", "acme", "--require-mfa", "everyone")
	if err == nil || !strings.Contains(err.Error(), "would lock you out of acme") || !strings.Contains(err.Error(), "then run this again") {
		t.Fatalf("lock-out: %v", err)
	}

	st.leave = "last_admin"
	if _, err := run(t, "", "orgs", "leave", "acme", "-y"); err == nil || !strings.Contains(err.Error(), "hk members add --org acme --user USER --role admin") {
		t.Fatalf("last admin: %v", err)
	}
	st.leave = "membership_not_found"
	if _, err := run(t, "", "orgs", "leave", "acme", "-y"); err == nil || !strings.Contains(err.Error(), "no membership of your own there") {
		t.Fatalf("no membership: %v", err)
	}
}
