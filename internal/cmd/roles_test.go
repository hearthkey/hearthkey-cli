package cmd

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestRolesListAndShow(t *testing.T) {
	srv, _ := rbacServer(t)
	inProject(t, srv)

	// The bare group lists, as "hk secrets" and "hk identities" do.
	out, err := run(t, "", "roles")
	if err != nil {
		t.Fatalf("roles: %v\n%s", err, out)
	}
	for _, want := range []string{"SLUG", "admin", "built-in", "jellyfin-operator", "custom"} {
		if !strings.Contains(out, want) {
			t.Fatalf("list lacks %q:\n%s", want, out)
		}
	}
	// A role the instance hides says so, and cannot be shown again here.
	if !columnsInOrder(out, "viewer", "Viewer", "built-in", "hidden (instance)") {
		t.Fatalf("hidden marks:\n%s", out)
	}
	if !columnsInOrder(out, "jellyfin-operator", "Jellyfin operator", "custom", "4", "2") {
		t.Fatalf("custom role row:\n%s", out)
	}

	// show renders the document as the rule table of C12.
	out, err = run(t, "", "roles", "show", "jellyfin-operator")
	if err != nil {
		t.Fatalf("show: %v\n%s", err, out)
	}
	if !strings.Contains(out, "jellyfin-operator · Jellyfin operator · custom · assigned to 2 members") {
		t.Fatalf("show header:\n%s", out)
	}
	for _, row := range [][]string{
		{"1", "allow", "secrets", "describeSecret readValue", "dev, staging", "/jellyfin/**", "*"},
		{"2", "allow", "secrets", "describeSecret readValue create edit", "dev", "*", "*"},
		{"3", "forbid", "secrets", "readValue", "*", "*", "*_ROOT_*"},
		{"4", "allow", "secret-folders", "read create", "*", "*"},
	} {
		if !columnsInOrder(out, row...) {
			t.Fatalf("rule row %v missing:\n%s", row, out)
		}
	}

	// --json is the document alone, ready for --file.
	out, err = run(t, "", "roles", "show", "jellyfin-operator", "--json")
	if err != nil {
		t.Fatalf("show --json: %v\n%s", err, out)
	}
	var rules []map[string]any
	if err := json.Unmarshal([]byte(out), &rules); err != nil || len(rules) != 4 {
		t.Fatalf("document: %v\n%s", err, out)
	}
	// -o json is the whole role as the API returns it.
	out, err = run(t, "", "roles", "show", "jellyfin-operator", "-o", "json")
	if err != nil {
		t.Fatalf("show -o json: %v\n%s", err, out)
	}
	var role map[string]any
	if err := json.Unmarshal([]byte(out), &role); err != nil || role["slug"] != "jellyfin-operator" || role["assignedCount"] != float64(2) {
		t.Fatalf("role json: %v\n%s", err, out)
	}
	if _, err := run(t, "", "roles", "show", "nope"); err == nil || !strings.Contains(err.Error(), `no role "nope"`) {
		t.Fatalf("unknown role: %v", err)
	}
}

func TestRolesCreateAndUpdate(t *testing.T) {
	srv, state := rbacServer(t)
	inProject(t, srv)

	doc := `[{"subject": "secrets", "action": ["describeSecret"], "conditions": {"environment": "dev"}}]`
	out, err := run(t, doc, "roles", "create", "auditor", "--name", "Auditor", "--file", "-")
	if err != nil {
		t.Fatalf("create: %v\n%s", err, out)
	}
	if !strings.Contains(out, "created the role auditor in homelab") {
		t.Fatalf("create output: %q", out)
	}
	sent := state.last(t, "POST", "/roles")
	if sent.body["name"] != "Auditor" || sent.body["slug"] != "auditor" {
		t.Fatalf("create body: %v", sent.body)
	}
	if got := bodyString(t, sent, "permissions"); !strings.Contains(got, `"describeSecret"`) {
		t.Fatalf("permissions sent: %s", got)
	}
	// A document is not invented: the source has to be named.
	if _, err := run(t, "", "roles", "create", "other"); err == nil || !strings.Contains(err.Error(), "--file, --from or --edit") {
		t.Fatalf("no source: %v", err)
	}
	// --from starts from another role's rules, built-ins included.
	if _, err := run(t, "", "roles", "create", "auditor-2", "--from", "viewer"); err != nil {
		t.Fatalf("--from: %v", err)
	}
	if got := bodyString(t, state.last(t, "POST", "/roles"), "permissions"); !strings.Contains(got, `"readValue"`) {
		t.Fatalf("--from document: %s", got)
	}
	sent = state.last(t, "POST", "/roles")
	if sent.body["name"] != "auditor-2" {
		t.Fatalf("--from without --name should default to the slug: %v", sent.body)
	}

	// Without --name, the name defaults to the slug (the server refuses an
	// empty one), as C12's own --from example relies on.
	if _, err := run(t, doc, "roles", "create", "auditor-3", "--file", "-"); err != nil {
		t.Fatalf("create without --name: %v", err)
	}
	sent = state.last(t, "POST", "/roles")
	if sent.body["name"] != "auditor-3" {
		t.Fatalf("create without --name body: %v", sent.body)
	}

	// update changes only what it names.
	out, err = run(t, "", "roles", "update", "auditor", "--description", "Reads dev")
	if err != nil || !strings.Contains(out, "updated the role auditor") {
		t.Fatalf("update: %v\n%s", err, out)
	}
	sent = state.last(t, "PATCH", "/roles/auditor")
	if sent.body["description"] != "Reads dev" || len(sent.body) != 1 {
		t.Fatalf("update body: %v", sent.body)
	}
	if _, err := run(t, "", "roles", "update", "auditor"); err == nil || !strings.Contains(err.Error(), "nothing to change") {
		t.Fatalf("empty update: %v", err)
	}
	// A file that is not a rule list is refused before anything is sent.
	before := state.count("PATCH", "/roles/auditor")
	if _, err := run(t, "not json", "roles", "update", "auditor", "--file", "-"); err == nil || !strings.Contains(err.Error(), "not a list of rules") {
		t.Fatalf("bad document: %v", err)
	}
	if state.count("PATCH", "/roles/auditor") != before {
		t.Fatal("a document that is not JSON was sent to the server")
	}
}

func TestRolesEditReopensWithTheError(t *testing.T) {
	srv, state := rbacServer(t)
	inProject(t, srv)

	saves := []string{
		`[{"subject": "secrets", "action": ["readValue"], "conditions": {"secretPath": {"$wrong": "/x"}}}]`,
		`[{"subject": "secrets", "action": ["readValue"]}]`,
	}
	var seen []string
	defer stubEditor(t, func(path string) error {
		data, err := os.ReadFile(path) //nolint:gosec // the test's own temporary file
		if err != nil {
			return err
		}
		seen = append(seen, string(data))
		next := saves[0]
		saves = saves[1:]
		return os.WriteFile(path, []byte(next), 0o600)
	})()

	out, err := run(t, "", "roles", "create", "editor-made", "--edit")
	if err != nil {
		t.Fatalf("create --edit: %v\n%s", err, out)
	}
	if len(seen) != 2 {
		t.Fatalf("the editor was opened %d times", len(seen))
	}
	if !strings.Contains(seen[0], "// Rules for this role") || !strings.Contains(seen[0], `"describeSecret"`) {
		t.Fatalf("first buffer:\n%s", seen[0])
	}
	if !strings.Contains(seen[1], "// The permissions document is not valid. (rule 1: unknown_operator)") {
		t.Fatalf("second buffer does not carry the error:\n%s", seen[1])
	}
	if strings.Contains(seen[1], "$wrong") == false {
		t.Fatalf("second buffer lost what was written:\n%s", seen[1])
	}
	if state.count("POST", "/roles") != 2 {
		t.Fatalf("the document was sent %d times", state.count("POST", "/roles"))
	}
	if got := bodyString(t, state.last(t, "POST", "/roles"), "permissions"); strings.Contains(got, "$wrong") {
		t.Fatalf("the invalid document was saved: %s", got)
	}

	// An empty document cancels, as leaving a commit message empty does.
	defer stubEditor(t, func(path string) error {
		return os.WriteFile(path, []byte("// nothing here\n"), 0o600)
	})()
	if _, err := run(t, "", "roles", "update", "jellyfin-operator", "--edit"); err == nil || !strings.Contains(err.Error(), "cancelled") {
		t.Fatalf("empty document: %v", err)
	}
}

// stubEditor stands in for $EDITOR and returns the undo.
func stubEditor(t *testing.T, edit func(path string) error) func() {
	t.Helper()
	previous := runEditor
	runEditor = edit
	return func() { runEditor = previous }
}

func TestRolesHideAndDelete(t *testing.T) {
	srv, state := rbacServer(t)
	inProject(t, srv)

	out, err := run(t, "", "roles", "hide", "member")
	if err != nil || !strings.Contains(out, "member is no longer offered in homelab") {
		t.Fatalf("hide: %v\n%s", err, out)
	}
	if sent := state.last(t, "PATCH", "/roles/member"); sent.body["hidden"] != true {
		t.Fatalf("hide body: %v", sent.body)
	}
	if out, _ := run(t, "", "roles"); !columnsInOrder(out, "member", "Developer", "built-in", "hidden") {
		t.Fatalf("hidden in the list:\n%s", out)
	}
	// admin is refused here, without asking the server.
	before := len(state.requests)
	if _, err := run(t, "", "roles", "hide", "admin"); err == nil || !strings.Contains(err.Error(), "admin cannot be hidden") {
		t.Fatalf("hide admin: %v", err)
	}
	if len(state.requests) != before {
		t.Fatal("hiding admin reached the server")
	}
	// What the instance hides cannot be shown again in one project.
	_, err = run(t, "", "roles", "unhide", "viewer")
	if err == nil || !strings.Contains(err.Error(), "role_hidden") || !strings.Contains(err.Error(), "hk instance set hidden-roles") {
		t.Fatalf("unhide: %v", err)
	}
	out, err = run(t, "", "roles", "unhide", "member")
	if err != nil || !strings.Contains(out, "member is offered in homelab again") {
		t.Fatalf("unhide: %v\n%s", err, out)
	}

	// rm asks first, and a role someone holds cannot go.
	if _, err := run(t, "", "roles", "rm", "jellyfin-operator"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("rm without confirmation: %v", err)
	}
	_, err = run(t, "", "roles", "rm", "jellyfin-operator", "-y")
	if err == nil || !strings.Contains(err.Error(), "role_in_use") || !strings.Contains(err.Error(), "hk members list") {
		t.Fatalf("rm in use: %v", err)
	}
	if _, err := run(t, `[]`, "roles", "create", "spare", "--file", "-"); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "", "roles", "rm", "spare", "--yes")
	if err != nil || !strings.Contains(out, "deleted the role spare from homelab") {
		t.Fatalf("rm: %v\n%s", err, out)
	}
	if out, _ := run(t, "", "roles", "list"); strings.Contains(out, "spare") {
		t.Fatalf("the role is still listed:\n%s", out)
	}
}
