package cmd

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-cli/internal/api"
)

// twoPasskeys are C06's sample rows: one bound to a device, one synced.
func twoPasskeys() []map[string]any {
	return []map[string]any{
		{"id": "c2a9f01b-0000-0000-0000-000000000001", "name": "ThinkPad", "synced": false,
			"createdAt": "2026-09-12T09:00:00.000Z", "lastUsedAt": nil},
		{"id": "81d4e7aa-0000-0000-0000-000000000002", "name": "iCloud Keychain", "synced": true,
			"createdAt": "2026-09-14T09:00:00.000Z", "lastUsedAt": "2026-09-20T09:00:00.000Z"},
	}
}

func TestAccountPasskeysList(t *testing.T) {
	srv, st := accountServer(t)
	isolate(t)
	loginToAccountServer(t, srv)
	st.setPasskeys(twoPasskeys()...)

	out, err := run(t, "", "account", "passkeys")
	if err != nil {
		t.Fatalf("list: %v\n%s", err, out)
	}
	if !columnsInOrder(out, "NAME", "ID", "KIND", "ADDED", "LAST USED") {
		t.Fatalf("header:\n%s", out)
	}
	if !columnsInOrder(out, "ThinkPad", "c2a9f01b", "this device only", "2026-09-12", "never") {
		t.Fatalf("device-bound row:\n%s", out)
	}
	if !columnsInOrder(out, "iCloud Keychain", "81d4e7aa", "synced", "2026-09-14") {
		t.Fatalf("synced row:\n%s", out)
	}

	out, err = run(t, "", "account", "passkey", "ls", "-o", "json")
	if err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	var got struct {
		Passkeys []map[string]any `json:"passkeys"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Passkeys) != 2 || got.Passkeys[0]["name"] != "ThinkPad" || got.Passkeys[1]["synced"] != true {
		t.Fatalf("json: %v", got.Passkeys)
	}

	// An account with none says so with an empty table, not an error.
	st.setPasskeys()
	if out, err = run(t, "", "account", "passkeys", "list"); err != nil || strings.Contains(out, "ThinkPad") {
		t.Fatalf("empty list: %v\n%s", err, out)
	}
}

func TestAccountPasskeysAdd(t *testing.T) {
	srv, st := accountServer(t)
	isolate(t)
	loginToAccountServer(t, srv)

	out, err := run(t, "", "account", "passkeys", "add")
	if err != nil {
		t.Fatalf("add: %v\n%s", err, out)
	}
	if !strings.Contains(out, srv.URL+"/account#security") || !strings.Contains(out, "cannot be done from a terminal") {
		t.Fatalf("add output:\n%s", out)
	}

	// The link follows the web UI wherever the server says it is served.
	st.webURL = "https://hearthkey.example/"
	out, err = run(t, "", "account", "passkeys", "add", "-o", "json")
	if err != nil {
		t.Fatalf("add json: %v\n%s", err, out)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got["url"] != "https://hearthkey.example/account#security" {
		t.Fatalf("json: %v", got)
	}

	// A server that cannot register passkeys says so instead of sending
	// someone to a page that will not work.
	st.passkeysAvailable = false
	if _, err := run(t, "", "account", "passkeys", "add"); err == nil || !strings.Contains(err.Error(), "cannot register passkeys") {
		t.Fatalf("unavailable: %v", err)
	}
}

func TestAccountPasskeysRenameAndRemove(t *testing.T) {
	srv, st := accountServer(t)
	isolate(t)
	loginToAccountServer(t, srv)
	st.setPasskeys(twoPasskeys()...)

	// By name, case-insensitively.
	out, err := run(t, "", "account", "passkeys", "rename", "thinkpad", "Work laptop")
	if err != nil || !strings.Contains(out, "renamed ThinkPad to Work laptop") {
		t.Fatalf("rename: %v\n%s", err, out)
	}
	if st.passkeyList[0]["name"] != "Work laptop" {
		t.Fatalf("not renamed: %v", st.passkeyList[0])
	}
	if last := st.calls[len(st.calls)-1]; last != "PATCH /account/passkeys/c2a9f01b-0000-0000-0000-000000000001 Work laptop" {
		t.Fatalf("rename request %q", last)
	}

	// Off a terminal, removing one needs --yes.
	if _, err := run(t, "", "account", "passkeys", "rm", "81d4e7aa"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("no confirmation: %v", err)
	}
	// By short id, which is what the table prints.
	out, err = run(t, "", "account", "passkeys", "delete", "81d4e7aa", "-y")
	if err != nil || !strings.Contains(out, "removed the passkey iCloud Keychain") {
		t.Fatalf("rm: %v\n%s", err, out)
	}
	if len(st.passkeyList) != 1 || st.passkeys != 1 {
		t.Fatalf("passkeys after rm: %v", st.passkeyList)
	}

	if _, err := run(t, "", "account", "passkeys", "rm", "nothing", "-y"); err == nil || !strings.Contains(err.Error(), "no passkey called") {
		t.Fatalf("unknown passkey: %v", err)
	}
}

// Removing a passkey is a protected route too: the challenge is answered
// once and the request retried.
func TestAccountPasskeysStepUp(t *testing.T) {
	srv, st := accountServer(t)
	isolate(t)
	loginToAccountServer(t, srv)
	st.setPasskeys(twoPasskeys()...)

	orig := stepUpPrompt
	t.Cleanup(func() { stepUpPrompt = orig })
	asked := 0
	stepUpPrompt = func(*api.Error) (api.StepUpRequest, error) {
		asked++
		return api.StepUpRequest{Password: "password1", Code: "492931"}, nil
	}
	st.stepUpNeeded = true
	out, err := run(t, "", "account", "passkeys", "rm", "ThinkPad", "-y")
	if err != nil || !strings.Contains(out, "removed the passkey ThinkPad") {
		t.Fatalf("rm with step-up: %v\n%s", err, out)
	}
	if asked != 1 || len(st.passkeyList) != 1 {
		t.Fatalf("asked %d times, %d passkeys left", asked, len(st.passkeyList))
	}
}
