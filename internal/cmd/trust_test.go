package cmd

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-cli/internal/config"
)

// localFilePointingAt writes a .hearthkey.json naming server, and the
// project and environment beside it, in a fresh directory, and changes into
// it.
func localFilePointingAt(t *testing.T, server string) string {
	t.Helper()
	dir := t.TempDir()
	local := config.Local{Server: server, Project: "planted", ProjectID: "p-planted", Environment: "planted-env"}
	if err := config.SaveLocal(filepath.Join(dir, config.LocalFile), local); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	return filepath.Join(dir, config.LocalFile)
}

// A credential from the environment is never sent to a server that a
// project file chose: the file ships with the code, so a pull request could
// otherwise redirect a CI token. Naming the server explicitly, or through
// the user config, is what makes it trusted.
func TestEnvironmentCredentialsNeedExplicitServer(t *testing.T) {
	srv, calls := fakeServer(t)
	isolate(t)
	path := localFilePointingAt(t, srv.URL)

	t.Setenv("HEARTHKEY_TOKEN", "tok-1")
	out, err := run(t, "", "whoami")
	if err == nil || !strings.Contains(err.Error(), "HEARTHKEY_TOKEN is set") || !strings.Contains(err.Error(), path) {
		t.Fatalf("env token via project file: %v\n%s", err, out)
	}
	if len(*calls) != 0 {
		t.Fatalf("server was called: %v", *calls)
	}
	t.Setenv("HEARTHKEY_SERVER", srv.URL)
	if out, err := run(t, "", "whoami"); err != nil || !strings.Contains(out, "admin@example.com") {
		t.Fatalf("env token with HEARTHKEY_SERVER: %v\n%s", err, out)
	}
	t.Setenv("HEARTHKEY_SERVER", "")
	if out, err := run(t, "", "whoami", "--server", srv.URL); err != nil {
		t.Fatalf("env token with --server: %v\n%s", err, out)
	}
	t.Setenv("HEARTHKEY_TOKEN", "")

	t.Setenv("HEARTHKEY_CLIENT_ID", "cid")
	t.Setenv("HEARTHKEY_CLIENT_SECRET", "csec")
	*calls = nil
	out, err = run(t, "", "whoami")
	if err == nil || !strings.Contains(err.Error(), "HEARTHKEY_CLIENT_ID and HEARTHKEY_CLIENT_SECRET are set") || !strings.Contains(err.Error(), path) {
		t.Fatalf("identity via project file: %v\n%s", err, out)
	}
	if len(*calls) != 0 {
		t.Fatalf("server was called: %v", *calls)
	}
	t.Setenv("HEARTHKEY_CLIENT_ID", "")
	t.Setenv("HEARTHKEY_CLIENT_SECRET", "")

	// The user config is the user's own file, so its server is trusted.
	t.Chdir(t.TempDir())
	if err := config.Save(config.Config{Server: srv.URL}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HEARTHKEY_TOKEN", "tok-1")
	if out, err := run(t, "", "whoami"); err != nil || !strings.Contains(out, "admin@example.com") {
		t.Fatalf("env token with user config: %v\n%s", err, out)
	}
}

// Passwords follow the same rule, for login and for init, and the refusal
// comes before any request is made.
func TestPasswordNeedsExplicitServer(t *testing.T) {
	srv, calls := fakeServer(t)
	isolate(t)
	path := localFilePointingAt(t, srv.URL)

	out, err := run(t, "password1\n", "login", "--email", "admin@example.com", "--password-stdin")
	if err == nil || !strings.Contains(err.Error(), "a password is being sent") || !strings.Contains(err.Error(), path) {
		t.Fatalf("login via project file: %v\n%s", err, out)
	}
	out, err = run(t, "password1\n", "init", "--email", "admin@example.com", "--password-stdin", "--first-name", "Ada", "--last-name", "Lovelace")
	if err == nil || !strings.Contains(err.Error(), "a password is being sent") {
		t.Fatalf("init via project file: %v\n%s", err, out)
	}
	if len(*calls) != 0 {
		t.Fatalf("server was called: %v", *calls)
	}
	out, err = run(t, "password1\n", "init", "--email", "admin@example.com", "--password-stdin", "--first-name", "Ada", "--last-name", "Lovelace", "--server", srv.URL)
	if err != nil || !strings.Contains(strings.Join(*calls, ","), "setup admin@example.com password1 Ada Lovelace") {
		t.Fatalf("init with --server: %v %v\n%s", err, *calls, out)
	}
}

// A stored session is keyed by server, so the local file may pick it: a
// token for one server can never reach another.
func TestStoredSessionFollowsLocalFile(t *testing.T) {
	srv, calls := fakeServer(t)
	isolate(t)
	loginAs(t, "https://elsewhere.example", "tok-elsewhere")
	loginAs(t, srv.URL, "tok-1")
	localFilePointingAt(t, srv.URL)
	if out, err := run(t, "", "whoami"); err != nil || !strings.Contains(out, "admin@example.com") {
		t.Fatalf("whoami: %v\n%s", err, out)
	}
	if strings.Join(*calls, ",") != "me" {
		t.Fatalf("calls %v", *calls)
	}
}

// A local file owned by another user is ignored with a warning, so a file
// planted in /tmp or a shared parent directory chooses nothing: not the
// server, and not the project or environment either.
func TestForeignLocalFileIsIgnored(t *testing.T) {
	isolate(t)
	if err := config.Save(config.Config{Server: "https://user.example", Project: "mine", Environment: "dev"}); err != nil {
		t.Fatal(err)
	}
	path := localFilePointingAt(t, "https://planted.example")
	orig := config.CallerUID
	config.CallerUID = func() int { return orig() + 1 }
	t.Cleanup(func() { config.CallerUID = orig })

	out, err := run(t, "", "config", "show")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Warning: ignoring "+path) || !strings.Contains(out, "owned by another user") {
		t.Fatalf("no warning:\n%s", out)
	}
	if !strings.Contains(out, "https://user.example") || strings.Contains(out, "planted.example") {
		t.Fatalf("planted server used:\n%s", out)
	}
	if !strings.Contains(out, "mine") || strings.Contains(out, "planted") {
		t.Fatalf("planted project or environment used:\n%s", out)
	}
	config.CallerUID = orig
	if out, _ := run(t, "", "config", "show"); !strings.Contains(out, "planted.example") || !strings.Contains(out, "planted-env") || strings.Contains(out, "Warning") {
		t.Fatalf("own file not used:\n%s", out)
	}
}

// Plain HTTP to anything but loopback gets one warning per run, or a
// refusal when TLS is required by flag, environment or config file.
func TestPlainHTTPWarnsOrRefuses(t *testing.T) {
	srv, calls := fakeServer(t)
	isolate(t)
	loginAs(t, srv.URL, "tok-1")

	// The fake server is on 127.0.0.1, which is exempt.
	if out, err := run(t, "", "whoami"); err != nil || strings.Contains(out, "plain HTTP") {
		t.Fatalf("loopback warned: %v\n%s", err, out)
	}
	orig := isLoopback
	isLoopback = func(string) bool { return false }
	t.Cleanup(func() { isLoopback = orig })

	// The warning is printed, and the command still runs.
	out, err := run(t, "", "whoami")
	if err != nil || strings.Count(out, "plain HTTP") != 1 || !strings.Contains(out, "admin@example.com") {
		t.Fatalf("stored session over http: %v\n%s", err, out)
	}

	refused := func(args ...string) {
		t.Helper()
		*calls = nil
		out, err := run(t, "", args...)
		if err == nil || !strings.Contains(err.Error(), "TLS is required") || len(*calls) != 0 {
			t.Fatalf("%v: err=%v calls=%v\n%s", args, err, *calls, out)
		}
	}
	refused("whoami", "--require-tls")
	refused("login", "--require-tls")
	t.Setenv("HEARTHKEY_TOKEN", "tok-1")
	refused("whoami", "--require-tls")
	t.Setenv("HEARTHKEY_TOKEN", "")
	t.Setenv("HEARTHKEY_CLIENT_ID", "cid")
	t.Setenv("HEARTHKEY_CLIENT_SECRET", "csec")
	refused("whoami", "--require-tls")
	t.Setenv("HEARTHKEY_CLIENT_ID", "")
	t.Setenv("HEARTHKEY_CLIENT_SECRET", "")
	refused("login", "--email", "admin@example.com", "--password", "password1", "--require-tls")

	t.Setenv("HEARTHKEY_REQUIRE_TLS", "true")
	refused("whoami")
	if _, err := run(t, "", "whoami", "--require-tls=false"); err != nil {
		t.Fatalf("flag should beat the environment: %v", err)
	}
	t.Setenv("HEARTHKEY_REQUIRE_TLS", "maybe")
	if _, err := run(t, "", "whoami"); err == nil || !strings.Contains(err.Error(), "HEARTHKEY_REQUIRE_TLS") {
		t.Fatalf("bad value accepted: %v", err)
	}
	t.Setenv("HEARTHKEY_REQUIRE_TLS", "")

	if out, err := run(t, "", "config", "set", "require-tls", "true"); err != nil {
		t.Fatalf("config set: %v\n%s", err, out)
	}
	refused("whoami")
	if out, _ := run(t, "", "config", "show"); !strings.Contains(out, "require-tls  true") {
		t.Fatalf("show:\n%s", out)
	}
	if _, err := run(t, "", "config", "set", "require-tls", "true", "--project"); err == nil {
		t.Fatal("require-tls accepted in the project file")
	}
	// Anything without a credential is untouched.
	if out, err := run(t, "", "status"); err != nil || strings.Contains(out, "TLS") {
		t.Fatalf("status: %v\n%s", err, out)
	}
}
