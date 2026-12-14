package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-cli/internal/config"
)

// loginState decides what the fake server's login asks for and records what
// it was sent.
type loginState struct {
	// methods is what the mfaRequired answer offers; empty means the login
	// finishes on the password alone.
	methods []string
	// enrollment makes the login answer mfaEnrollmentRequired instead.
	enrollment bool
	// remaining is what a recovery-code login reports is left afterwards.
	remaining int
	calls     []string
}

// mfaLoginServer serves POST /auth/login and the two second-step routes a
// scripted login can use.
func mfaLoginServer(t *testing.T) (*httptest.Server, *loginState) {
	t.Helper()
	st := &loginState{remaining: 7}
	mux := http.NewServeMux()
	writeJSON := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	fail := func(w http.ResponseWriter, status int, code string) {
		writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": code}})
	}
	session := func() map[string]any {
		return map[string]any{
			"token": "tok-1", "expiresAt": "2026-10-01T00:00:00.000Z",
			"user": map[string]string{"id": "u1", "email": "erik@example.com", "firstName": "Erik", "lastName": "Steinke"},
		}
	}
	mux.HandleFunc("POST /api/v1/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		st.calls = append(st.calls, "login "+body["email"]+" "+body["password"])
		if body["password"] != "password1" {
			fail(w, http.StatusUnauthorized, "invalid_credentials")
			return
		}
		switch {
		case st.enrollment:
			writeJSON(w, http.StatusOK, map[string]any{
				"mfaEnrollmentRequired": true, "mfaToken": "hkm_enroll", "methods": []string{"passkey", "totp"}, "expiresIn": 300,
			})
		case len(st.methods) > 0:
			writeJSON(w, http.StatusOK, map[string]any{
				"mfaRequired": true, "mfaToken": "hkm_abc", "methods": st.methods, "expiresIn": 300,
			})
		default:
			writeJSON(w, http.StatusOK, session())
		}
	})
	mux.HandleFunc("POST /api/v1/auth/mfa/totp", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		st.calls = append(st.calls, "mfa/totp "+body["mfaToken"]+" "+body["code"])
		if body["code"] != "492031" {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": map[string]any{
				"code": "mfa_code_invalid", "message": "mfa_code_invalid", "params": map[string]any{"attemptsLeft": 3},
			}})
			return
		}
		writeJSON(w, http.StatusOK, session())
	})
	mux.HandleFunc("POST /api/v1/auth/mfa/recovery", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		st.calls = append(st.calls, "mfa/recovery "+body["mfaToken"]+" "+body["code"])
		if body["code"] != "f7k2-m9qx-c4vd-8rtp" {
			fail(w, http.StatusUnauthorized, "recovery_code_invalid")
			return
		}
		res := session()
		res["recoveryCodesRemaining"] = st.remaining
		writeJSON(w, http.StatusOK, res)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, st
}

func loginArgs(srv *httptest.Server, extra ...string) []string {
	return append([]string{"login", "--server", srv.URL, "--email", "erik@example.com", "--password-stdin"}, extra...)
}

// An account with no second step logs in on the password alone, as before.
func TestLoginWithoutMFA(t *testing.T) {
	srv, st := mfaLoginServer(t)
	isolate(t)

	out, err := run(t, "password1\n", loginArgs(srv)...)
	if err != nil || !strings.Contains(out, "logged in to "+srv.URL+" as erik@example.com") {
		t.Fatalf("login: %v\n%s", err, out)
	}
	if storedToken(t, srv.URL) != "tok-1" {
		t.Fatal("no token stored")
	}
	if strings.Join(st.calls, "|") != "login erik@example.com password1" {
		t.Fatalf("calls %v", st.calls)
	}
}

// --totp finishes the second step without a prompt, which is what a script
// or a CI job has.
func TestLoginWithTOTPFlag(t *testing.T) {
	srv, st := mfaLoginServer(t)
	isolate(t)
	st.methods = []string{"totp", "recovery"}

	out, err := run(t, "password1\n", loginArgs(srv, "--totp", "492 031")...)
	if err != nil || !strings.Contains(out, "logged in to") {
		t.Fatalf("login: %v\n%s", err, out)
	}
	// The space an app puts in the code is not part of it.
	if last := st.calls[len(st.calls)-1]; last != "mfa/totp hkm_abc 492031" {
		t.Fatalf("second step request %q", last)
	}
	if storedToken(t, srv.URL) != "tok-1" {
		t.Fatal("no token stored")
	}

	// A code the server rejects is the server's error, attempts and all.
	if _, err := run(t, "password1\n", loginArgs(srv, "--totp", "000000")...); err == nil || !strings.Contains(err.Error(), "mfa_code_invalid") {
		t.Fatalf("wrong code: %v", err)
	}
}

// On a terminal the code is typed at a prompt, and a recovery code is
// accepted there and nowhere else.
func TestLoginWithTOTPPrompt(t *testing.T) {
	srv, st := mfaLoginServer(t)
	isolate(t)
	st.methods = []string{"totp", "recovery"}
	ft := &fakeTerminal{codes: []string{"492031"}}
	useTerminal(t, ft)

	out, err := run(t, "password1\n", loginArgs(srv)...)
	if err != nil || !strings.Contains(out, "logged in to") {
		t.Fatalf("login: %v\n%s", err, out)
	}
	if len(ft.titles) != 1 || ft.titles[0] != "Code from your authenticator app (or a recovery code)" {
		t.Fatalf("prompt %v", ft.titles)
	}
	if last := st.calls[len(st.calls)-1]; last != "mfa/totp hkm_abc 492031" {
		t.Fatalf("second step request %q", last)
	}
}

func TestLoginWithRecoveryCodePrompt(t *testing.T) {
	srv, st := mfaLoginServer(t)
	isolate(t)
	st.methods = []string{"totp", "recovery"}
	useTerminal(t, &fakeTerminal{codes: []string{"f7k2-m9qx-c4vd-8rtp"}})

	out, err := run(t, "password1\n", loginArgs(srv)...)
	if err != nil || !strings.Contains(out, "logged in to") {
		t.Fatalf("login: %v\n%s", err, out)
	}
	if last := st.calls[len(st.calls)-1]; last != "mfa/recovery hkm_abc f7k2-m9qx-c4vd-8rtp" {
		t.Fatalf("second step request %q", last)
	}
	if !strings.Contains(out, "That recovery code is spent; 7 left") {
		t.Fatalf("no count of what is left:\n%s", out)
	}

	// The same code as a flag is refused before anything is sent: a
	// recovery code never goes into shell history.
	st.calls = nil
	_, err = run(t, "password1\n", loginArgs(srv, "--totp", "f7k2-m9qx-c4vd-8rtp")...)
	if err == nil || !strings.Contains(err.Error(), "mfa_code_invalid") {
		t.Fatalf("recovery code as a flag: %v", err)
	}
	if last := st.calls[len(st.calls)-1]; !strings.HasPrefix(last, "mfa/totp ") {
		t.Fatalf("a recovery code went to the recovery route from a flag: %q", last)
	}
}

// Off a terminal, with no --totp, the CLI fails with mfa_required and the
// two hints (browser login, machine identities) rather than hanging on a prompt it cannot show.
func TestLoginMFARequiredWithoutTerminal(t *testing.T) {
	srv, st := mfaLoginServer(t)
	isolate(t)
	st.methods = []string{"totp", "recovery"}

	_, err := run(t, "password1\n", loginArgs(srv)...)
	if err == nil {
		t.Fatal("scripted login with no code succeeded")
	}
	for _, want := range []string{
		"mfa_required: this account needs a second step to sign in",
		"Run `hk login` and approve it from your browser, or pass --totp CODE",
		"use a machine identity (hk login --client-id, or HEARTHKEY_CLIENT_ID and HEARTHKEY_CLIENT_SECRET)",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error lacks %q: %v", want, err)
		}
	}
	if storedToken(t, srv.URL) != "" {
		t.Fatal("a token was stored for an unfinished login")
	}
	if len(st.calls) != 1 {
		t.Fatalf("calls %v", st.calls)
	}
}

// An account that signs in with a passkey cannot use the scripted form at
// all: the ceremony needs a browser.
func TestLoginPasskeyOnlyAccount(t *testing.T) {
	srv, st := mfaLoginServer(t)
	isolate(t)
	st.methods = []string{"passkey"}
	useTerminal(t, &fakeTerminal{})

	_, err := run(t, "password1\n", loginArgs(srv)...)
	if err == nil || !strings.Contains(err.Error(), "signs in with a passkey") || !strings.Contains(err.Error(), "`hk login` with no flags") {
		t.Fatalf("passkey-only: %v", err)
	}
	// And --totp is refused rather than sent to a route that cannot use it.
	_, err = run(t, "password1\n", loginArgs(srv, "--totp", "492031")...)
	if err == nil || !strings.Contains(err.Error(), "no authenticator app") {
		t.Fatalf("passkey-only with --totp: %v", err)
	}
	for _, call := range st.calls {
		if strings.HasPrefix(call, "mfa/") {
			t.Fatalf("a second step was attempted: %v", st.calls)
		}
	}
}

// An account that has to set a second step up is sent to the browser, which
// is the only place that can do it.
func TestLoginEnrollmentRequired(t *testing.T) {
	srv, st := mfaLoginServer(t)
	isolate(t)
	st.enrollment = true
	useTerminal(t, &fakeTerminal{codes: []string{"492031"}})

	_, err := run(t, "password1\n", loginArgs(srv)...)
	if err == nil || !strings.Contains(err.Error(), "mfa_enrollment_required") || !strings.Contains(err.Error(), "Sign in through the browser once") {
		t.Fatalf("enrollment: %v", err)
	}
	if storedToken(t, srv.URL) != "" {
		t.Fatal("a token was stored for an unfinished login")
	}
}

// --totp belongs to the scripted form; the browser flow asks for the second
// step in the browser.
func TestLoginTOTPFlagNeedsEmail(t *testing.T) {
	srv, st := mfaLoginServer(t)
	isolate(t)
	if err := config.Save(config.Config{Server: srv.URL}); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "", "login", "--totp", "492031"); err == nil || !strings.Contains(err.Error(), "--totp goes with --email") {
		t.Fatalf("totp without email: %v", err)
	}
	if len(st.calls) != 0 {
		t.Fatalf("the server was called: %v", st.calls)
	}
}
