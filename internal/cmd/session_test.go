package cmd

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-cli/internal/api"
)

// A stored session the server no longer accepts is reported as an expired
// session with the way back, not as a bare 401.
func TestRejectedSessionIsExplained(t *testing.T) {
	srv, calls := fakeServer(t)
	isolate(t)
	loginAs(t, srv.URL, "stale")

	_, err := run(t, "", "whoami")
	if err == nil || !strings.Contains(err.Error(), "run hk login") || strings.Contains(err.Error(), "server returned") {
		t.Fatalf("stored session: %v", err)
	}
	var apiErr *api.Error
	if !errors.As(err, &apiErr) || apiErr.Status != 401 {
		t.Fatalf("the server's error is no longer reachable: %v", err)
	}

	t.Setenv("HEARTHKEY_TOKEN", "also-stale")
	if _, err := run(t, "", "whoami"); err == nil || !strings.Contains(err.Error(), "HEARTHKEY_TOKEN was rejected") {
		t.Fatalf("env token: %v", err)
	}

	// A wrong password on login is a different 401 and keeps its own message.
	t.Setenv("HEARTHKEY_TOKEN", "")
	if _, err := run(t, "", "login", "--email", "admin@example.com", "--password", "wrong"); err == nil || strings.Contains(err.Error(), "run hk login") {
		t.Fatalf("wrong password: %v", err)
	}
	if strings.Contains(strings.Join(*calls, ","), "logout") {
		t.Fatal("something logged out")
	}
}

// Logout with a machine identity in the environment has nothing to revoke
// and must not log in just to do so.
func TestLogoutLeavesEnvironmentCredentialsAlone(t *testing.T) {
	srv, calls := fakeServer(t)
	isolate(t)
	loginAs(t, srv.URL, "tok-1")

	t.Setenv("HEARTHKEY_CLIENT_ID", "cid")
	t.Setenv("HEARTHKEY_CLIENT_SECRET", "csec")
	out, err := run(t, "", "logout")
	if err != nil || !strings.Contains(out, "HEARTHKEY_CLIENT_ID") {
		t.Fatalf("identity logout: %v %q", err, out)
	}
	if len(*calls) != 0 {
		t.Fatalf("server was called: %v", *calls)
	}
	if storedToken(t, srv.URL) != "tok-1" {
		t.Fatal("the stored session was touched")
	}
	t.Setenv("HEARTHKEY_CLIENT_ID", "")
	t.Setenv("HEARTHKEY_CLIENT_SECRET", "")

	// With HEARTHKEY_TOKEN set, the stored session is what gets revoked and
	// the variable is pointed out.
	t.Setenv("HEARTHKEY_TOKEN", "other")
	out, err = run(t, "", "logout")
	if err != nil || !strings.Contains(out, "logged out of") || !strings.Contains(out, "HEARTHKEY_TOKEN is still set") {
		t.Fatalf("env token logout: %v %q", err, out)
	}
	if strings.Join(*calls, ",") != "logout" || storedToken(t, srv.URL) != "" {
		t.Fatalf("calls %v stored %q", *calls, storedToken(t, srv.URL))
	}
}

// A working directory that cannot be read is reported, and the command
// still runs against the user config.
func TestUnreadableWorkingDirectoryIsReported(t *testing.T) {
	isolate(t)
	gone := t.TempDir()
	t.Chdir(gone)
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "", "config", "show")
	if err != nil || !strings.Contains(out, "cannot read the working directory") || !strings.Contains(out, ".hearthkey.json") {
		t.Fatalf("config show: %v\n%s", err, out)
	}
}
