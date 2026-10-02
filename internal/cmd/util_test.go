package cmd

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/hearthkey/hearthkey-cli/internal/config"
	"github.com/hearthkey/hearthkey-cli/internal/creds"
)

func writeFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o600)
}

// isolate points every config and credential location at throwaway paths
// and swaps the system keyring for an in-memory mock.
func isolate(t *testing.T) {
	t.Helper()
	t.Setenv("HEARTHKEY_CONFIG", t.TempDir()+"/config.json")
	t.Setenv("HEARTHKEY_SERVER", "")
	t.Setenv("HEARTHKEY_TOKEN", "")
	t.Setenv("HEARTHKEY_PROJECT", "")
	t.Setenv("HEARTHKEY_ENVIRONMENT", "")
	t.Setenv("HOME", t.TempDir())
	t.Chdir(t.TempDir())
	keyring.MockInit()
}

// storedToken reads the token the CLI saved for server, from wherever it went.
func storedToken(t *testing.T, server string) string {
	t.Helper()
	st, err := creds.New(creds.Auto)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := st.Get(server)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

// loginAs stores a token for server and makes it the default server, the
// way a completed "hk login" leaves things.
func loginAs(t *testing.T, server, token string) {
	t.Helper()
	if err := config.Save(config.Config{Server: server}); err != nil {
		t.Fatal(err)
	}
	st, err := creds.New(creds.Auto)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Set(server, token); err != nil {
		t.Fatal(err)
	}
}

// bodyJSON is a decoded request field as compact JSON, keys in order.
func bodyJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
