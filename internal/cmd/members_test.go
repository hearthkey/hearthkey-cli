package cmd

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMembersList(t *testing.T) {
	srv, state := rbacServer(t)
	inProject(t, srv)

	out, err := run(t, "", "members")
	if err != nil {
		t.Fatalf("members: %v\n%s", err, out)
	}
	for _, row := range [][]string{
		{"user", "Erik Steinke", "admin", "-", "direct"},
		{"user", "Dana Okafor", "developer (until", "-", "direct"},
		{"user", "Sam Whitfield", "viewer", "-", "group platform"},
		{"group", "platform", "viewer", "1", "-"},
		{"identity", "jellyfin", "no-access", "2", "direct"},
	} {
		if !columnsInOrder(out, row...) {
			t.Fatalf("row %v missing:\n%s", row, out)
		}
	}

	// --type asks the server for one kind.
	if _, err := run(t, "", "members", "list", "--type", "identity"); err != nil {
		t.Fatal(err)
	}
	if got := state.last(t, "GET", "/memberships").query.Get("type"); got != "identity" {
		t.Fatalf("type sent as %q", got)
	}
	if _, err := run(t, "", "members", "list", "--type", "people"); err == nil || !strings.Contains(err.Error(), "user, identity or group") {
		t.Fatalf("bad type: %v", err)
	}

	out, err = run(t, "", "members", "-o", "json")
	if err != nil {
		t.Fatal(err)
	}
	var list map[string][]map[string]any
	if err := json.Unmarshal(envelopeRows(t, out, "memberships"), &list); err != nil || len(list["memberships"]) != 5 {
		t.Fatalf("json: %v\n%s", err, out)
	}
}

// TestMembersListInvitedUser is the NAME column for a user who has not
// accepted their invitation yet: the table shows names, not emails, so a
// blank name says "invited" rather than nothing.
func TestMembersListInvitedUser(t *testing.T) {
	srv, state := rbacServer(t)
	inProject(t, srv)

	invited := membership("10000000-0000-0000-0000-000000000009", "user", "00000000-0000-0000-0000-000000000009", nil, 0, nil)
	invited["user"] = map[string]any{"id": "00000000-0000-0000-0000-000000000009", "email": "sam@example.com", "name": "",
		"photoUrl": nil, "status": "invited"}
	state.members = append(state.members, invited)

	out, err := run(t, "", "members")
	if err != nil {
		t.Fatalf("members: %v\n%s", err, out)
	}
	if !columnsInOrder(out, "user", "invited", "none") {
		t.Fatalf("invited row:\n%s", out)
	}

	// -o json is untouched: the empty name goes through as the API sent it.
	out, err = run(t, "", "members", "-o", "json")
	if err != nil {
		t.Fatal(err)
	}
	var list map[string][]map[string]any
	if err := json.Unmarshal(envelopeRows(t, out, "memberships"), &list); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	found := false
	for _, m := range list["memberships"] {
		user, _ := m["user"].(map[string]any)
		if user != nil && user["status"] == "invited" {
			found = true
			if user["name"] != "" {
				t.Fatalf("json name should stay as the server sent it: %v", user["name"])
			}
		}
	}
	if !found {
		t.Fatal("invited membership missing from json output")
	}
}

func TestMembersAddAndSetRoles(t *testing.T) {
	srv, state := rbacServer(t)
	inProject(t, srv)

	out, err := run(t, "", "members", "add", "--user", "dana@example.com", "--role", "developer", "--for", "4h")
	if err != nil {
		t.Fatalf("add: %v\n%s", err, out)
	}
	if !strings.Contains(out, "added Dana Okafor to homelab as developer until") || !strings.Contains(out, "(4h)") {
		t.Fatalf("add output: %q", out)
	}
	sent := state.last(t, "POST", "/memberships")
	// developer is the web UI's name for the built-in member.
	if got := bodyString(t, sent, "roles"); got != `[{"role":"member","temporaryRange":"4h"}]` {
		t.Fatalf("roles sent: %s", got)
	}
	if got := bodyString(t, sent, "subject"); got != `{"id":"`+idDana+`","type":"user"}` {
		t.Fatalf("subject sent: %s", got)
	}
	if state.count("GET", "/directory/users") != 1 {
		t.Fatal("the email was not looked up in the directory")
	}

	// A custom role is named by id, the way a membership carries it.
	if _, err := run(t, "", "members", "add", "--identity", "jellyfin", "--role", "jellyfin-operator"); err != nil {
		t.Fatalf("add custom: %v", err)
	}
	if got := bodyString(t, state.last(t, "POST", "/memberships"), "roles"); got != `[{"customRoleId":"`+idOperator+`","role":"custom"}]` {
		t.Fatalf("custom role sent: %s", got)
	}
	// Several roles at once, comma-separated.
	if _, err := run(t, "", "members", "add", "--group", "platform", "--role", "viewer,no-access"); err != nil {
		t.Fatalf("add group: %v", err)
	}
	if got := bodyString(t, state.last(t, "POST", "/memberships"), "roles"); got != `[{"role":"viewer"},{"role":"no-access"}]` {
		t.Fatalf("two roles sent: %s", got)
	}

	// Refusals that never reach the server.
	before := len(state.requests)
	for _, args := range [][]string{
		{"members", "add", "--role", "viewer"},
		{"members", "add", "--user", "dana@example.com", "--identity", "jellyfin", "--role", "viewer"},
	} {
		if _, err := run(t, "", args...); err == nil || !strings.Contains(err.Error(), "--user") {
			t.Fatalf("%v: %v", args, err)
		}
	}
	if _, err := run(t, "", "members", "add", "--user", idDana, "--role", "viewer", "--for", "4 hours"); err == nil || !strings.Contains(err.Error(), "30m, 4h or 7d") {
		t.Fatalf("bad --for: %v", err)
	}
	if len(state.requests) != before {
		t.Fatal("a refused command reached the server")
	}
	if _, err := run(t, "", "members", "add", "--user", idDana, "--role", "nope"); err == nil || !strings.Contains(err.Error(), `no role "nope"`) {
		t.Fatalf("unknown role: %v", err)
	}
	if _, err := run(t, "", "members", "add", "--user", "nobody@example.com", "--role", "viewer"); err == nil ||
		!strings.Contains(err.Error(), `no user with the email "nobody@example.com"`) {
		t.Fatalf("unknown email: %v", err)
	}

	// set-roles replaces the whole set on the membership that exists.
	out, err = run(t, "", "members", "set-roles", "--user", idDana, "--role", "viewer")
	if err != nil || !strings.Contains(out, "now holds viewer in homelab") {
		t.Fatalf("set-roles: %v\n%s", err, out)
	}
	sent = state.last(t, "PATCH", "/memberships/"+memDana)
	if got := bodyString(t, sent, "roles"); got != `[{"role":"viewer"}]` {
		t.Fatalf("set-roles body: %s", got)
	}
	if _, err := run(t, "", "members", "set-roles", "--user", "00000000-0000-0000-0000-0000000000ff", "--role", "viewer"); err == nil ||
		!strings.Contains(err.Error(), "no member of this project is") {
		t.Fatalf("not a member: %v", err)
	}
}

func TestMembersRemove(t *testing.T) {
	srv, state := rbacServer(t)
	inProject(t, srv)

	if _, err := run(t, "", "members", "rm", "--identity", "jellyfin"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("rm without confirmation: %v", err)
	}
	out, err := run(t, "", "members", "rm", "--identity", "jellyfin", "-y")
	if err != nil || !strings.Contains(out, "removed jellyfin from homelab") {
		t.Fatalf("rm: %v\n%s", err, out)
	}
	state.last(t, "DELETE", "/memberships/"+memJellyfin)
	if out, _ := run(t, "", "members"); strings.Contains(out, "jellyfin") {
		t.Fatalf("still listed:\n%s", out)
	}
}

func TestMembersGrantAndRevoke(t *testing.T) {
	srv, state := rbacServer(t)
	inProject(t, srv)

	out, err := run(t, "", "members", "grant", "--identity", "jellyfin", "shared-tz", "--read", "/shared/TZ", "--env", "prod")
	if err != nil {
		t.Fatalf("grant: %v\n%s", err, out)
	}
	if !strings.Contains(out, "granted jellyfin the privilege shared-tz on homelab:") {
		t.Fatalf("grant output: %q", out)
	}
	if !strings.Contains(out, "allow  secrets  describeSecret readValue  env prod  path /shared  name TZ") {
		t.Fatalf("granted rule not echoed: %q", out)
	}
	sent := state.last(t, "POST", "/privileges")
	if sent.body["slug"] != "shared-tz" {
		t.Fatalf("slug sent: %v", sent.body)
	}
	doc := bodyString(t, sent, "permissions")
	for _, want := range []string{`"subject":"secrets"`, `"action":["describeSecret","readValue"]`,
		`"environment":"prod"`, `"secretPath":"/shared"`, `"secretName":"TZ"`} {
		if !strings.Contains(doc, want) {
			t.Fatalf("document lacks %s: %s", want, doc)
		}
	}

	// A path glob is the whole condition; there is no key to name.
	if _, err := run(t, "", "members", "grant", "--identity", "jellyfin", "shared-all", "--read", "/shared/**"); err != nil {
		t.Fatalf("grant glob: %v", err)
	}
	doc = bodyString(t, state.last(t, "POST", "/privileges"), "permissions")
	if !strings.Contains(doc, `"secretPath":{"$glob":"/shared/**"}`) || strings.Contains(doc, "secretName") {
		t.Fatalf("path glob document: %s", doc)
	}
	if strings.Contains(doc, "environment") {
		t.Fatalf("an environment condition appeared from nowhere: %s", doc)
	}

	// --write adds the three writing actions, and --env can be repeated.
	if _, err := run(t, "", "members", "grant", "--user", idDana, "jellyfin-writer",
		"--write", "/jellyfin/**", "--env", "dev", "--env", "staging", "--for", "7d"); err != nil {
		t.Fatalf("grant write: %v", err)
	}
	sent = state.last(t, "POST", "/privileges")
	doc = bodyString(t, sent, "permissions")
	if !strings.Contains(doc, `"action":["describeSecret","readValue","create","edit","delete"]`) {
		t.Fatalf("write actions: %s", doc)
	}
	if !strings.Contains(doc, `"environment":{"$in":["dev","staging"]}`) {
		t.Fatalf("two environments: %s", doc)
	}
	if sent.body["temporaryRange"] != "7d" {
		t.Fatalf("temporary range: %v", sent.body)
	}

	// --file carries a document of its own.
	rules := `[{"subject": "secret-folders", "action": ["read"]}]`
	if _, err := run(t, rules, "members", "grant", "--identity", "jellyfin", "folders", "--file", "-"); err != nil {
		t.Fatalf("grant --file: %v", err)
	}
	if doc := bodyString(t, state.last(t, "POST", "/privileges"), "permissions"); !strings.Contains(doc, "secret-folders") {
		t.Fatalf("file document: %s", doc)
	}
	if _, err := run(t, "", "members", "grant", "--identity", "jellyfin", "nothing"); err == nil ||
		!strings.Contains(err.Error(), "--read, --write, --file or --permission") {
		t.Fatalf("no rules: %v", err)
	}

	// privileges lists them rule by rule, revoke takes one back.
	out, err = run(t, "", "members", "privileges", "--identity", "jellyfin")
	if err != nil {
		t.Fatalf("privileges: %v\n%s", err, out)
	}
	if !columnsInOrder(out, "legacy-tz", "allow", "secrets", "describeSecret readValue", "prod", "/shared", "TZ") {
		t.Fatalf("privileges table:\n%s", out)
	}
	if !columnsInOrder(out, "legacy-db", "allow", "secret-folders", "read", "expired") {
		t.Fatalf("an expired privilege is still listed, marked:\n%s", out)
	}
	if !columnsInOrder(out, "shared-tz", "allow", "secrets") {
		t.Fatalf("the granted privilege is missing:\n%s", out)
	}
	if _, err := run(t, "", "members", "revoke", "--identity", "jellyfin", "shared-tz"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("revoke without confirmation: %v", err)
	}
	out, err = run(t, "", "members", "revoke", "--identity", "jellyfin", "shared-tz", "-y")
	if err != nil || !strings.Contains(out, "revoked shared-tz from jellyfin in homelab") {
		t.Fatalf("revoke: %v\n%s", err, out)
	}
	state.last(t, "DELETE", "/privileges/shared-tz")
	if out, _ := run(t, "", "members", "privileges", "--identity", "jellyfin"); strings.Contains(out, "shared-tz") {
		t.Fatalf("still granted:\n%s", out)
	}
}
