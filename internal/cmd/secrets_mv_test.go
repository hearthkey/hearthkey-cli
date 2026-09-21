package cmd

import (
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-cli/internal/config"
)

func TestSecretsMv(t *testing.T) {
	srv, st := secretsServer(t)
	isolate(t)
	st.put(at("prod", "/jellyfin", "API_KEY"), "secret-value")
	if err := config.Save(config.Config{Server: srv.URL, Token: "tok-1", Project: "homelab", Environment: "prod"}); err != nil {
		t.Fatal(err)
	}

	// Same folder, different key: refused before any request is sent, with
	// the reason and the way to actually do it.
	out, err := run(t, "", "secrets", "mv", "jellyfin/API_KEY", "jellyfin/APIKEY")
	if err == nil || !strings.Contains(err.Error(), "delete and set") ||
		!strings.Contains(err.Error(), "hk secrets rm /jellyfin/API_KEY") || !strings.Contains(err.Error(), "hk secrets set /jellyfin/APIKEY") {
		t.Fatalf("rename via mv: %v %q", err, out)
	}
	if _, ok := st.values[at("prod", "/jellyfin", "API_KEY")]; !ok {
		t.Fatal("refused rename moved the secret anyway")
	}

	// A different folder but a different key too: still refused, since
	// secrets:move cannot rename a key either.
	if _, err := run(t, "", "secrets", "mv", "jellyfin/API_KEY", "shared/APIKEY"); err == nil || !strings.Contains(err.Error(), "delete and set") {
		t.Fatalf("rename across folders: %v", err)
	}

	// The same address both ways: nothing to move.
	if _, err := run(t, "", "secrets", "mv", "jellyfin/API_KEY", "jellyfin/API_KEY"); err == nil || !strings.Contains(err.Error(), "already in") {
		t.Fatalf("no-op mv: %v", err)
	}

	// A different folder, same key: calls secrets:move and the secret
	// answers at its new address, not its old one.
	out, err = run(t, "", "secrets", "mv", "jellyfin/API_KEY", "shared/API_KEY")
	if err != nil || !strings.Contains(out, "moved /jellyfin/API_KEY to /shared/API_KEY in homelab:prod") {
		t.Fatalf("mv: %v %q", err, out)
	}
	if _, ok := st.values[at("prod", "/jellyfin", "API_KEY")]; ok {
		t.Fatal("still at the old address")
	}
	if got := st.values[at("prod", "/shared", "API_KEY")]; len(got) != 1 || got[0] != "secret-value" {
		t.Fatalf("value at new address = %v", got)
	}
	out, err = run(t, "", "secrets", "get", "shared/API_KEY")
	if err != nil || out != "secret-value" {
		t.Fatalf("get at new address: %v %q", err, out)
	}

	// Nothing there to move.
	if _, err := run(t, "", "secrets", "mv", "jellyfin/API_KEY", "shared/API_KEY"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("mv missing: %v", err)
	}

	// The destination already has that key: the server's secret_exists
	// refusal gets the usual hint, naming the fix and the alternative.
	st.put(at("prod", "/jellyfin", "PORT"), "8080")
	st.put(at("prod", "/shared", "PORT"), "9090")
	if _, err := run(t, "", "secrets", "mv", "jellyfin/PORT", "shared/PORT"); err == nil ||
		!strings.Contains(err.Error(), "already has a secret with that key") ||
		!strings.Contains(err.Error(), "hk secrets rm /shared/PORT") {
		t.Fatalf("mv onto an existing key: %v", err)
	}
	if got := st.values[at("prod", "/jellyfin", "PORT")]; len(got) != 1 || got[0] != "8080" {
		t.Fatalf("refused move touched the source: %v", got)
	}
	if got := st.values[at("prod", "/shared", "PORT")]; len(got) != 1 || got[0] != "9090" {
		t.Fatalf("refused move touched the destination: %v", got)
	}

	// -o json.
	st.put(at("prod", "/jellyfin", "TZ"), "UTC")
	out, err = run(t, "", "secrets", "mv", "jellyfin/TZ", "shared/TZ", "-o", "json")
	if err != nil || !strings.Contains(out, `"path": "/jellyfin"`) || !strings.Contains(out, `"key": "TZ"`) ||
		!strings.Contains(out, `"toPath": "/shared"`) || !strings.Contains(out, `"moved": 1`) {
		t.Fatalf("mv json: %v %q", err, out)
	}
}
