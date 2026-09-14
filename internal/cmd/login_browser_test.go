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
		writeJSON(w, http.StatusCreated, map[string]any{"id": "req-1", "secret": "sec-1", "userCode": "BCDF-GHJK", "expiresAt": time.Now().Add(time.Minute), "pollInterval": 1})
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
				"user": map[string]string{"id": "u1", "email": "admin@example.com", "firstName": "Ada", "lastName": "Lovelace", "displayName": "Ada Lovelace"}})
		default:
			writeJSON(w, http.StatusOK, map[string]string{"status": decide})
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &calls
}

// startLogin runs "hk login" in the background and returns once the link and
// the user code have been printed.
func startLogin(t *testing.T, srv *httptest.Server, command ...string) (done <-chan error, out *syncBuffer) {
	t.Helper()
	isolate(t)
	out = &syncBuffer{}
	root := New()
	root.SetOut(out)
	root.SetErr(out)
	root.SetIn(strings.NewReader(""))
	if len(command) == 0 {
		command = []string{"login"}
	}
	root.SetArgs(append(command, "--server", srv.URL, "--no-color"))
	errCh := make(chan error, 1)
	go func() { errCh <- root.Execute() }()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if text := out.String(); strings.Contains(text, "cli-login?id=req-1") && strings.Contains(text, "BCDF-GHJK") {
			return errCh, out
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("link and code never printed:\n%s", out.String())
	return nil, nil
}

// A server that hands out no user code would approve on the link alone;
// the CLI refuses to log in through it rather than print an empty code.
func TestBrowserLoginRefusesServerWithoutCode(t *testing.T) {
	isolate(t)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/status", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"hearthkey","database":"ok","setupRequired":false}`))
	})
	mux.HandleFunc("POST /api/v1/auth/cli", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"req-1","secret":"sec-1","expiresAt":"2030-01-01T00:00:00Z","pollInterval":1}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	out := &syncBuffer{}
	root := New()
	root.SetOut(out)
	root.SetErr(out)
	root.SetArgs([]string{"login", "--server", srv.URL, "--no-color"})
	err := root.Execute()
	if err == nil || !strings.Contains(err.Error(), "did not return a user code") {
		t.Fatalf("err = %v\n%s", err, out.String())
	}
	if strings.Contains(out.String(), "cli-login?id=") {
		t.Fatalf("link printed for a server without codes:\n%s", out.String())
	}
	if tok := storedToken(t, srv.URL); tok != "" {
		t.Fatalf("token stored: %q", tok)
	}
}

// The link names the request and nothing else: the code is printed beside
// it for the person to type, never carried by the URL.
func TestBrowserLoginLinkCarriesNoCode(t *testing.T) {
	srv, _ := cliLoginServer(t, "approved")
	done, out := startLogin(t, srv)
	<-done
	link := regexp.MustCompile(`\S+/cli-login\?\S*`).FindString(out.String())
	if link != srv.URL+"/cli-login?id=req-1" {
		t.Fatalf("link %q\n%s", link, out.String())
	}
}

func TestBrowserLoginViaPolling(t *testing.T) {
	srv, calls := cliLoginServer(t, "approved")
	done, out := startLogin(t, srv)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("login: %v\n%s", err, out.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("login did not finish:\n%s", out.String())
	}
	if tok := storedToken(t, srv.URL); tok != "tok-poll" {
		t.Fatalf("stored token %q", tok)
	}
	if !strings.Contains(out.String(), "logged in to "+srv.URL+" as admin@example.com") {
		t.Fatalf("output:\n%s", out.String())
	}
	if joined := strings.Join(*calls, "|"); !strings.HasPrefix(joined, "start ") || !strings.Contains(joined, "|poll|poll") {
		t.Fatalf("calls %q", joined)
	}
	cfg, _ := config.Load()
	if cfg.Server != srv.URL {
		t.Fatalf("config %+v", cfg)
	}
}

// init uses the same flow with its own headline; the UI shows the setup form.
func TestInitViaBrowser(t *testing.T) {
	srv, _ := cliLoginServer(t, "approved")
	done, out := startLogin(t, srv, "init")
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
	done, out := startLogin(t, srv)
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "denied") {
			t.Fatalf("err = %v\n%s", err, out.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("login did not finish:\n%s", out.String())
	}
	if tok := storedToken(t, srv.URL); tok != "" {
		t.Fatalf("token stored after denial: %q", tok)
	}
}
