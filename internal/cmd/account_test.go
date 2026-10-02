package cmd

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/config"
)

// accountState is the fake server's account and sessions, mutated by
// requests so tests can assert on what actually happened.
type accountState struct {
	firstName, lastName, displayName string
	email, locale, instanceRole      string
	photoURL                         string
	totp                             bool
	passkeys                         int
	password                         string
	pendingEmail                     *struct{ email, expiresAt string }
	mailNotConfigured                bool
	sessions                         []map[string]any

	// stepUpNeeded makes the next protected write answer step_up_required
	// until stepUp is satisfied through POST /auth/step-up.
	stepUpNeeded, steppedUp bool

	// Two-step verification, on the /account/mfa and passkey routes.
	totpConfirmedAt        string
	totpLastUsedAt         any
	passkeyList            []map[string]any
	recoveryCodesRemaining int
	requiredByPolicy       bool
	passkeysAvailable      bool
	// webURL is where GET /status says the web UI is served, when that is
	// not the API's own origin.
	webURL string
	// mfaRequiredByPolicy makes removing the last second step a conflict.
	mfaRequiredByPolicy bool

	lastPatchBody        map[string]any
	lastPhotoContentType string
	lastPhotoBody        []byte
	// calls is every request the MFA and passkey routes saw, in order.
	calls []string
}

// totpSecret and otpauthURI are what the fake server issues for an
// authenticator app; the URI is a fixed sample.
const (
	totpSecret = "JBSWY3DPEHPK3PXP6QTM2ZLA7RNCVX4E"                                                       //nolint:gosec // fixture
	otpauthURI = "otpauth://totp/Hearthkey:erik%40example.com?secret=" + totpSecret + "&issuer=Hearthkey" //nolint:gosec // fixture
)

// sampleRecoveryCodes are ten fixed sample codes.
var sampleRecoveryCodes = []string{
	"f7k2-m9qx-c4vd-8rtp", "h3wn-5zbe-q8yj-2kac",
	"9dpv-x6mt-r2gf-7shl", "b4ce-n8ku-w5za-3jqy",
	"t6rj-2fhx-k9pm-4vwd", "m8ya-7gqs-e3nb-5tzc",
	"q2lx-9vdk-h6wf-8cmr", "z5tb-4jen-p7ug-2ayk",
	"w9gs-3kfa-y4xc-6dhn", "c7mq-8rpz-j2vt-5bwe",
}

// setPasskeys puts a list of passkeys on the account, keeping the count the
// user record carries in step with it.
func (st *accountState) setPasskeys(passkeys ...map[string]any) {
	st.passkeyList = passkeys
	st.passkeys = len(passkeys)
}

// mfaJSON is GET /account/mfa.
func (st *accountState) mfaJSON() map[string]any {
	var totp any
	if st.totp {
		totp = map[string]any{"confirmedAt": st.totpConfirmedAt, "lastUsedAt": st.totpLastUsedAt}
	}
	list := st.passkeyList
	if list == nil {
		list = []map[string]any{}
	}
	return map[string]any{
		"enabled": st.totp || len(list) > 0, "requiredByPolicy": st.requiredByPolicy,
		"passkeysAvailable": st.passkeysAvailable, "totp": totp, "passkeys": list,
		"recoveryCodesRemaining": st.recoveryCodesRemaining,
	}
}

func (st *accountState) name() string {
	if st.displayName != "" {
		return st.displayName
	}
	return st.firstName + " " + st.lastName
}

func (st *accountState) accountJSON() map[string]any {
	var photo, pending any
	if st.photoURL != "" {
		photo = st.photoURL
	}
	if st.pendingEmail != nil {
		pending = map[string]any{"email": st.pendingEmail.email, "expiresAt": st.pendingEmail.expiresAt}
	}
	var locale any
	if st.locale != "" {
		locale = st.locale
	}
	return map[string]any{ //nolint:gosec // fixture field names, not credentials
		"user": map[string]any{
			"id": "u1", "email": st.email, "firstName": st.firstName, "lastName": st.lastName,
			"displayName": st.displayName, "name": st.name(), "photoUrl": photo,
			"status": "active", "instanceRole": st.instanceRole, "canCreateProjects": st.instanceRole == "admin",
			"mfa":    map[string]any{"totp": st.totp, "passkeys": st.passkeys},
			"groups": []any{}, "inviteExpiresAt": nil, "lastLoginAt": nil,
			"createdAt": "2026-01-01T00:00:00.000Z", "updatedAt": "2026-01-01T00:00:00.000Z",
		},
		"locale": locale, "pendingEmail": pending,
		"passwordChangedAt": "2026-01-01T00:00:00.000Z",
		"groups":            []map[string]any{{"id": "g1", "slug": "ops", "name": "Ops"}},
		"projects": []map[string]any{
			{"id": "p1", "slug": "homelab", "name": "Homelab", "viaGroups": []string{}, "roles": []map[string]any{
				{"role": "admin", "temporaryAccessEndTime": nil},
			}},
			{"id": "p2", "slug": "platform", "name": "Platform", "viaGroups": []string{}, "roles": []map[string]any{
				{"role": "developer", "temporaryAccessEndTime": "2030-01-01T18:00:00.000Z"},
			}},
		},
	}
}

func stepUpChallenge() map[string]any {
	return map[string]any{"error": map[string]any{
		"code": "step_up_required", "message": "step up first",
		"params": map[string]any{"methods": []string{"passkey", "password"}, "totpRequired": true},
	}}
}

// accountServer is a small in-memory account API on the account, photo,
// email and session routes, plus PUT /auth/password, the two-step
// verification routes and the step-up route.
func accountServer(t *testing.T) (*httptest.Server, *accountState) {
	t.Helper()
	st := &accountState{
		firstName: "Erik", lastName: "Steinke", email: "erik@example.com", locale: "en",
		instanceRole: "admin", password: "password1",
		totpConfirmedAt: "2026-09-12T10:00:00.000Z", recoveryCodesRemaining: 8, passkeysAvailable: true,
		sessions: []map[string]any{
			{"id": "a41c9e2f-0000-0000-0000-000000000001", "kind": "cli", "label": "erik@thinkpad", "userAgent": "",
				"createdFrom": "10.0.0.23", "authMethods": []string{"passkey"}, "current": true,
				"createdAt": "2026-09-01T00:00:00.000Z", "lastUsedAt": "2026-09-20T11:59:00.000Z", "expiresAt": "2026-10-01T00:00:00.000Z"},
			{"id": "7be0215d-0000-0000-0000-000000000002", "kind": "browser", "label": "", "userAgent": "Firefox on Linux",
				"createdFrom": "10.0.0.23", "authMethods": []string{"pwd", "otp"}, "current": false,
				"createdAt": "2026-09-01T00:00:00.000Z", "lastUsedAt": "2026-09-19T00:00:00.000Z", "expiresAt": "2026-10-01T00:00:00.000Z"},
		},
	}
	mux := http.NewServeMux()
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
	// protected guards a route behind a step_up_required challenge until
	// POST /auth/step-up has satisfied it.
	protected := func(h http.HandlerFunc) http.HandlerFunc {
		return authed(func(w http.ResponseWriter, r *http.Request) {
			if st.stepUpNeeded && !st.steppedUp {
				writeJSON(w, http.StatusForbidden, stepUpChallenge())
				return
			}
			h(w, r)
		})
	}

	mux.HandleFunc("GET /api/v1/account", authed(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, st.accountJSON())
	}))
	mux.HandleFunc("PATCH /api/v1/account", authed(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		st.lastPatchBody = body
		if v, ok := body["firstName"].(string); ok {
			st.firstName = v
		}
		if v, ok := body["lastName"].(string); ok {
			st.lastName = v
		}
		if v, ok := body["displayName"].(string); ok {
			st.displayName = v
		}
		if v, ok := body["locale"].(string); ok {
			st.locale = v
		}
		writeJSON(w, http.StatusOK, st.accountJSON())
	}))
	mux.HandleFunc("PUT /api/v1/account/photo", authed(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		st.lastPhotoContentType = r.Header.Get("Content-Type")
		st.lastPhotoBody = data
		st.photoURL = "/api/v1/users/u1/photo?v=abcdef12"
		writeJSON(w, http.StatusOK, map[string]any{"photoUrl": st.photoURL})
	}))
	mux.HandleFunc("DELETE /api/v1/account/photo", authed(func(w http.ResponseWriter, _ *http.Request) {
		st.photoURL = ""
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("POST /api/v1/account/email", protected(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["currentPassword"] != st.password {
			fail(w, http.StatusUnauthorized, "current_password_incorrect")
			return
		}
		if st.mailNotConfigured {
			fail(w, http.StatusConflict, "mail_not_configured")
			return
		}
		st.pendingEmail = &struct{ email, expiresAt string }{body["newEmail"], "2026-09-21T12:00:00.000Z"}
		writeJSON(w, http.StatusAccepted, map[string]any{"pendingEmail": map[string]any{
			"email": st.pendingEmail.email, "expiresAt": st.pendingEmail.expiresAt,
		}})
	}))
	mux.HandleFunc("DELETE /api/v1/account/email", authed(func(w http.ResponseWriter, _ *http.Request) {
		st.pendingEmail = nil
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET /api/v1/account/sessions", authed(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"sessions": st.sessions})
	}))
	mux.HandleFunc("DELETE /api/v1/account/sessions/{id}", authed(func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		for i, s := range st.sessions {
			if s["id"] == id {
				st.sessions = append(st.sessions[:i], st.sessions[i+1:]...)
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		fail(w, http.StatusNotFound, "session_not_found")
	}))
	mux.HandleFunc("POST /api/v1/account/sessions:revoke-others", authed(func(w http.ResponseWriter, _ *http.Request) {
		revoked := 0
		var kept []map[string]any
		for _, s := range st.sessions {
			if s["current"] == true {
				kept = append(kept, s)
			} else {
				revoked++
			}
		}
		st.sessions = kept
		writeJSON(w, http.StatusOK, map[string]any{"revoked": revoked})
	}))
	mux.HandleFunc("PUT /api/v1/auth/password", protected(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["currentPassword"] != st.password {
			fail(w, http.StatusUnauthorized, "current_password_incorrect")
			return
		}
		st.password = body["newPassword"]
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET /api/v1/status", func(w http.ResponseWriter, _ *http.Request) {
		st.calls = append(st.calls, "GET /status")
		writeJSON(w, http.StatusOK, map[string]any{
			"name": "hearthkey", "database": "ok", "setupRequired": false,
			"webUrl": st.webURL, "passkeysAvailable": st.passkeysAvailable,
		})
	})
	mux.HandleFunc("GET /api/v1/account/mfa", authed(func(w http.ResponseWriter, _ *http.Request) {
		st.calls = append(st.calls, "GET /account/mfa")
		writeJSON(w, http.StatusOK, st.mfaJSON())
	}))
	mux.HandleFunc("POST /api/v1/account/mfa/totp", protected(func(w http.ResponseWriter, _ *http.Request) {
		st.calls = append(st.calls, "POST /account/mfa/totp")
		writeJSON(w, http.StatusOK, map[string]any{"secret": totpSecret, "otpauthUri": otpauthURI})
	}))
	mux.HandleFunc("POST /api/v1/account/mfa/totp:confirm", protected(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		st.calls = append(st.calls, "POST /account/mfa/totp:confirm "+body["code"])
		if body["code"] != "492031" {
			fail(w, http.StatusUnauthorized, "mfa_code_invalid")
			return
		}
		// The codes are issued with the account's first second step, and
		// only then.
		first := !st.totp && len(st.passkeyList) == 0
		st.totp = true
		var codes any
		if first {
			st.recoveryCodesRemaining = len(sampleRecoveryCodes)
			codes = sampleRecoveryCodes
		}
		writeJSON(w, http.StatusOK, map[string]any{"recoveryCodes": codes})
	}))
	mux.HandleFunc("DELETE /api/v1/account/mfa/totp", protected(func(w http.ResponseWriter, _ *http.Request) {
		st.calls = append(st.calls, "DELETE /account/mfa/totp")
		if st.mfaRequiredByPolicy && len(st.passkeyList) == 0 {
			fail(w, http.StatusConflict, "mfa_required_by_policy")
			return
		}
		st.totp = false
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("POST /api/v1/account/mfa/recovery-codes:regenerate", protected(func(w http.ResponseWriter, _ *http.Request) {
		st.calls = append(st.calls, "POST /account/mfa/recovery-codes:regenerate")
		st.recoveryCodesRemaining = len(sampleRecoveryCodes)
		writeJSON(w, http.StatusOK, map[string]any{"recoveryCodes": sampleRecoveryCodes})
	}))
	mux.HandleFunc("GET /api/v1/account/passkeys", authed(func(w http.ResponseWriter, _ *http.Request) {
		st.calls = append(st.calls, "GET /account/passkeys")
		list := st.passkeyList
		if list == nil {
			list = []map[string]any{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"passkeys": list})
	}))
	mux.HandleFunc("PATCH /api/v1/account/passkeys/{id}", protected(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		st.calls = append(st.calls, "PATCH /account/passkeys/"+r.PathValue("id")+" "+body["name"])
		for _, p := range st.passkeyList {
			if p["id"] == r.PathValue("id") {
				p["name"] = body["name"]
				writeJSON(w, http.StatusOK, p)
				return
			}
		}
		fail(w, http.StatusNotFound, "passkey_not_found")
	}))
	mux.HandleFunc("DELETE /api/v1/account/passkeys/{id}", protected(func(w http.ResponseWriter, r *http.Request) {
		st.calls = append(st.calls, "DELETE /account/passkeys/"+r.PathValue("id"))
		for i, p := range st.passkeyList {
			if p["id"] == r.PathValue("id") {
				st.setPasskeys(append(st.passkeyList[:i], st.passkeyList[i+1:]...)...)
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		fail(w, http.StatusNotFound, "passkey_not_found")
	}))
	mux.HandleFunc("POST /api/v1/auth/step-up", authed(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["password"] != st.password || body["code"] != "492931" {
			fail(w, http.StatusUnauthorized, "mfa_code_invalid")
			return
		}
		st.steppedUp = true
		writeJSON(w, http.StatusOK, map[string]any{"steppedUpUntil": "2026-09-20T12:10:00.000Z"})
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, st
}

func loginToAccountServer(t *testing.T, srv *httptest.Server) {
	t.Helper()
	if err := config.Save(config.Config{Server: srv.URL, Token: "tok-1"}); err != nil {
		t.Fatal(err)
	}
}

func TestAccountShow(t *testing.T) {
	srv, st := accountServer(t)
	isolate(t)
	loginToAccountServer(t, srv)

	out, err := run(t, "", "account", "show")
	if err != nil {
		t.Fatalf("show: %v\n%s", err, out)
	}
	for _, want := range []string{
		"Erik Steinke", "<erik@example.com>", "instance role", "admin", "language", "en",
		"photo", "not set", "2-step", "off", "groups", "ops", "projects",
		"homelab (admin)", "platform (developer, until",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("show output lacks %q:\n%s", want, out)
		}
	}

	// With a second step on, the row also carries how many recovery codes
	// are left, which costs the one extra call that number lives on.
	st.totp, st.passkeys, st.photoURL = true, 2, "/api/v1/users/u1/photo?v=1"
	st.calls = nil
	out, err = run(t, "", "account", "show")
	if err != nil || !strings.Contains(out, "on: authenticator app, 2 passkeys, 8 recovery codes left") ||
		!strings.Contains(out, "photo") || strings.Contains(out, "not set") {
		t.Fatalf("show with mfa and photo: %v\n%s", err, out)
	}
	if strings.Join(st.calls, "|") != "GET /account/mfa" {
		t.Fatalf("calls %v", st.calls)
	}

	// With no second step there are no codes to count, and no call to make.
	st.totp, st.passkeys, st.calls = false, 0, nil
	if out, err = run(t, "", "account", "show"); err != nil || !strings.Contains(out, "2-step") || strings.Contains(out, "recovery codes left") {
		t.Fatalf("show without mfa: %v\n%s", err, out)
	}
	if len(st.calls) != 0 {
		t.Fatalf("calls %v", st.calls)
	}
	st.totp, st.passkeys = true, 2

	out, err = run(t, "", "account", "show", "-o", "json")
	if err != nil {
		t.Fatalf("show json: %v\n%s", err, out)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	user, _ := got["user"].(map[string]any)
	if user["email"] != "erik@example.com" || user["name"] != "Erik Steinke" {
		t.Fatalf("show json: %v", got)
	}
}

func TestAccountUpdate(t *testing.T) {
	srv, st := accountServer(t)
	isolate(t)
	loginToAccountServer(t, srv)

	out, err := run(t, "", "account", "update", "--display-name", "E. Steinke")
	if err != nil || !strings.Contains(out, "updated E. Steinke") {
		t.Fatalf("update: %v\n%s", err, out)
	}
	if len(st.lastPatchBody) != 1 || st.lastPatchBody["displayName"] != "E. Steinke" {
		t.Fatalf("patch body should carry only the changed field: %v", st.lastPatchBody)
	}

	// An empty --display-name is a real value (clears it), not "not given".
	out, err = run(t, "", "account", "update", "--display-name", "")
	if err != nil || !strings.Contains(out, "updated Erik Steinke") {
		t.Fatalf("clear display name: %v\n%s", err, out)
	}
	if v, ok := st.lastPatchBody["displayName"]; !ok || v != "" {
		t.Fatalf("clearing should still send the field: %v", st.lastPatchBody)
	}

	out, err = run(t, "", "account", "update", "--first-name", "Erika", "--language", "de")
	if err != nil {
		t.Fatalf("update two fields: %v\n%s", err, out)
	}
	if len(st.lastPatchBody) != 2 || st.lastPatchBody["firstName"] != "Erika" || st.lastPatchBody["locale"] != "de" {
		t.Fatalf("patch body: %v", st.lastPatchBody)
	}
}

func TestAccountPassword(t *testing.T) {
	srv, st := accountServer(t)
	isolate(t)
	loginToAccountServer(t, srv)

	// Without --stdin and without a terminal, the command refuses rather
	// than hanging on a prompt it cannot show.
	if _, err := run(t, "", "account", "password"); err == nil || !strings.Contains(err.Error(), "--stdin") {
		t.Fatalf("no terminal: %v", err)
	}
	// There is no --password flag: a password can only arrive by prompt or
	// standard input, never as an argument a process listing could show.
	if _, err := run(t, "", "account", "password", "--password", "x"); err == nil || !strings.Contains(err.Error(), "unknown flag") {
		t.Fatalf("no --password flag: %v", err)
	}

	out, err := run(t, "password1\nnewpassword2\n", "account", "password", "--stdin")
	if err != nil || !strings.Contains(out, "changed your password") || !strings.Contains(out, "every other session was signed out") {
		t.Fatalf("change: %v\n%s", err, out)
	}
	if st.password != "newpassword2" {
		t.Fatalf("password not updated: %q", st.password)
	}

	// A wrong current password is refused, and never echoed back.
	out, err = run(t, "wrongpass\nsomethingelse\n", "account", "password", "--stdin")
	if err == nil || !strings.Contains(err.Error(), "current_password_incorrect") {
		t.Fatalf("wrong password: %v %q", err, out)
	}
	if strings.Contains(err.Error(), "wrongpass") || strings.Contains(err.Error(), "somethingelse") || strings.Contains(out, "wrongpass") {
		t.Fatalf("password leaked into output or error: %v %q", err, out)
	}

	// A mismatched confirmation is caught in the (interactive) form path,
	// covered by resolvePasswordChange directly since prompts need a
	// terminal; --stdin sends only two lines and has no confirmation step.

	// The step-up retry: the server asks once, the CLI answers through the
	// swappable prompt, and the original request is retried and succeeds.
	orig := stepUpPrompt
	t.Cleanup(func() { stepUpPrompt = orig })
	stepUpPrompt = func(apiErr *api.Error) (api.StepUpRequest, error) {
		if apiErr.Code != api.ErrStepUpRequired {
			t.Fatalf("unexpected code %q", apiErr.Code)
		}
		return api.StepUpRequest{Password: "newpassword2", Code: "492931"}, nil
	}
	st.stepUpNeeded = true
	out, err = run(t, "newpassword2\nnewpassword3\n", "account", "password", "--stdin")
	if err != nil || !strings.Contains(out, "changed your password") {
		t.Fatalf("step-up retry: %v\n%s", err, out)
	}
	if st.password != "newpassword3" {
		t.Fatalf("password after step-up: %q", st.password)
	}
}

func TestAccountEmail(t *testing.T) {
	srv, st := accountServer(t)
	isolate(t)
	loginToAccountServer(t, srv)

	out, err := run(t, "password1\n", "account", "email", "erik@newdomain.example", "--password-stdin")
	if err != nil {
		t.Fatalf("email: %v\n%s", err, out)
	}
	for _, want := range []string{
		"A confirmation link was sent to erik@newdomain.example",
		"Your email stays erik@example.com until you open it",
		"`hk account email --cancel` withdraws it",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("email output lacks %q:\n%s", want, out)
		}
	}
	if st.pendingEmail == nil || st.pendingEmail.email != "erik@newdomain.example" {
		t.Fatalf("pending email not recorded: %+v", st.pendingEmail)
	}

	out, err = run(t, "", "account", "email", "--cancel")
	if err != nil || !strings.Contains(out, "withdrew the pending email change") {
		t.Fatalf("cancel: %v\n%s", err, out)
	}
	if st.pendingEmail != nil {
		t.Fatal("pending email not cleared")
	}

	if _, err := run(t, "", "account", "email"); err == nil || !strings.Contains(err.Error(), "give the new email") {
		t.Fatalf("no address: %v", err)
	}
	if _, err := run(t, "", "account", "email", "x@example.com", "--cancel"); err == nil || !strings.Contains(err.Error(), "not both") {
		t.Fatalf("both: %v", err)
	}

	// No SMTP: the server refuses and the CLI adds why.
	st.mailNotConfigured = true
	_, err = run(t, "password1\n", "account", "email", "erik@again.example", "--password-stdin")
	if err == nil || !strings.Contains(err.Error(), "mail_not_configured") || !strings.Contains(err.Error(), "ask an administrator") {
		t.Fatalf("mail not configured: %v", err)
	}
	st.mailNotConfigured = false

	// Step-up retry, same as password.
	orig := stepUpPrompt
	t.Cleanup(func() { stepUpPrompt = orig })
	stepUpPrompt = func(*api.Error) (api.StepUpRequest, error) {
		return api.StepUpRequest{Password: "password1", Code: "492931"}, nil
	}
	st.stepUpNeeded = true
	out, err = run(t, "password1\n", "account", "email", "erik@stepup.example", "--password-stdin")
	if err != nil || !strings.Contains(out, "erik@stepup.example") {
		t.Fatalf("email step-up: %v\n%s", err, out)
	}
}

// pngBytes is a minimal, validly-sniffed PNG: just its signature, padded so
// it is not empty.
func pngBytes() []byte {
	sig := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	return append(sig, strings.Repeat("x", 32)...)
}

func TestAccountPhoto(t *testing.T) {
	srv, st := accountServer(t)
	isolate(t)
	loginToAccountServer(t, srv)
	tmp := t.TempDir() + "/avatar.png"
	if err := writeFile(tmp, string(pngBytes())); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, "", "account", "photo", "set", tmp)
	if err != nil || !strings.Contains(out, "photo updated") || !strings.Contains(out, srv.URL+"/api/v1/users/u1/photo") {
		t.Fatalf("set: %v\n%s", err, out)
	}
	if st.lastPhotoContentType != "image/png" {
		t.Fatalf("content type: %q", st.lastPhotoContentType)
	}
	if len(st.lastPhotoBody) != len(pngBytes()) {
		t.Fatalf("body size: %d", len(st.lastPhotoBody))
	}

	// "-" reads standard input.
	out, err = run(t, string(pngBytes()), "account", "photo", "set", "-")
	if err != nil || !strings.Contains(out, "photo updated") {
		t.Fatalf("set from stdin: %v\n%s", err, out)
	}

	// Oversized files are refused locally; the server is never asked.
	st.lastPhotoBody = nil
	big := strings.Repeat("a", maxPhotoSize+1)
	if _, err := run(t, big, "account", "photo", "set", "-"); err == nil || !strings.Contains(err.Error(), "larger than 5 MiB") {
		t.Fatalf("oversized: %v", err)
	}
	if st.lastPhotoBody != nil {
		t.Fatal("oversized upload reached the server")
	}

	out, err = run(t, "", "account", "photo", "rm")
	if err != nil || !strings.Contains(out, "removed your photo") {
		t.Fatalf("rm: %v\n%s", err, out)
	}
	if st.photoURL != "" {
		t.Fatal("photo not cleared")
	}
}

func TestAccountSessions(t *testing.T) {
	srv, st := accountServer(t)
	isolate(t)
	loginToAccountServer(t, srv)

	out, err := run(t, "", "account", "sessions")
	if err != nil {
		t.Fatalf("list: %v\n%s", err, out)
	}
	if !columnsInOrder(out, "ID", "KIND", "SIGNED IN WITH", "LABEL / BROWSER", "FROM", "LAST USED") {
		t.Fatalf("header:\n%s", out)
	}
	if !columnsInOrder(out, "* a41c9e2f", "cli", "passkey", "erik@thinkpad", "10.0.0.23") {
		t.Fatalf("current session row:\n%s", out)
	}
	if !columnsInOrder(out, "7be0215d", "browser", "password + authenticator app", "Firefox on Linux") {
		t.Fatalf("other session row:\n%s", out)
	}
	if !strings.Contains(out, "the session this command is using") {
		t.Fatalf("footnote missing:\n%s", out)
	}

	out, err = run(t, "", "account", "session", "list", "-o", "json")
	if err != nil {
		t.Fatalf("singular alias: %v\n%s", err, out)
	}
	var listed struct {
		Sessions []map[string]any `json:"sessions"`
	}
	if err := json.Unmarshal([]byte(out), &listed); err != nil || len(listed.Sessions) != 2 {
		t.Fatalf("singular alias json: %v %v", err, listed.Sessions)
	}

	out, err = run(t, "", "account", "sessions", "revoke", "7be0215d")
	if err != nil || !strings.Contains(out, "signed out session 7be0215d") {
		t.Fatalf("revoke by short id: %v\n%s", err, out)
	}
	if len(st.sessions) != 1 {
		t.Fatalf("session not removed: %v", st.sessions)
	}

	if _, err := run(t, "", "account", "sessions", "revoke", "ffffffff"); err == nil || !strings.Contains(err.Error(), "no session starts with") {
		t.Fatalf("unknown prefix: %v", err)
	}
	if _, err := run(t, "", "account", "sessions", "revoke"); err == nil || !strings.Contains(err.Error(), "give a SESSION_ID") {
		t.Fatalf("no id: %v", err)
	}
	if _, err := run(t, "", "account", "sessions", "revoke", "a41c9e2f", "--others"); err == nil || !strings.Contains(err.Error(), "not both") {
		t.Fatalf("both: %v", err)
	}

	// Adding a second session back so --others has something to revoke.
	st.sessions = append(st.sessions, map[string]any{
		"id": "19f3c0aa-0000-0000-0000-000000000003", "kind": "browser", "label": "", "userAgent": "Safari",
		"createdFrom": "10.0.0.41", "authMethods": []string{"pwd"}, "current": false,
		"createdAt": "2026-09-01T00:00:00.000Z", "lastUsedAt": "2026-09-19T00:00:00.000Z", "expiresAt": "2026-10-01T00:00:00.000Z",
	})
	if _, err := run(t, "", "account", "sessions", "revoke", "--others"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("others without confirmation: %v", err)
	}
	out, err = run(t, "", "account", "sessions", "revoke", "--others", "-y")
	if err != nil || !strings.Contains(out, "signed out "+strconv.Itoa(1)+" other session(s)") {
		t.Fatalf("others: %v\n%s", err, out)
	}
	if len(st.sessions) != 1 || st.sessions[0]["current"] != true {
		t.Fatalf("sessions after --others: %v", st.sessions)
	}
}
