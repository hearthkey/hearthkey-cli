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

// adminUser is one row of the fake users API.
type adminUser struct {
	id, email, firstName, lastName, instanceRole, status string
	totp                                                 bool
	passkeys                                             int
	groups                                               []string // slugs
	inviteExpiresAt, lastLoginAt                         *string
}

func (u *adminUser) name() string { return strings.TrimSpace(u.firstName + " " + u.lastName) }

func (u *adminUser) toJSON() map[string]any {
	groups := []map[string]any{}
	for _, slug := range u.groups {
		groups = append(groups, map[string]any{"id": "g-" + slug, "slug": slug, "name": strings.ToUpper(slug[:1]) + slug[1:]})
	}
	return map[string]any{
		"id": u.id, "email": u.email, "firstName": u.firstName, "lastName": u.lastName,
		"displayName": "", "name": u.name(), "photoUrl": nil, "status": u.status,
		"instanceRole": u.instanceRole, "canCreateProjects": u.instanceRole == "admin",
		"mfa":             map[string]any{"totp": u.totp, "passkeys": u.passkeys},
		"groups":          groups,
		"inviteExpiresAt": u.inviteExpiresAt, "lastLoginAt": u.lastLoginAt,
		"createdAt": "2026-09-01T00:00:00.000Z", "updatedAt": "2026-09-01T00:00:00.000Z",
	}
}

// userCalls records the requests the tests need to check, beyond output.
type userCalls struct {
	invite          map[string]any
	patch           map[string]any
	deleteConfirm   string
	resendSendMail  *bool
	resetPwSendMail *bool
	resetMFAHit     bool
}

// usersServer is an in-memory users and groups API with the real routes,
// starting with one admin (Erik) and one active member (Sam), neither
// missing a second factor. calls records requests for the tests to inspect.
func usersServer(t *testing.T) (srv *httptest.Server, users *[]*adminUser, calls *userCalls) {
	t.Helper()
	list := []*adminUser{
		{id: "00000000-0000-0000-0000-000000000001", email: "erik@example.com", firstName: "Erik", lastName: "Steinke", instanceRole: "admin", status: "active", totp: true},
		{id: "00000000-0000-0000-0000-000000000002", email: "sam@example.com", firstName: "Sam", lastName: "Whitfield", instanceRole: "member", status: "active", totp: true},
	}
	groups := []map[string]any{{"id": "g-platform", "slug": "platform", "name": "Platform", "memberCount": 1}}
	c := &userCalls{}
	n := 2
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
	find := func(id string) *adminUser {
		for _, u := range list {
			if u.id == id {
				return u
			}
		}
		return nil
	}
	findByEmail := func(email string) *adminUser {
		for _, u := range list {
			if strings.EqualFold(u.email, email) {
				return u
			}
		}
		return nil
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/auth/me", authed(instanceMe))
	mux.HandleFunc("GET /api/v1/groups", authed(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"groups": groups, "nextCursor": nil})
	}))
	mux.HandleFunc("GET /api/v1/users", authed(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		out := []map[string]any{}
		for _, u := range list {
			if s := q.Get("status"); s != "" && u.status != s {
				continue
			}
			if role := q.Get("role"); role != "" && u.instanceRole != role {
				continue
			}
			if search := q.Get("search"); search != "" && !strings.EqualFold(u.email, search) && !strings.Contains(strings.ToLower(u.name()), strings.ToLower(search)) {
				continue
			}
			out = append(out, u.toJSON())
		}
		writeJSON(w, http.StatusOK, map[string]any{"users": out, "nextCursor": nil})
	}))
	mux.HandleFunc("POST /api/v1/users", authed(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		c.invite = body
		email, _ := body["email"].(string)
		if findByEmail(email) != nil {
			fail(w, http.StatusConflict, "email_taken")
			return
		}
		n++
		u := &adminUser{id: fmt.Sprintf("00000000-0000-0000-0000-%012d", n), email: email, status: "invited"}
		u.instanceRole, _ = body["instanceRole"].(string)
		for _, gid := range body["groups"].([]any) {
			u.groups = append(u.groups, strings.TrimPrefix(gid.(string), "g-"))
		}
		// A real server splits the name later; the fixture just remembers the
		// local part so "Give <name> this link" has something to show.
		u.firstName = strings.Split(email, "@")[0]
		list = append(list, u)
		writeJSON(w, http.StatusCreated, map[string]any{
			"user": u.toJSON(), "link": "/invite/hki_" + u.id, "linkExpiresAt": "2026-09-12T12:00:00.000Z", "mailSent": false,
		})
	}))
	mux.HandleFunc("GET /api/v1/users/{id}", authed(func(w http.ResponseWriter, r *http.Request) {
		u := find(r.PathValue("id"))
		if u == nil {
			fail(w, http.StatusNotFound, "user_not_found")
			return
		}
		writeJSON(w, http.StatusOK, u.toJSON())
	}))
	mux.HandleFunc("PATCH /api/v1/users/{id}", authed(func(w http.ResponseWriter, r *http.Request) {
		u := find(r.PathValue("id"))
		if u == nil {
			fail(w, http.StatusNotFound, "user_not_found")
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		c.patch = body
		if v, ok := body["instanceRole"].(string); ok {
			u.instanceRole = v
		}
		if v, ok := body["status"].(string); ok {
			u.status = v
		}
		if v, ok := body["firstName"].(string); ok {
			u.firstName = v
		}
		if v, ok := body["lastName"].(string); ok {
			u.lastName = v
		}
		if v, ok := body["email"].(string); ok {
			u.email = v
		}
		writeJSON(w, http.StatusOK, u.toJSON())
	}))
	mux.HandleFunc("DELETE /api/v1/users/{id}", authed(func(w http.ResponseWriter, r *http.Request) {
		u := find(r.PathValue("id"))
		if u == nil {
			fail(w, http.StatusNotFound, "user_not_found")
			return
		}
		c.deleteConfirm = r.URL.Query().Get("confirm")
		if c.deleteConfirm != u.email {
			fail(w, http.StatusBadRequest, "confirmation_mismatch")
			return
		}
		u.status, u.email = "deleted", "deleted-"+u.id
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("DELETE /api/v1/users/{id}/photo", authed(func(w http.ResponseWriter, r *http.Request) {
		if find(r.PathValue("id")) == nil {
			fail(w, http.StatusNotFound, "user_not_found")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET /api/v1/instance/settings", authed(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"id": "5d0e7c1a-0000-0000-0000-00000000000f", "requireMfa": "everyone",
			"hiddenBuiltInRoles": []string{}, "usersWithoutMfa": 0, "hiddenRoleAssignments": map[string]int{},
		})
	}))
	mux.HandleFunc("POST /api/v1/users/", authed(func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/api/v1/users/")
		id, action, ok := strings.Cut(rest, ":")
		if !ok {
			http.NotFound(w, r)
			return
		}
		u := find(id)
		if u == nil {
			fail(w, http.StatusNotFound, "user_not_found")
			return
		}
		var body struct {
			SendMail bool `json:"sendMail"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		switch action {
		case "resend-invite":
			c.resendSendMail = &body.SendMail
			writeJSON(w, http.StatusOK, map[string]any{"link": "/invite/hki_new-" + u.id, "linkExpiresAt": "2026-09-13T12:00:00.000Z", "mailSent": false})
		case "reset-password":
			c.resetPwSendMail = &body.SendMail
			writeJSON(w, http.StatusOK, map[string]any{"link": "/reset/hkr_new-" + u.id, "linkExpiresAt": "2026-09-13T12:00:00.000Z", "mailSent": false})
		case "reset-mfa":
			c.resetMFAHit = true
			u.totp, u.passkeys = false, 0
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &list, c
}

func TestUsersCommands(t *testing.T) {
	srv, _, calls := usersServer(t)
	isolate(t)
	if err := config.Save(config.Config{Server: srv.URL, Token: "tok-1"}); err != nil {
		t.Fatal(err)
	}

	// invite: the grant and group are echoed back as typed ("developer"
	// included), the request carries the group id and the normalized role,
	// and the link is printed once with the no-mail lead sentence.
	out, err := run(t, "", "users", "invite", "dana@example.com", "--group", "platform", "--grant", "billing-service=developer")
	if err != nil {
		t.Fatalf("invite: %v\n%s", err, out)
	}
	for _, want := range []string{"invited dana@example.com as member", "groups", "platform", "projects", "billing-service (developer)",
		"No mail transport is configured", "expires 2026-09-12", srv.URL + "/invite/hki_", "will not be shown again", "hk users resend-invite dana@example.com"} {
		if !strings.Contains(out, want) {
			t.Fatalf("invite output lacks %q:\n%s", want, out)
		}
	}
	if calls.invite["sendMail"] != true {
		t.Fatalf("invite request sendMail: %v", calls.invite)
	}
	if groups, _ := calls.invite["groups"].([]any); len(groups) != 1 || groups[0] != "g-platform" {
		t.Fatalf("invite request groups: %v", calls.invite["groups"])
	}
	projects, _ := calls.invite["projects"].([]any)
	if len(projects) != 1 {
		t.Fatalf("invite request projects: %v", calls.invite["projects"])
	}
	pg, _ := projects[0].(map[string]any)
	if pg["project"] != "billing-service" {
		t.Fatalf("invite request project: %v", pg)
	}
	if roles, _ := pg["roles"].([]any); len(roles) != 1 || roles[0] != "member" {
		t.Fatalf("invite request roles not normalized: %v", pg["roles"])
	}
	if _, err := run(t, "", "users", "invite", "dana@example.com"); err == nil || !strings.Contains(err.Error(), "email_taken") {
		t.Fatalf("duplicate invite: %v", err)
	}

	// resend-invite: a fresh link, and --no-mail sends sendMail: false.
	out, err = run(t, "", "users", "resend-invite", "dana@example.com", "--no-mail")
	if err != nil || !strings.Contains(out, "hki_new-") {
		t.Fatalf("resend-invite: %v\n%s", err, out)
	}
	if calls.resendSendMail == nil || *calls.resendSendMail {
		t.Fatalf("resend-invite --no-mail sendMail: %v", calls.resendSendMail)
	}
	out, err = run(t, "", "users", "invite", "homeassistant@example.com", "--role", "admin", "--no-mail", "-o", "json")
	if err != nil {
		t.Fatalf("invite json: %v\n%s", err, out)
	}
	if calls.invite["sendMail"] != false {
		t.Fatalf("--no-mail did not send sendMail: false: %v", calls.invite)
	}
	var invited map[string]any
	if err := json.Unmarshal([]byte(out), &invited); err != nil || invited["link"] == nil {
		t.Fatalf("invite json body: %v %q", err, out)
	}

	// list shows both existing users and the two just invited.
	out, err = run(t, "", "users")
	if err != nil || !columnsInOrder(out, "NAME", "EMAIL", "ROLE", "STATUS", "2-STEP", "LAST LOGIN") ||
		!columnsInOrder(out, "Erik Steinke", "erik@example.com", "admin", "active", "app") ||
		!strings.Contains(out, "dana") || !strings.Contains(out, "invited") {
		t.Fatalf("list: %v\n%s", err, out)
	}
	out, err = run(t, "", "users", "list", "--role", "admin", "-o", "json")
	if err != nil {
		t.Fatalf("list filtered: %v\n%s", err, out)
	}
	var filtered map[string][]map[string]any
	if err := json.Unmarshal(envelopeRows(t, out, "users"), &filtered); err != nil || len(filtered["users"]) != 2 { // erik + the admin invite
		t.Fatalf("list --role admin: %v %q", err, out)
	}

	// show, by email and by id.
	out, err = run(t, "", "users", "show", "dana@example.com")
	if err != nil || !strings.Contains(out, "email") || !strings.Contains(out, "dana@example.com") || !strings.Contains(out, "platform") {
		t.Fatalf("show: %v\n%s", err, out)
	}
	out, err = run(t, "", "users", "show", "00000000-0000-0000-0000-000000000001")
	if err != nil || !strings.Contains(out, "Erik Steinke") {
		t.Fatalf("show by id: %v\n%s", err, out)
	}
	if _, err := run(t, "", "users", "show", "nobody@example.com"); err == nil || !strings.Contains(err.Error(), "no user with email or id") {
		t.Fatalf("show unknown: %v", err)
	}

	// update sends only the changed field; nothing to change is refused.
	out, err = run(t, "", "users", "update", "dana@example.com", "--role", "admin")
	if err != nil || !strings.Contains(out, "updated") {
		t.Fatalf("update: %v\n%s", err, out)
	}
	if calls.patch["instanceRole"] != "admin" || calls.patch["firstName"] != nil {
		t.Fatalf("update request: %v", calls.patch)
	}
	if _, err := run(t, "", "users", "update", "dana@example.com"); err == nil || !strings.Contains(err.Error(), "--role") {
		t.Fatalf("update with nothing to change: %v", err)
	}

	// disable and enable send status, and disable asks first.
	if _, err := run(t, "", "users", "disable", "sam@example.com"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("disable without confirmation: %v", err)
	}
	out, err = run(t, "", "users", "disable", "sam@example.com", "--yes")
	if err != nil || !strings.Contains(out, "disabled sam@example.com") || calls.patch["status"] != "disabled" {
		t.Fatalf("disable: %v\n%s\n%v", err, out, calls.patch)
	}
	out, err = run(t, "", "users", "enable", "sam@example.com")
	if err != nil || !strings.Contains(out, "enabled sam@example.com") || calls.patch["status"] != "active" {
		t.Fatalf("enable: %v\n%s", err, out)
	}

	// reset-password: needs confirmation, sends sendMail, then prints a
	// fresh link.
	out, err = run(t, "", "users", "reset-password", "sam@example.com", "--yes")
	if err != nil || !strings.Contains(out, "password reset link") || !strings.Contains(out, "hkr_new-") {
		t.Fatalf("reset-password: %v\n%s", err, out)
	}
	if calls.resetPwSendMail == nil || !*calls.resetPwSendMail {
		t.Fatalf("reset-password sendMail: %v", calls.resetPwSendMail)
	}

	// reset-mfa: two-line warning, then the outcome depends on whether the
	// instance requires it (the fixture's require-mfa is "everyone").
	out, err = run(t, "", "users", "reset-mfa", "erik@example.com", "--yes")
	if err != nil || !calls.resetMFAHit || !strings.Contains(out, "required on this instance") || !strings.Contains(out, "Erik") {
		t.Fatalf("reset-mfa: %v\n%s", err, out)
	}

	// remove-photo.
	out, err = run(t, "", "users", "remove-photo", "sam@example.com")
	if err != nil || !strings.Contains(out, "removed sam@example.com's photo") {
		t.Fatalf("remove-photo: %v\n%s", err, out)
	}

	// rm: always explains itself first, needs --confirm matching the email
	// exactly, and never a bare -y.
	out, err = run(t, "", "users", "rm", "sam@example.com")
	if err == nil || !strings.Contains(err.Error(), "--confirm") || !strings.Contains(out, "anonymises the account") || !strings.Contains(out, "hk users disable sam@example.com") {
		t.Fatalf("rm without confirm: %v\n%s", err, out)
	}
	if _, err := run(t, "", "users", "rm", "sam@example.com", "--confirm", "wrong@example.com"); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("rm with wrong confirm: %v", err)
	}
	out, err = run(t, "", "users", "rm", "sam@example.com", "--confirm", "sam@example.com")
	if err != nil || !strings.Contains(out, "deleted sam@example.com") || calls.deleteConfirm != "sam@example.com" {
		t.Fatalf("rm: %v\n%s", err, out)
	}
}
