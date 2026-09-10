package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hearthkey/hearthkey-cli/internal/config"
)

// syncBuffer is a bytes.Buffer safe to read while the command writes to it.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// cliLoginServer fakes the browser-login endpoints. decide controls what the
// poll route answers after the first pending response.
func cliLoginServer(t *testing.T, decide string) (*httptest.Server, *[]string) {
	t.Helper()
	var calls []string
	var mu sync.Mutex
	record := func(s string) {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, s)
	}
	polls := 0
	mux := http.NewServeMux()
	writeJSON := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("GET /api/v1/status", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"name": "hearthkey", "database": "ok", "setupRequired": true})
	})
	mux.HandleFunc("POST /api/v1/auth/cli", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		record("start " + body["label"])
		writeJSON(w, http.StatusCreated, map[string]any{"id": "req-1", "secret": "sec-1", "expiresAt": time.Now().Add(time.Minute), "pollInterval": 1})
	})
	mux.HandleFunc("POST /api/v1/auth/cli/req-1/poll", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["secret"] != "sec-1" {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": map[string]string{"code": "not_found", "message": "no"}})
			return
		}
		polls++
		record("poll")
		if polls == 1 || decide == "pending" {
			writeJSON(w, http.StatusOK, map[string]string{"status": "pending"})
			return
		}
		switch decide {
		case "approved":
			writeJSON(w, http.StatusOK, map[string]any{"status": "approved", "token": "tok-poll", "expiresAt": time.Now().Add(time.Hour),
				"user": map[string]string{"id": "u1", "email": "admin@example.com", "displayName": "Admin"}})
		default:
			writeJSON(w, http.StatusOK, map[string]string{"status": decide})
		}
	})
	mux.HandleFunc("GET /api/v1/auth/me", func(w http.ResponseWriter, r *http.Request) {
		record("me " + strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if r.Header.Get("Authorization") != "Bearer tok-cb" {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": map[string]string{"code": "unauthorized", "message": "no"}})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"type": "user", "id": "u1", "name": "Admin", "email": "admin@example.com", "tokenExpiresAt": time.Now().Add(time.Hour)})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &calls
}

// startLogin runs "hk login" in the background and returns the callback port
// once the link has been printed.
func startLogin(t *testing.T, srv *httptest.Server, command ...string) (port string, done <-chan error, out *syncBuffer) {
	t.Helper()
	t.Setenv("HEARTHKEY_CONFIG", t.TempDir()+"/config.json")
	t.Setenv("HEARTHKEY_SERVER", "")
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	out = &syncBuffer{}
	root := New()
	root.SetOut(out)
	root.SetErr(out)
	root.SetIn(strings.NewReader(""))
	if len(command) == 0 {
		command = []string{"login"}
	}
	root.SetArgs(append(command, "--server", srv.URL, "--no-browser", "--no-color"))
	errCh := make(chan error, 1)
	go func() { errCh <- root.Execute() }()

	re := regexp.MustCompile(`cli-login\?id=req-1&port=(\d+)`)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if m := re.FindStringSubmatch(out.String()); m != nil {
			return m[1], errCh, out
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("link never printed:\n%s", out.String())
	return "", nil, nil
}

func TestBrowserLoginViaCallback(t *testing.T) {
	srv, calls := cliLoginServer(t, "pending")
	port, done, out := startLogin(t, srv)
	base := "http://127.0.0.1:" + port

	// Preflight from the web origin is answered with CORS headers.
	req, _ := http.NewRequest(http.MethodOptions, base+"/callback", nil)
	req.Header.Set("Origin", srv.URL)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusNoContent || res.Header.Get("Access-Control-Allow-Origin") != srv.URL {
		t.Fatalf("preflight: %d %v", res.StatusCode, res.Header)
	}

	post := func(body string) int {
		res, err := http.Post(base+"/callback", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res.StatusCode
	}
	// Wrong id and a token the server rejects are both ignored.
	if code := post(`{"id":"other","token":"tok-cb"}`); code != http.StatusBadRequest {
		t.Fatalf("wrong id: %d", code)
	}
	if code := post(`{"id":"req-1","token":"tok-bogus"}`); code != http.StatusNoContent {
		t.Fatalf("bogus token accepted at HTTP level: %d", code)
	}
	select {
	case err := <-done:
		t.Fatalf("login finished on a bogus token: %v\n%s", err, out.String())
	case <-time.After(200 * time.Millisecond):
	}
	if code := post(`{"id":"req-1","token":"tok-cb"}`); code != http.StatusNoContent {
		t.Fatalf("callback: %d", code)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("login: %v\n%s", err, out.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("login did not finish:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "logged in to "+srv.URL+" as admin@example.com") {
		t.Fatalf("output:\n%s", out.String())
	}
	cfg, _ := config.Load()
	if cfg.Token != "tok-cb" || cfg.Server != srv.URL {
		t.Fatalf("config %+v", cfg)
	}
	joined := strings.Join(*calls, "|")
	if !strings.Contains(joined, "me tok-bogus") || !strings.Contains(joined, "me tok-cb") || !strings.HasPrefix(joined, "start ") {
		t.Fatalf("calls %q", joined)
	}
}

func TestBrowserLoginViaPolling(t *testing.T) {
	srv, _ := cliLoginServer(t, "approved")
	_, done, out := startLogin(t, srv)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("login: %v\n%s", err, out.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("login did not finish:\n%s", out.String())
	}
	if cfg, _ := config.Load(); cfg.Token != "tok-poll" {
		t.Fatalf("config %+v", cfg)
	}
	if !strings.Contains(out.String(), "as admin@example.com") {
		t.Fatalf("output:\n%s", out.String())
	}
}

// init uses the same flow with its own headline; the UI shows the setup form.
func TestInitViaBrowser(t *testing.T) {
	srv, _ := cliLoginServer(t, "approved")
	_, done, out := startLogin(t, srv, "init")
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("init: %v\n%s", err, out.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("init did not finish:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "no admin account yet") || !strings.Contains(out.String(), "set up "+srv.URL) {
		t.Fatalf("output:\n%s", out.String())
	}
}

func TestBrowserLoginDenied(t *testing.T) {
	srv, _ := cliLoginServer(t, "denied")
	_, done, out := startLogin(t, srv)
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "denied") {
			t.Fatalf("err = %v\n%s", err, out.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("login did not finish:\n%s", out.String())
	}
	if cfg, _ := config.Load(); cfg.Token != "" {
		t.Fatalf("token stored after denial: %+v", cfg)
	}
}
