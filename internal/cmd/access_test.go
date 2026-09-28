package cmd

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAccessCheckExitCodes(t *testing.T) {
	srv, state := rbacServer(t)
	inProject(t, srv)

	// Denied: the answer is on standard output and in the exit status, and
	// nothing else is printed for it.
	out, err := run(t, "", "access", "check", "--user", "sam@example.com", "--action", "readValue", "prod:/jellyfin/DB_ROOT_PASSWORD")
	if code := ExitCode(err); code != 1 {
		t.Fatalf("denied exit code %d (%v)\n%s", code, err, out)
	}
	if !Quiet(err) {
		t.Fatalf("a denial should print nothing more, got %q", err)
	}
	if !strings.Contains(out, "DENIED  sam@example.com · readValue · secrets · homelab prod:/jellyfin/DB_ROOT_PASSWORD") {
		t.Fatalf("denied headline:\n%s", out)
	}
	if !columnsInOrder(out, "allow", "role viewer", "group platform", "1", "secrets: describeSecret readValue") {
		t.Fatalf("matched allow rule:\n%s", out)
	}
	if !columnsInOrder(out, "forbid", "role jellyfin-operator", "direct", "3", "secrets: readValue where name matches *_ROOT_*") {
		t.Fatalf("matched forbid rule:\n%s", out)
	}
	if !strings.Contains(out, "Forbid wins.") {
		t.Fatalf("reason:\n%s", out)
	}
	sent := state.last(t, "POST", "/permissions:check")
	if got := bodyString(t, sent, "subject"); got != `{"id":"`+idSam+`","type":"user"}` {
		t.Fatalf("subject sent: %s", got)
	}
	for field, want := range map[string]string{
		"on": "secrets", "action": "readValue", "environment": "prod",
		"secretPath": "/jellyfin", "secretName": "DB_ROOT_PASSWORD",
	} {
		if sent.body[field] != want {
			t.Fatalf("%s sent as %v, want %q", field, sent.body[field], want)
		}
	}

	// Allowed: exit 0.
	out, err = run(t, "", "access", "check", "--identity", "jellyfin", "--action", "readValue", "prod:/jellyfin/API_KEY")
	if err != nil || ExitCode(err) != 0 {
		t.Fatalf("allowed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "ALLOWED  jellyfin · readValue · secrets · homelab prod:/jellyfin/API_KEY") {
		t.Fatalf("allowed headline:\n%s", out)
	}

	// A matched built-in "member" role is labelled "developer", the way
	// "members list" shows it (C13), not the API's own "member" slug.
	out, err = run(t, "", "access", "check", "--identity", "jellyfin", "--action", "readValue", "prod:/jellyfin/DEV_ONLY")
	if err != nil {
		t.Fatalf("dev only: %v\n%s", err, out)
	}
	if !columnsInOrder(out, "allow", "role developer", "direct") {
		t.Fatalf("built-in role label:\n%s", out)
	}
	if strings.Contains(out, "role member") {
		t.Fatalf("the API slug leaked into the text output:\n%s", out)
	}

	// Another subject takes the address as a folder alone, and a folder is
	// the project's, so no environment is sent even when one is configured.
	t.Setenv(envEnvironment, "prod")
	if _, err := run(t, "", "access", "check", "--identity", "jellyfin", "--action", "create", "--subject", "secret-folders", "/jellyfin/db"); err != nil {
		t.Fatalf("folders: %v", err)
	}
	sent = state.last(t, "POST", "/permissions:check")
	if sent.body["secretPath"] != "/jellyfin/db" || sent.body["secretName"] != nil || sent.body["environment"] != nil {
		t.Fatalf("folder resource: %v", sent.body)
	}
	t.Setenv(envEnvironment, "")

	// Anything that stops the question being asked exits 2.
	for _, args := range [][]string{
		{"access", "check", "--user", "sam@example.com", "prod:/jellyfin/KEY"},
		{"access", "check", "--action", "readValue", "prod:/jellyfin/KEY"},
		{"access", "check", "--user", "sam@example.com", "--action", "readValue"},
		{"access", "check", "--user", "sam@example.com", "--action", "readValue", "--nonsense", "x", "prod:/KEY"},
		{"access", "check", "--user", "sam@example.com", "--action", "readValue", "/jellyfin/KEY"},
		{"access", "check", "--user", "sam@example.com", "--action", "read", "--subject", "secret-folders", "prod:/jellyfin"},
	} {
		out, err := run(t, "", args...)
		if code := ExitCode(err); code != 2 {
			t.Fatalf("%v: exit %d (%v)\n%s", args, code, err, out)
		}
	}

	// -o json prints the answer and keeps the exit status.
	out, err = run(t, "", "access", "check", "--user", "sam@example.com", "--action", "readValue", "-e", "prod", "/jellyfin/DB_ROOT_PASSWORD", "-o", "json")
	if ExitCode(err) != 1 {
		t.Fatalf("json denial: %v\n%s", err, out)
	}
	var answer map[string]any
	if err := json.Unmarshal([]byte(out), &answer); err != nil || answer["allowed"] != false || answer["reason"] != "forbidden" {
		t.Fatalf("json answer: %v\n%s", err, out)
	}
	if got := state.last(t, "POST", "/permissions:check").body["environment"]; got != "prod" {
		t.Fatalf("--env was not used: %v", got)
	}
}

func TestAccessList(t *testing.T) {
	srv, _ := rbacServer(t)
	inProject(t, srv)

	// Sam holds nothing directly: the viewer role and the group's own
	// privilege both arrive through the group.
	out, err := run(t, "", "access", "list", "--user", "sam@example.com")
	if err != nil {
		t.Fatalf("list: %v\n%s", err, out)
	}
	if !columnsInOrder(out, "role viewer", "group platform", "allow", "secrets", "describeSecret readValue") {
		t.Fatalf("role rules:\n%s", out)
	}
	if !columnsInOrder(out, "privilege platform-logs", "group platform", "allow", "audit-logs", "read") {
		t.Fatalf("group privilege:\n%s", out)
	}

	// An expired privilege grants nothing, so it is not in the resolved
	// list, while a live one is.
	out, err = run(t, "", "access", "list", "--identity", "jellyfin")
	if err != nil {
		t.Fatalf("list identity: %v\n%s", err, out)
	}
	if !columnsInOrder(out, "privilege legacy-tz", "direct", "allow", "secrets", "describeSecret readValue", "prod", "/shared", "TZ") {
		t.Fatalf("direct privilege:\n%s", out)
	}
	if strings.Contains(out, "legacy-db") {
		t.Fatalf("an expired privilege is in the resolved rules:\n%s", out)
	}

	// The built-in "member" role is labelled "developer" here the same way
	// "members list" shows it (C13); the JSON slug stays "member" either way.
	out, err = run(t, "", "access", "list", "--user", idDana)
	if err != nil {
		t.Fatalf("list dana: %v\n%s", err, out)
	}
	if !strings.Contains(out, "role developer") {
		t.Fatalf("built-in role label:\n%s", out)
	}
	if strings.Contains(out, "role member") {
		t.Fatalf("the API slug leaked into the text output:\n%s", out)
	}

	out, err = run(t, "", "access", "list", "--user", idDana, "-o", "json")
	if err != nil {
		t.Fatalf("list json: %v\n%s", err, out)
	}
	var listed map[string][]map[string]any
	if err := json.Unmarshal(envelopeRows(t, out, "rules"), &listed); err != nil || len(listed["rules"]) != 1 {
		t.Fatalf("json rules: %v\n%s", err, out)
	}
	first := listed["rules"][0]
	if first["source"] != "role" || first["slug"] != "member" || first["via"] != "direct" || first["until"] == nil {
		t.Fatalf("resolved rule: %v", first)
	}
	if _, err := run(t, "", "access", "list"); err == nil || !strings.Contains(err.Error(), "--user, --identity or --group") {
		t.Fatalf("no principal: %v", err)
	}
}
