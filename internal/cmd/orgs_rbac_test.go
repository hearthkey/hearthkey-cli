package cmd

import (
	"encoding/json"
	"strings"
	"testing"
)

// acmeRef is the organization the rbac fake's organization tests use.
var acmeRef = map[string]any{"id": idAcme, "slug": "acme", "name": "Acme"}

// inheritedLee is Lee's access to homelab through acme: an inherited row
// whose id is the organization membership's and whose roles are its
// project roles.
func inheritedLee() map[string]any {
	row := membership(memLee, "user", idLee, []map[string]any{assignment("viewer", nil)}, 1, nil)
	row["user"] = map[string]any{"id": idLee, "name": "Lee Park", "status": "active"}
	row["scope"], row["organization"], row["inherited"] = "organization", acmeRef, true
	return row
}

// A project's member list shows the rows it inherits from its organization,
// and says how each member comes by its roles.
func TestMembersListInherited(t *testing.T) {
	srv, state := rbacServer(t)
	inProject(t, srv)
	state.members = append(state.members, inheritedLee())
	state.members[2]["viaGroups"] = []map[string]any{{"slug": "platform", "roles": []string{"viewer"}, "organization": acmeRef}}
	platform := membership(memPlatform, "group", idPlatform, []map[string]any{assignment("member", nil)}, 0, nil)
	platform["group"] = map[string]any{"id": idPlatform, "slug": "platform", "name": "Platform"}
	platform["scope"], platform["organization"], platform["inherited"] = "organization", acmeRef, true
	state.members = append(state.members, platform)

	out, err := run(t, "", "members")
	if err != nil {
		t.Fatalf("members: %v\n%s", err, out)
	}
	if !columnsInOrder(out, "TYPE", "NAME", "ROLES", "PRIVILEGES", "VIA", "INHERITED") {
		t.Fatalf("headers:\n%s", out)
	}
	for _, row := range [][]string{
		{"user", "Erik Steinke", "admin", "-", "direct", "-"},
		{"user", "Sam Whitfield", "viewer", "-", "org acme, group platform", "-"},
		{"user", "Lee Park", "viewer", "1", "org acme", "yes"},
		{"group", "platform", "developer", "-", "org acme", "yes"},
	} {
		if !columnsInOrder(out, row...) {
			t.Fatalf("row %v missing:\n%s", row, out)
		}
	}

	// A member whose only access here is inherited is changed through the
	// organization, which the refusal says before anything is sent.
	before := len(state.requests)
	_, err = run(t, "", "members", "rm", "--user", idLee, "--yes")
	if err == nil || !strings.Contains(err.Error(), "through the organization acme") || !strings.Contains(err.Error(), "--org acme") {
		t.Fatalf("rm inherited: %v", err)
	}
	for _, r := range state.requests[before:] {
		if r.method == "DELETE" {
			t.Fatalf("an inherited row was deleted: %v", r)
		}
	}
}

func TestMembersOrg(t *testing.T) {
	srv, state := rbacServer(t)
	inProject(t, srv)
	state.members[0]["scope"] = "organization"
	state.members[0]["projectRoles"] = []map[string]any{assignment("viewer", nil)}
	state.members[1]["roles"] = []map[string]any{assignment("member", nil)}
	state.members[1]["external"] = true

	out, err := run(t, "", "members", "--org", "acme")
	if err != nil {
		t.Fatalf("members --org: %v\n%s", err, out)
	}
	if got := state.last(t, "GET", "/memberships").path; got != "/api/v1/organizations/acme/memberships" {
		t.Fatalf("listed %s", got)
	}
	// An organization's member role keeps its name: it is not the project
	// role the web UI calls developer.
	for _, row := range [][]string{
		{"TYPE", "NAME", "ROLES", "PROJECT ROLES", "PRIVILEGES", "VIA", "EXTERNAL"},
		{"user", "Erik Steinke", "admin", "viewer", "-", "direct", "-"},
		{"user", "Dana Okafor", "member", "-", "-", "direct", "yes"},
	} {
		if !columnsInOrder(out, row...) {
			t.Fatalf("row %v missing:\n%s", row, out)
		}
	}

	// add: --role is the organization role and --project-role the project
	// roles held in every project it owns, custom ones by id from the
	// organization's own role list.
	out, err = run(t, "", "members", "add", "--org", "acme", "--user", "dana@example.com", "--role", "member",
		"--project-role", "developer,jellyfin-operator")
	if err != nil {
		t.Fatalf("add --org: %v\n%s", err, out)
	}
	sent := state.last(t, "POST", "/memberships")
	if sent.path != "/api/v1/organizations/acme/memberships" {
		t.Fatalf("added at %s", sent.path)
	}
	if got := bodyString(t, sent, "roles"); got != `[{"role":"member"}]` {
		t.Fatalf("roles sent: %s", got)
	}
	if got := bodyString(t, sent, "projectRoles"); got != `[{"role":"member"},{"customRoleId":"`+idOperator+`","role":"custom"}]` {
		t.Fatalf("project roles sent: %s", got)
	}
	if state.last(t, "GET", "/roles").path != "/api/v1/organizations/acme/roles" {
		t.Fatal("custom project roles were not looked up in the organization")
	}
	if !strings.Contains(out, "added Dana Okafor to acme as member, and developer, custom in every project it owns") {
		t.Fatalf("add output: %q", out)
	}

	// A project membership sends no projectRoles at all.
	if _, err := run(t, "", "members", "add", "--user", "dana@example.com", "--role", "viewer"); err != nil {
		t.Fatal(err)
	}
	if _, ok := state.last(t, "POST", "/memberships").body["projectRoles"]; ok {
		t.Fatal("a project membership sent projectRoles")
	}

	// An external member refused by the organization's policy is pointed
	// at the setting.
	_, err = run(t, "", "members", "add", "--org", "acme", "--user", "sam@example.com", "--role", "member")
	if err == nil || !strings.Contains(err.Error(), "external_members_not_allowed") || !strings.Contains(err.Error(), "hk orgs policy set acme --external-members") {
		t.Fatalf("external refused: %v", err)
	}

	// set-roles on an organization may replace the project roles alone.
	if _, err := run(t, "", "members", "set-roles", "--org", "acme", "--identity", "jellyfin", "--project-role", "viewer"); err != nil {
		t.Fatalf("set-roles --org: %v", err)
	}
	patch := state.last(t, "PATCH", "/memberships/"+memJellyfin)
	if patch.path != "/api/v1/organizations/acme/memberships/"+memJellyfin {
		t.Fatalf("patched %s", patch.path)
	}
	if _, ok := patch.body["roles"]; ok || bodyString(t, patch, "projectRoles") != `[{"role":"viewer"}]` {
		t.Fatalf("set-roles body: %v", patch.body)
	}

	// grant: --permission is the organization's own permission, target
	// scope; a rule in the project grammar applies in every owned project.
	out, err = run(t, "", "members", "grant", "--org", "acme", "--user", "dana@example.com", "make-projects", "--permission", "project:create")
	if err != nil {
		t.Fatalf("grant --permission: %v\n%s", err, out)
	}
	grant := state.last(t, "POST", "/privileges")
	if grant.path != "/api/v1/organizations/acme/memberships/"+memDana+"/privileges" {
		t.Fatalf("granted at %s", grant.path)
	}
	if bodyString(t, grant, "target") != `"scope"` || bodyString(t, grant, "permissions") != `[{"action":["create"],"subject":"project"}]` {
		t.Fatalf("grant body: %v", grant.body)
	}
	if !strings.Contains(out, "the privilege make-projects on acme") {
		t.Fatalf("grant output: %q", out)
	}
	out, err = run(t, "", "members", "grant", "--org", "acme", "--identity", "jellyfin", "readers", "--read", "/shared/**")
	if err != nil || !strings.Contains(out, "on every project acme owns") {
		t.Fatalf("grant --read --org: %v\n%s", err, out)
	}
	if got := bodyString(t, state.last(t, "POST", "/privileges"), "target"); got != `"projects"` {
		t.Fatalf("project-wide target: %s", got)
	}
	// A project privilege sends no target.
	if _, err := run(t, "", "members", "grant", "--identity", "jellyfin", "tz", "--read", "/shared/TZ"); err != nil {
		t.Fatal(err)
	}
	if _, ok := state.last(t, "POST", "/privileges").body["target"]; ok {
		t.Fatal("a project privilege sent a target")
	}

	// Refusals that never reach the server.
	before := len(state.requests)
	for args, want := range map[string]string{
		"members add --org acme --user dana@example.com --role developer":                           "an organization role is one of admin, member, no-access",
		"members add --user dana@example.com --role viewer --project-role viewer":                   "--project-role belongs to an organization membership",
		"members add --org acme -p homelab --user dana@example.com --role member":                   "--org and --project",
		"members grant --user dana@example.com p --permission project:create":                       "name the organization with --org",
		"members grant --org acme --user dana@example.com p --permission audit-logs:read":           "choose one of project:create, identity:create",
		"members grant --org acme --user dana@example.com p --permission project:create --env prod": "an organization permission has no environment",
	} {
		if _, err := run(t, "", strings.Fields(args)...); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: %v", args, err)
		}
	}
	for _, r := range state.requests[before:] {
		if r.method != "GET" {
			t.Fatalf("a refusal sent %s %s", r.method, r.path)
		}
	}
}

func TestRolesOrg(t *testing.T) {
	srv, state := rbacServer(t)
	inProject(t, srv)
	orgRole := role("r-org", "auditor", "Auditor", false, `[]`, 0, "")
	orgRole["scope"], orgRole["organization"] = "project", acmeRef
	state.roles = append(state.roles, orgRole)
	state.roles[2]["hiddenBy"] = "organization"

	out, err := run(t, "", "roles")
	if err != nil {
		t.Fatalf("roles: %v\n%s", err, out)
	}
	if !columnsInOrder(out, "auditor", "Auditor", "org acme") || !columnsInOrder(out, "viewer", "Viewer", "built-in", "hidden (organization)") {
		t.Fatalf("organization roles in a project:\n%s", out)
	}

	if _, err := run(t, "", "roles", "--org", "acme"); err != nil {
		t.Fatal(err)
	}
	if got := state.last(t, "GET", "/roles").path; got != "/api/v1/organizations/acme/roles" {
		t.Fatalf("listed %s", got)
	}

	// An organization's roles are never hidden; its policy hides project
	// roles in every project it owns.
	_, err = run(t, "", "roles", "hide", "viewer", "--org", "acme")
	if err == nil || !strings.Contains(err.Error(), "hk orgs policy set acme --hide-role viewer") {
		t.Fatalf("hide --org: %v", err)
	}
}

func TestAccessOrg(t *testing.T) {
	srv, state := rbacServer(t)
	inProject(t, srv)

	// A check on the organization itself: no address, no environment, and
	// its member role keeps its name.
	out, err := run(t, "", "access", "check", "--org", "acme", "--user", "dana@example.com", "--subject", "member", "--action", "read")
	if err != nil {
		t.Fatalf("check --org: %v\n%s", err, out)
	}
	sent := state.last(t, "POST", "/permissions:check")
	if sent.path != "/api/v1/organizations/acme/permissions:check" {
		t.Fatalf("checked at %s", sent.path)
	}
	for _, field := range []string{"environment", "secretPath", "secretName"} {
		if _, ok := sent.body[field]; ok {
			t.Fatalf("an organization check sent %s: %v", field, sent.body)
		}
	}
	if !strings.Contains(out, "ALLOWED  dana@example.com · read · member · org acme") || !columnsInOrder(out, "allow", "role member", "group platform") {
		t.Fatalf("check --org output:\n%s", out)
	}
	for _, args := range [][]string{
		{"access", "check", "--org", "acme", "--user", "dana@example.com", "--action", "read"},
		{"access", "check", "--org", "acme", "--user", "dana@example.com", "--subject", "member", "--action", "read", "prod:/x/Y"},
		{"access", "check", "--org", "acme", "--env", "prod", "--user", "dana@example.com", "--subject", "member", "--action", "read"},
	} {
		if _, err := run(t, "", args...); ExitCode(err) != 2 {
			t.Fatalf("%v: exit %d (%v)", args, ExitCode(err), err)
		}
	}

	// The explainer names an organization's grants and its guardrails.
	out, err = run(t, "", "access", "check", "--user", "sam@example.com", "--action", "readValue", "prod:/jellyfin/GUARDED")
	if ExitCode(err) != 1 {
		t.Fatalf("guarded: %v\n%s", err, out)
	}
	if !columnsInOrder(out, "allow", "role viewer", "org acme, group platform") ||
		!columnsInOrder(out, "forbid", "guardrail prod-human-only", "guardrail of org acme", "1", "secrets: readValue") {
		t.Fatalf("guardrail sources:\n%s", out)
	}
}

func TestAccessListOrganization(t *testing.T) {
	srv, state := rbacServer(t)
	inProject(t, srv)
	state.organization = acmeRef
	state.guardrails = []map[string]any{
		{"id": "g-1", "slug": "no-env-deletes", "name": "no-env-deletes", "appliesTo": "all",
			"permissions": json.RawMessage(`[{"subject": "environments", "inverted": true, "action": ["delete"]}]`)},
		{"id": "g-2", "slug": "prod-human-only", "name": "prod-human-only", "appliesTo": "identities",
			"permissions": json.RawMessage(`[{"subject": "secrets", "inverted": true, "action": ["readValue"], "conditions": {"environment": "prod"}}]`)},
		{"id": "g-3", "slug": "people-only", "name": "people-only", "appliesTo": "users",
			"permissions": json.RawMessage(`[{"subject": "role", "inverted": true, "action": ["create"]}]`)},
	}
	state.members = append(state.members, inheritedLee())
	state.privileges[memLee] = []map[string]any{
		{"id": "p-l1", "slug": "lee-everywhere", "target": "projects", "expired": false,
			"permissions": json.RawMessage(`[{"subject": "secret-folders", "action": ["read"]}]`)},
		{"id": "p-l2", "slug": "lee-at-acme", "target": "scope", "expired": false,
			"permissions": json.RawMessage(`[{"subject": "project", "action": ["create"]}]`)},
	}

	// An identity: its own rules, then the guardrails that bind identities
	// and everyone, not the one for people.
	out, err := run(t, "", "access", "list", "--identity", "jellyfin")
	if err != nil {
		t.Fatalf("list: %v\n%s", err, out)
	}
	if !columnsInOrder(out, "guardrail prod-human-only", "guardrail of org acme", "forbid", "secrets", "readValue", "prod") ||
		!columnsInOrder(out, "guardrail no-env-deletes", "guardrail of org acme", "forbid", "environments", "delete") ||
		strings.Contains(out, "people-only") {
		t.Fatalf("guardrails:\n%s", out)
	}

	// Inherited access: the project roles the organization gives, and only
	// those of its privileges that apply in its projects, read there.
	out, err = run(t, "", "access", "list", "--user", idLee)
	if err != nil {
		t.Fatalf("list inherited: %v\n%s", err, out)
	}
	if !columnsInOrder(out, "role viewer", "org acme", "allow", "secrets") ||
		!columnsInOrder(out, "privilege lee-everywhere", "org acme", "allow", "secret-folders") ||
		strings.Contains(out, "lee-at-acme") || !strings.Contains(out, "guardrail people-only") {
		t.Fatalf("inherited rules:\n%s", out)
	}
	if got := state.last(t, "GET", "/privileges").path; got != "/api/v1/organizations/acme/memberships/"+memLee+"/privileges" {
		t.Fatalf("inherited privileges read at %s", got)
	}

	// Guardrails the caller may not read are said to be missing, on
	// standard error, rather than silently left out.
	state.guardrails = nil
	out, err = run(t, "", "access", "list", "--identity", "jellyfin")
	if err != nil || !strings.Contains(out, "cannot read acme's guardrails") {
		t.Fatalf("unreadable guardrails: %v\n%s", err, out)
	}
}

func TestOrganizationRolesAndMembersFollowUps(t *testing.T) {
	srv, state := rbacServer(t)
	inProject(t, srv)
	orgRole := role("r-org", "auditor", "Auditor", false, `[]`, 3, "")
	orgRole["scope"], orgRole["organization"] = "project", acmeRef
	state.roles = append(state.roles, orgRole)

	// On the organization's own list its roles are plain custom ones.
	out, err := run(t, "", "roles", "--org", "acme")
	if err != nil || !columnsInOrder(out, "auditor", "Auditor", "custom") {
		t.Fatalf("roles --org: %v\n%s", err, out)
	}
	// A project cannot change its organization's role, and says where to.
	_, err = run(t, "", "roles", "update", "auditor", "--name", "x")
	if err == nil || !strings.Contains(err.Error(), "belongs to the organization acme") || !strings.Contains(err.Error(), "--org acme") {
		t.Fatalf("update from a project: %v", err)
	}
	_, err = run(t, "", "roles", "rm", "auditor", "--org", "acme", "-y")
	if err == nil || !strings.Contains(err.Error(), "still held by 3 memberships") || !strings.Contains(err.Error(), "hk members list --org acme") {
		t.Fatalf("rm in use: %v", err)
	}

	// --external filters an organization's members, and only there.
	state.members[2]["external"] = true
	out, err = run(t, "", "members", "--org", "acme", "--external")
	if err != nil || state.last(t, "GET", "/memberships").query.Get("external") != "true" ||
		!strings.Contains(out, "Sam Whitfield") || strings.Contains(out, "Dana Okafor") {
		t.Fatalf("--external: %v\n%s", err, out)
	}
	before := len(state.requests)
	if _, err := run(t, "", "members", "--external"); err == nil || !strings.Contains(err.Error(), "add --org ORG") {
		t.Fatalf("--external on a project: %v", err)
	}
	if len(state.requests) != before {
		t.Fatal("a refused --external reached the server")
	}

	// An identity the caller cannot list is still named by its membership.
	op := membership("10000000-0000-0000-0000-000000000009", "identity", idOperator, []map[string]any{assignment("viewer", nil)}, 0, nil)
	op["identity"] = map[string]any{"id": idOperator, "name": "operator"}
	state.members = append(state.members, op)
	if out, err := run(t, "", "members", "rm", "--org", "acme", "--identity", "operator", "-y"); err != nil {
		t.Fatalf("rm by membership: %v\n%s", err, out)
	}
	if got := state.last(t, "DELETE", "/memberships/10000000-0000-0000-0000-000000000009").path; !strings.HasPrefix(got, "/api/v1/organizations/acme/") {
		t.Fatalf("removed %s", got)
	}
}
