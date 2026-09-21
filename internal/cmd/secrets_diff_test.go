package cmd

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-cli/internal/config"
)

func TestSecretsDiff(t *testing.T) {
	srv, st := secretsServer(t)
	isolate(t)
	// Same value in both: LOG_LEVEL. Different values in both, readable in
	// both: DATABASE_URL (diff must never print either of these). Missing
	// in one: FEATURE_FLAGS. Present in both but unreadable in one:
	// HIDDEN_KEY. Present in both but the caller cannot even describe it in
	// one: NOACCESS_KEY. Only reachable with -r: webhooks/WEBHOOK_SECRET.
	st.put(at("dev", "/api", "DATABASE_URL"), "url-dev-secret")
	st.put(at("prod", "/api", "DATABASE_URL"), "url-prod-secret")
	st.put(at("dev", "/api", "LOG_LEVEL"), "info")
	st.put(at("prod", "/api", "LOG_LEVEL"), "info")
	st.put(at("dev", "/api", "FEATURE_FLAGS"), "on")
	st.put(at("dev", "/api", "HIDDEN_KEY"), "h-dev")
	st.put(at("prod", "/api", "HIDDEN_KEY"), "h-prod")
	st.hidden[at("prod", "/api", "HIDDEN_KEY")] = true
	st.put(at("dev", "/api", "NOACCESS_KEY"), "n-dev")
	st.put(at("prod", "/api", "NOACCESS_KEY"), "n-prod")
	st.noAccess[at("prod", "/api", "NOACCESS_KEY")] = true
	st.put(at("dev", "/api/webhooks", "WEBHOOK_SECRET"), "whs")
	st.put(at("prod", "/api/webhooks", "WEBHOOK_SECRET"), "whs")
	if err := config.Save(config.Config{Server: srv.URL, Token: "tok-1", Project: "homelab"}); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, "", "secrets", "diff", "dev", "prod", "--path", "/api")
	if err != nil {
		t.Fatalf("diff: %v\n%s", err, out)
	}
	for _, value := range []string{"url-dev-secret", "url-prod-secret", "h-dev", "h-prod", "n-dev", "n-prod", "whs"} {
		if strings.Contains(out, value) {
			t.Fatalf("diff printed a value (%q):\n%s", value, out)
		}
	}
	if strings.Contains(out, "WEBHOOK_SECRET") {
		t.Fatalf("non-recursive diff reached a nested folder:\n%s", out)
	}
	if !columnsInOrder(out, "KEY", "dev", "prod") {
		t.Fatalf("header order:\n%s", out)
	}
	for _, row := range [][]string{
		{"DATABASE_URL", "set", "set", "values differ"},
		{"LOG_LEVEL", "set", "set", "same value"},
		{"FEATURE_FLAGS", "set", "-", "missing in prod"},
		{"HIDDEN_KEY", "set", "set", "present"},
		{"NOACCESS_KEY", "set", "no access", "no access in prod"},
	} {
		if !columnsInOrder(out, row...) {
			t.Fatalf("row %v not found in order:\n%s", row, out)
		}
	}

	// -r reaches the nested folder too.
	out, err = run(t, "", "secrets", "diff", "dev", "prod", "--path", "/api", "-r")
	if err != nil {
		t.Fatalf("diff -r: %v\n%s", err, out)
	}
	if !columnsInOrder(out, "WEBHOOK_SECRET", "set", "set", "same value") {
		t.Fatalf("recursive row:\n%s", out)
	}
	if strings.Contains(out, "whs") {
		t.Fatalf("diff -r printed a value:\n%s", out)
	}

	// -o json carries the same information and no value.
	out, err = run(t, "", "secrets", "diff", "dev", "prod", "--path", "/api", "-o", "json")
	if err != nil {
		t.Fatalf("diff json: %v\n%s", err, out)
	}
	var body struct {
		Path string `json:"path"`
		Keys []map[string]any
	}
	if err := json.Unmarshal([]byte(out), &body); err != nil {
		t.Fatalf("decode: %v\n%s", err, out)
	}
	found := map[string]map[string]any{}
	for _, k := range body.Keys {
		found[k["key"].(string)] = k
	}
	if r := found["DATABASE_URL"]; r == nil || r["dev"] != "set" || r["prod"] != "set" || r["status"] != "values differ" {
		t.Fatalf("json DATABASE_URL row: %v", r)
	}
	if r := found["NOACCESS_KEY"]; r == nil || r["prod"] != "no access" || r["status"] != "no access in prod" {
		t.Fatalf("json NOACCESS_KEY row: %v", r)
	}
	for _, value := range []string{"url-dev-secret", "url-prod-secret", "h-dev", "h-prod"} {
		if strings.Contains(out, value) {
			t.Fatalf("diff json printed a value (%q): %s", value, out)
		}
	}

	// An environment the project does not have is refused before any value
	// is fetched, and lists what it does have.
	if _, err := run(t, "", "secrets", "diff", "dev", "staging"); err == nil ||
		!strings.Contains(err.Error(), `"staging" is not an environment`) || !strings.Contains(err.Error(), "dev, prod") {
		t.Fatalf("unknown environment: %v", err)
	}

	// diff takes its two environments as arguments: an explicit --env (or
	// its -e short form), inherited from the secrets group, is an error
	// rather than silently ignored.
	if _, err := run(t, "", "secrets", "diff", "dev", "prod", "--path", "/api", "--env", "prod"); err == nil ||
		!strings.Contains(err.Error(), "diff takes its two environments as arguments") {
		t.Fatalf("explicit --env: %v", err)
	}
	if _, err := run(t, "", "secrets", "diff", "dev", "prod", "--path", "/api", "-e", "prod"); err == nil ||
		!strings.Contains(err.Error(), "diff takes its two environments as arguments") {
		t.Fatalf("explicit -e: %v", err)
	}

	// An environment named by HEARTHKEY_ENVIRONMENT or the user config,
	// rather than an explicit flag, must not trigger that error: diff never
	// looks at either, but the check must not either.
	t.Setenv("HEARTHKEY_ENVIRONMENT", "prod")
	if err := config.Save(config.Config{Server: srv.URL, Token: "tok-1", Project: "homelab", Environment: "prod"}); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "", "secrets", "diff", "dev", "prod", "--path", "/api")
	if err != nil {
		t.Fatalf("diff with HEARTHKEY_ENVIRONMENT and config environment set: %v\n%s", err, out)
	}
	if !columnsInOrder(out, "DATABASE_URL", "set", "set", "values differ") {
		t.Fatalf("diff with HEARTHKEY_ENVIRONMENT and config environment set:\n%s", out)
	}
}
