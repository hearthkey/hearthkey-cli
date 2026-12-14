package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/hearthkey/hearthkey-cli/internal/config"
)

// fakeServer answers the auth routes the way the real server does, with one
// admin whose token is "tok-1".
func fakeServer(t *testing.T) (*httptest.Server, *[]string) {
	t.Helper()
	var calls []string
	users := 0
	mux := http.NewServeMux()
	writeJSON := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	fail := func(w http.ResponseWriter, status int, code string) {
		writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": code}})
	}
	session := map[string]any{
		"token": "tok-1", "expiresAt": "2026-09-10T00:00:00.000Z",
		"user": map[string]string{"id": "u1", "email": "admin@example.com", "firstName": "Ada", "lastName": "Lovelace", "displayName": "Ada Lovelace"},
	}
	mux.HandleFunc("GET /api/v1/status", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"name": "hearthkey", "database": "ok", "setupRequired": users == 0})
	})
	mux.HandleFunc("POST /api/v1/setup", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		calls = append(calls, "setup "+body["email"]+" "+body["password"]+" "+body["firstName"]+" "+body["lastName"])
		if users > 0 {
			fail(w, http.StatusConflict, "setup_complete")
			return
		}
		users++
		writeJSON(w, http.StatusCreated, session)
	})
	mux.HandleFunc("POST /api/v1/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		calls = append(calls, "login "+body["email"]+" "+body["password"])
		if body["password"] != "password1" {
			fail(w, http.StatusUnauthorized, "invalid_credentials")
			return
		}
		writeJSON(w, http.StatusOK, session)
	})
	authed := func(next func(w http.ResponseWriter, r *http.Request)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer tok-1" {
				fail(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			next(w, r)
		}
	}
	mux.HandleFunc("POST /api/v1/auth/logout", authed(func(w http.ResponseWriter, _ *http.Request) {
		calls = append(calls, "logout")
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET /api/v1/auth/me", authed(func(w http.ResponseWriter, _ *http.Request) {
		calls = append(calls, "me")
		writeJSON(w, http.StatusOK, map[string]any{ //nolint:gosec // fixture, not a credential
			"type": "user", "id": "u1", "name": "Admin", "email": "admin@example.com",
			"instanceRole": "admin", "authMethods": []string{"pwd", "otp"},
			"tokenExpiresAt": "2026-09-10T00:00:00.000Z",
		})
	}))
	// Resolving the default project is not a call the tests count: it is
	// how every command finds its project, not something whoami asked for.
	mux.HandleFunc("GET /api/v1/projects", authed(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"projects":   []map[string]any{{"id": "p-homelab", "slug": "homelab", "name": "Homelab", "isMember": true}},
			"nextCursor": nil,
		})
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &calls
}

func run(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	root := New()
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetIn(strings.NewReader(stdin))
	root.SetArgs(append([]string{"--no-color"}, args...))
	err := root.Execute()
	return out.String(), err
}

// A server started with HEARTHKEY_REQUIRE_SETUP_TOKEN says so on its status,
// and init asks for the token before it sends a password nobody can use.
func TestInitWithSetupToken(t *testing.T) {
	const wanted = "hks_abcdef"
	isolate(t)

	var offered []string
	users := 0
	mux := http.NewServeMux()
	writeJSON := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("GET /api/v1/status", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"name": "hearthkey", "database": "ok",
			"setupRequired": users == 0, "setupTokenRequired": true,
		})
	})
	mux.HandleFunc("POST /api/v1/setup", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		offered = append(offered, body["setupToken"])
		if body["setupToken"] != wanted {
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"error": map[string]string{"code": "setup_token_invalid", "message": "the setup token is missing or incorrect"},
			})
			return
		}
		users++
		writeJSON(w, http.StatusCreated, map[string]any{
			"token": "tok-1", "expiresAt": "2026-09-10T00:00:00.000Z",
			"user": map[string]string{"id": "u1", "email": "admin@example.com", "firstName": "Ada", "lastName": "Lovelace"},
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	account := []string{"--server", srv.URL, "--email", "admin@example.com", "--password", "password1", "--first-name", "Ada", "--last-name", "Lovelace"}

	// Off a terminal there is nowhere to prompt, so say where the token comes
	// from rather than letting the server refuse what was already typed.
	_, err := run(t, "", append([]string{"init"}, account...)...)
	if err == nil || !strings.Contains(err.Error(), "setup token") || !strings.Contains(err.Error(), "-setup-token") {
		t.Fatalf("init with no token: %v", err)
	}
	if len(offered) != 0 {
		t.Fatalf("a password was sent without the token: %q", offered)
	}

	if _, err := run(t, "", append([]string{"init", "--setup-token", "hks_wrong"}, account...)...); err == nil || !strings.Contains(err.Error(), "setup_token_invalid") {
		t.Fatalf("init with the wrong token: %v", err)
	}

	t.Setenv("HEARTHKEY_SETUP_TOKEN", wanted)
	out, err := run(t, "", append([]string{"init"}, account...)...)
	if err != nil || !strings.Contains(out, "logged in as admin@example.com") {
		t.Fatalf("init with the token in the environment: %v\n%s", err, out)
	}
	if want := []string{"hks_wrong", wanted}; strings.Join(offered, "|") != strings.Join(want, "|") {
		t.Fatalf("tokens offered %q", offered)
	}
}

func TestSetupLoginWhoamiLogout(t *testing.T) {
	srv, calls := fakeServer(t)
	isolate(t)

	out, err := run(t, "", "init", "--server", srv.URL, "--email", "admin@example.com", "--password", "password1", "--first-name", "Ada", "--last-name", "Lovelace")
	if err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	if !strings.Contains(out, "logged in as admin@example.com") {
		t.Fatalf("init output %q", out)
	}
	cfg, err := config.Load()
	if err != nil || cfg.Token != "" || cfg.Server != srv.URL || storedToken(t, srv.URL) != "tok-1" {
		t.Fatalf("config after init: %+v %v token %q", cfg, err, storedToken(t, srv.URL))
	}
	p, _ := config.Path()
	if info, err := os.Stat(p); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("config mode %v %v", info.Mode(), err)
	}

	// Once an account exists, init stops before touching the server.
	if _, err := run(t, "", "init", "--email", "b@example.com", "--password", "password1", "--first-name", "B", "--last-name", "C"); err == nil || !strings.Contains(err.Error(), "already set up") {
		t.Fatalf("second init: %v", err)
	}

	// The server is remembered, so login needs no --server; password from stdin.
	out, err = run(t, "password1\n", "login", "--email", "admin@example.com", "--password-stdin")
	if err != nil {
		t.Fatalf("login: %v\n%s", err, out)
	}
	if !strings.Contains(out, "logged in to "+srv.URL+" as admin@example.com") {
		t.Fatalf("login output %q", out)
	}

	if _, err := run(t, "", "login", "--email", "admin@example.com", "--password", "nope"); err == nil || !strings.Contains(err.Error(), "invalid_credentials") {
		t.Fatalf("bad login: %v", err)
	}

	out, err = run(t, "", "whoami", "-o", "json")
	if err != nil {
		t.Fatalf("whoami: %v\n%s", err, out)
	}
	var me map[string]any
	if err := json.Unmarshal([]byte(out), &me); err != nil || me["email"] != "admin@example.com" || me["project"] != "homelab" {
		t.Fatalf("whoami output %q (%v)", out, err)
	}
	// whoami says what the session is allowed to do, how it signed in, and
	// which project and environment commands here would act in.
	out, err = run(t, "", "whoami")
	if err != nil || !strings.Contains(out, "Admin") || !strings.Contains(out, "admin@example.com") {
		t.Fatalf("whoami text: %v\n%s", err, out)
	}
	if !strings.Contains(out, "instance role") || !strings.Contains(out, "admin") ||
		!strings.Contains(out, "password, TOTP code") ||
		!strings.Contains(out, "homelab (from your only project)") || !strings.Contains(out, "not set") {
		t.Fatalf("whoami context:\n%s", out)
	}

	out, err = run(t, "", "logout")
	if err != nil || !strings.Contains(out, "logged out") {
		t.Fatalf("logout: %v\n%s", err, out)
	}
	if cfg, _ := config.Load(); storedToken(t, srv.URL) != "" || cfg.Server != srv.URL {
		t.Fatalf("config after logout: %+v", cfg)
	}
	if _, err := run(t, "", "whoami"); err == nil || !strings.Contains(err.Error(), "hk init") {
		t.Fatalf("whoami when logged out: %v", err)
	}
	if out, err := run(t, "", "logout"); err != nil || !strings.Contains(out, "not logged in") {
		t.Fatalf("logout twice: %v %q", err, out)
	}

	want := []string{
		"setup admin@example.com password1 Ada Lovelace",
		"login admin@example.com password1",
		"login admin@example.com nope",
		"me", "me", "logout",
	}
	if strings.Join(*calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls %q", *calls)
	}
}

// A machine identity's token is issued the same way a password login is
// (the server answers authMethods ["pwd"] for it), so whoami says "client
// credentials" instead of repeating that as "password" beside a client id.
func TestWhoamiAsMachineIdentity(t *testing.T) {
	mux := http.NewServeMux()
	writeJSON := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("POST /api/v1/auth/identity/login", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["clientId"] != "cid-1" || body["clientSecret"] != "csec-1" {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": map[string]string{"code": "invalid_credentials", "message": "invalid_credentials"}})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"accessToken": "tok-identity", "expiresIn": 3600, "accessTokenMaxTTL": 3600, "tokenType": "Bearer"})
	})
	mux.HandleFunc("GET /api/v1/auth/me", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok-identity" {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": map[string]string{"code": "unauthorized", "message": "unauthorized"}})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{ //nolint:gosec // a fixture, not a credential
			"type": "identity", "id": "i1", "name": "jellyfin", "clientId": "cid-1",
			"authMethods": []string{"pwd"}, "tokenExpiresAt": "2026-09-10T00:00:00.000Z",
		})
	})
	mux.HandleFunc("GET /api/v1/projects", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"projects": []map[string]any{}, "nextCursor": nil})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	isolate(t)
	t.Setenv("HEARTHKEY_SERVER", srv.URL)
	t.Setenv("HEARTHKEY_CLIENT_ID", "cid-1")
	t.Setenv("HEARTHKEY_CLIENT_SECRET", "csec-1")

	out, err := run(t, "", "whoami")
	if err != nil {
		t.Fatalf("whoami: %v\n%s", err, out)
	}
	if !strings.Contains(out, "client id") || !strings.Contains(out, "cid-1") {
		t.Fatalf("client id row:\n%s", out)
	}
	if !strings.Contains(out, "signed in with") || !strings.Contains(out, "client credentials") {
		t.Fatalf("signed in with row:\n%s", out)
	}
	if strings.Contains(out, "password") {
		t.Fatalf("the raw \"pwd\" auth method leaked through as password:\n%s", out)
	}
}

// A token left in the config file by an older release is moved into the
// credential store on first use, and a stale token still logs out locally.
func TestLogoutWithUnknownToken(t *testing.T) {
	srv, _ := fakeServer(t)
	isolate(t)
	if err := config.Save(config.Config{Server: srv.URL, Token: "stale"}); err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, "", "logout"); err != nil || !strings.Contains(out, "logged out") {
		t.Fatalf("logout: %v %q", err, out)
	}
	if cfg, _ := config.Load(); cfg.Token != "" || storedToken(t, srv.URL) != "" {
		t.Fatal("token kept")
	}
}

// Without a terminal, missing credentials are an error naming the flags
// rather than a hang.
func TestLoginWithoutTerminalNeedsFlags(t *testing.T) {
	srv, calls := fakeServer(t)
	isolate(t)
	_, err := run(t, "", "login", "--server", srv.URL, "--email", "admin@example.com")
	if err == nil || !strings.Contains(err.Error(), "--password-stdin") {
		t.Fatalf("err = %v", err)
	}
	if _, err := run(t, "x\n", "login", "--server", srv.URL, "--email", "a@b", "--password", "x", "--password-stdin"); err == nil || !strings.Contains(err.Error(), "not both") {
		t.Fatalf("both flags: %v", err)
	}
	if len(*calls) != 0 {
		t.Fatalf("server was called: %v", *calls)
	}
}

// Without a keyring the token goes to ~/.hearthkey/credentials and the user
// is told, until they choose the file backend explicitly.
// The first login makes its server the default. A login to another server
// that only --server or HEARTHKEY_SERVER named leaves that default alone and
// says so on standard error, with the command that changes it; a login to
// the server commands already use says nothing.
func TestLoginToAnotherServerNamesTheDefault(t *testing.T) {
	first, _ := fakeServer(t)
	second, _ := fakeServer(t)
	isolate(t)
	login := func(args ...string) (stdout, stderr string) {
		t.Helper()
		args = append(args, "--email", "admin@example.com", "--password", "password1")
		stdout, stderr, err := runSplit(t, append([]string{"login"}, args...)...)
		if err != nil {
			t.Fatalf("login %v: %v\n%s", args, err, stderr)
		}
		return stdout, stderr
	}

	if _, stderr := login("--server", first.URL); strings.Contains(stderr, "Note:") {
		t.Fatalf("first login hinted:\n%s", stderr)
	}
	stdout, stderr := login("--server", second.URL)
	if !strings.Contains(stdout, "logged in to "+second.URL) ||
		!strings.Contains(stderr, "commands without --server still go to "+first.URL) ||
		!strings.Contains(stderr, "hk config set server "+second.URL) {
		t.Fatalf("login to a second server:\nstdout %s\nstderr %s", stdout, stderr)
	}
	if cfg, _ := config.Load(); cfg.Server != first.URL || storedToken(t, second.URL) != "tok-1" {
		t.Fatalf("default %q, second server's token %q", cfg.Server, storedToken(t, second.URL))
	}

	// -o json keeps standard output to the document.
	stdout, stderr = login("-o", "json", "--server", second.URL)
	var user map[string]any
	if err := json.Unmarshal([]byte(stdout), &user); err != nil || !strings.Contains(stderr, "Note:") {
		t.Fatalf("json login: %v\nstdout %s\nstderr %s", err, stdout, stderr)
	}

	t.Setenv("HEARTHKEY_SERVER", second.URL)
	if _, stderr = login(); !strings.Contains(stderr, "without --server or HEARTHKEY_SERVER still go to "+first.URL) {
		t.Fatalf("login through HEARTHKEY_SERVER:\n%s", stderr)
	}
	t.Setenv("HEARTHKEY_SERVER", "")

	if _, stderr = login("--server", first.URL); strings.Contains(stderr, "Note:") {
		t.Fatalf("login to the default hinted:\n%s", stderr)
	}

	// A .hearthkey.json here decides what commands here use.
	if err := writeFile(".hearthkey.json", `{"server": "`+first.URL+`"}`); err != nil {
		t.Fatal(err)
	}
	if _, stderr = login("--server", second.URL); !strings.Contains(stderr, "commands in this directory without --server still go to "+first.URL) ||
		!strings.Contains(stderr, "hk config set server "+second.URL+" --local") {
		t.Fatalf("login with a local file:\n%s", stderr)
	}
}

func TestFileFallbackWarnsUntilAccepted(t *testing.T) {
	srv, _ := fakeServer(t)
	isolate(t)
	keyring.MockInitWithError(errors.New("no keyring daemon"))

	out, err := run(t, "password1\n", "login", "--server", srv.URL, "--email", "admin@example.com", "--password-stdin")
	if err != nil {
		t.Fatalf("login: %v\n%s", err, out)
	}
	credFile := filepath.Join(os.Getenv("HOME"), ".hearthkey", "credentials")
	if !strings.Contains(out, "Warning:") || !strings.Contains(out, credFile) || !strings.Contains(out, "hk config set credentials file") {
		t.Fatalf("no fallback warning:\n%s", out)
	}
	if storedToken(t, srv.URL) != "tok-1" {
		t.Fatal("token not stored in the file")
	}
	out, err = run(t, "", "config", "show")
	if err != nil || !strings.Contains(out, "session      set") {
		t.Fatalf("config show: %v\n%s", err, out)
	}

	if _, err := run(t, "", "config", "set", "credentials", "file"); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "password1\n", "login", "--email", "admin@example.com", "--password-stdin")
	if err != nil || strings.Contains(out, "Warning:") {
		t.Fatalf("still warning after choosing file: %v\n%s", err, out)
	}
	if _, err := run(t, "", "config", "set", "credentials", "vault"); err == nil {
		t.Fatal("bad backend accepted")
	}
}

// HEARTHKEY_TOKEN wins over the store and is never written anywhere.
func TestTokenFromEnvironment(t *testing.T) {
	srv, calls := fakeServer(t)
	isolate(t)
	t.Setenv("HEARTHKEY_TOKEN", "tok-1")
	out, err := run(t, "", "whoami", "--server", srv.URL, "-o", "json")
	if err != nil || !strings.Contains(out, "admin@example.com") {
		t.Fatalf("whoami: %v\n%s", err, out)
	}
	if storedToken(t, srv.URL) != "" {
		t.Fatal("environment token was stored")
	}
	if len(*calls) != 1 || (*calls)[0] != "me" {
		t.Fatalf("calls %v", *calls)
	}
}
