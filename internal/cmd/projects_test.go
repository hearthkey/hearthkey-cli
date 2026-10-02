package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-cli/internal/config"
)

// fakeEnv is one environment of a fakeProject.
type fakeEnv struct {
	id, slug, name string
	position       int
}

// fakeProject is one project in projectsServer's in-memory catalog.
type fakeProject struct {
	id, slug, name, description string
	color, secretOverwrite      string
	defaultEnvs                 []string
	// organization owns the project when set; mfaRequiredBy is the level
	// whose two-step requirement applies to the caller.
	organization  map[string]any
	mfaRequiredBy string
	envs          []fakeEnv
	roles         []string
	viaGroups     []string
	isMember      bool
	deleted       bool
	createdAt     string
}

// pstore is projectsServer's contents: every project on the instance, and
// whether the next create is refused.
type pstore struct {
	projects   []*fakeProject
	denyCreate bool
	denyAll    bool
	// ownedMembers is how many of acme's own principals are members of a
	// project it owns, which refuses a move out.
	ownedMembers int
	// orgRolesHeld is how many direct memberships hold acme's custom roles.
	orgRolesHeld int
}

// fakeAcme is the one organization projectsServer knows.
var fakeAcme = map[string]any{"id": "00000000-0000-0000-0000-0000000000ac", "slug": "acme", "name": "Acme"}

func (s *pstore) find(ref string) *fakeProject {
	for _, p := range s.projects {
		if p.slug == ref || p.id == ref {
			return p
		}
	}
	return nil
}

func (p *fakeProject) row(all bool) map[string]any {
	envs := make([]map[string]any, len(p.envs))
	for i, e := range p.envs {
		envs[i] = map[string]any{"id": e.id, "name": e.name, "slug": e.slug, "position": e.position,
			"createdAt": p.createdAt, "updatedAt": p.createdAt}
	}
	roles := p.roles
	if all && !p.isMember {
		roles = []string{}
	}
	defaultEnvs := p.defaultEnvs
	if defaultEnvs == nil {
		defaultEnvs = []string{}
	}
	var deletedAt, org, requiredBy any
	if p.deleted {
		deletedAt = "2026-09-19T12:00:00.000Z"
	}
	if p.organization != nil {
		org = p.organization
	}
	if p.mfaRequiredBy != "" {
		requiredBy = p.mfaRequiredBy
	}
	return map[string]any{
		"id": p.id, "name": p.name, "slug": p.slug, "description": p.description, "color": p.color,
		"organization": org, "mfaRequiredBy": requiredBy, "mfaRequired": false,
		"secretOverwrite": p.secretOverwrite, "defaultEnvironments": defaultEnvs,
		"environments": envs, "roles": roles, "viaGroups": p.viaGroups,
		"isMember": p.isMember, "deletedAt": deletedAt, "createdAt": p.createdAt, "updatedAt": p.createdAt,
	}
}

// projectsServer is a small in-memory projects API: one project, homelab,
// with dev and prod, that the caller belongs to as admin.
func projectsServer(t *testing.T) (*httptest.Server, *pstore) {
	t.Helper()
	st := &pstore{projects: []*fakeProject{{
		id: "p-homelab", slug: "homelab", name: "Homelab", description: "", color: "orange", secretOverwrite: "warn",
		envs:      []fakeEnv{{"e-dev", "dev", "Development", 1}, {"e-prod", "prod", "Production", 2}},
		roles:     []string{"admin"},
		isMember:  true,
		createdAt: "2026-09-07T12:00:00.000Z",
	}}}
	n := 0
	writeJSON := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	fail := func(w http.ResponseWriter, status int, code string, params map[string]any) {
		body := map[string]any{"code": code, "message": code}
		if params != nil {
			body["params"] = params
		}
		writeJSON(w, status, map[string]any{"error": body})
	}
	authed := func(w http.ResponseWriter, r *http.Request) bool {
		if r.Header.Get("Authorization") != "Bearer tok-1" {
			fail(w, http.StatusUnauthorized, "unauthorized", nil)
			return false
		}
		return true
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/projects", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		all := r.URL.Query().Get("all") == "true"
		if all && st.denyAll {
			fail(w, http.StatusForbidden, "permission_denied", map[string]any{"subject": "project", "action": "list_all"})
			return
		}
		list := []map[string]any{}
		for _, p := range st.projects {
			if !all && (!p.isMember || p.deleted) {
				continue
			}
			list = append(list, p.row(all))
		}
		writeJSON(w, http.StatusOK, map[string]any{"projects": list, "nextCursor": nil})
	})
	mux.HandleFunc("POST /api/v1/projects", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		if st.denyCreate {
			fail(w, http.StatusForbidden, "permission_denied", map[string]any{"subject": "project", "action": "create"})
			return
		}
		var body struct {
			Name             string `json:"name"`
			Slug             string `json:"slug"`
			Description      string `json:"description"`
			Color            string `json:"color"`
			Environments     []struct{ Name, Slug string }
			EnvironmentsFrom string `json:"environmentsFrom"`
			OrganizationID   string `json:"organizationId"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		slug := body.Slug
		if slug == "" {
			slug = strings.ToLower(strings.ReplaceAll(body.Name, " ", "-"))
		}
		for _, p := range st.projects {
			if p.slug == slug {
				fail(w, http.StatusConflict, "project_slug_taken", nil)
				return
			}
		}
		n++
		var envs []fakeEnv
		switch {
		case body.EnvironmentsFrom != "":
			from := st.find(body.EnvironmentsFrom)
			if from == nil {
				fail(w, http.StatusNotFound, "project_not_found", nil)
				return
			}
			envs = append(envs, from.envs...)
		case len(body.Environments) > 0:
			for i, e := range body.Environments {
				envs = append(envs, fakeEnv{"e-" + e.Slug, e.Slug, e.Name, i + 1})
			}
		default:
			envs = []fakeEnv{{"e-dev", "dev", "Development", 1}, {"e-staging", "staging", "Staging", 2}, {"e-prod", "prod", "Production", 3}}
		}
		color := body.Color
		if color == "" {
			color = "red" // the server picks at random; the fake, the first
		}
		p := &fakeProject{
			id: "p-" + strconv.Itoa(n), slug: slug, name: body.Name, description: body.Description,
			color: color, secretOverwrite: "warn",
			envs: envs, roles: []string{"admin"}, isMember: true, createdAt: "2026-09-20T12:00:00.000Z",
		}
		if body.OrganizationID == fakeAcme["id"] {
			p.organization = fakeAcme
		}
		st.projects = append(st.projects, p)
		writeJSON(w, http.StatusCreated, p.row(false))
	})
	mux.HandleFunc("GET /api/v1/organizations/{org}", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		if org := r.PathValue("org"); org != fakeAcme["slug"] && org != fakeAcme["id"] {
			fail(w, http.StatusNotFound, "organization_not_found", nil)
			return
		}
		writeJSON(w, http.StatusOK, fakeAcme)
	})
	mux.HandleFunc("GET /api/v1/projects/{project}", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		p := st.find(r.PathValue("project"))
		if p == nil || (!p.isMember && r.URL.Query().Get("all") != "true") {
			fail(w, http.StatusNotFound, "project_not_found", nil)
			return
		}
		writeJSON(w, http.StatusOK, p.row(false))
	})
	mux.HandleFunc("PATCH /api/v1/projects/{project}", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		p := st.find(r.PathValue("project"))
		if p == nil {
			fail(w, http.StatusNotFound, "project_not_found", nil)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if len(body) == 0 {
			fail(w, http.StatusBadRequest, "nothing_to_change", nil)
			return
		}
		if v, ok := body["name"].(string); ok {
			p.name = v
		}
		if v, ok := body["slug"].(string); ok {
			p.slug = v
		}
		if v, ok := body["description"].(string); ok {
			p.description = v
		}
		if v, ok := body["color"].(string); ok {
			p.color = v
		}
		if v, ok := body["secretOverwrite"].(string); ok {
			p.secretOverwrite = v
		}
		if v, ok := body["organizationId"]; ok {
			switch {
			case v == nil && st.orgRolesHeld > 0:
				fail(w, http.StatusConflict, "role_in_use", map[string]any{"count": st.orgRolesHeld})
				return
			case v == nil && st.ownedMembers > 0:
				fail(w, http.StatusBadRequest, "principal_out_of_scope", map[string]any{"users": st.ownedMembers, "identities": 0, "groups": 0})
				return
			case v == nil:
				p.organization = nil
			case p.organization != nil:
				fail(w, http.StatusBadRequest, "principal_out_of_scope", nil)
				return
			case v == fakeAcme["id"]:
				p.organization = fakeAcme
			}
		}
		if v, ok := body["defaultEnvironments"].([]any); ok {
			p.defaultEnvs = []string{}
			for _, s := range v {
				p.defaultEnvs = append(p.defaultEnvs, s.(string))
			}
		}
		writeJSON(w, http.StatusOK, p.row(false))
	})
	mux.HandleFunc("DELETE /api/v1/projects/{project}", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		p := st.find(r.PathValue("project"))
		if p == nil {
			fail(w, http.StatusNotFound, "project_not_found", nil)
			return
		}
		if r.URL.Query().Get("confirm") != p.slug {
			fail(w, http.StatusBadRequest, "confirmation_mismatch", nil)
			return
		}
		p.deleted = true
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/v1/projects/{rest...}", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		ref, action, ok := strings.Cut(r.PathValue("rest"), ":")
		if !ok {
			http.NotFound(w, r)
			return
		}
		p := st.find(ref)
		switch action {
		case "join":
			if p == nil {
				fail(w, http.StatusNotFound, "project_not_found", nil)
				return
			}
			p.isMember = true
			p.roles = []string{"admin"}
			w.WriteHeader(http.StatusNoContent)
		case "leave":
			if p == nil {
				fail(w, http.StatusNotFound, "project_not_found", nil)
				return
			}
			p.isMember = false
			w.WriteHeader(http.StatusNoContent)
		case "restore":
			if p == nil || !p.deleted {
				fail(w, http.StatusNotFound, "project_not_found", nil)
				return
			}
			var body struct{ Slug string }
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.Slug != "" {
				p.slug = body.Slug
			}
			p.deleted = false
			writeJSON(w, http.StatusOK, p.row(false))
		case "purge":
			if p == nil || !p.deleted {
				fail(w, http.StatusNotFound, "project_not_found", nil)
				return
			}
			if r.URL.Query().Get("confirm") != p.slug {
				fail(w, http.StatusBadRequest, "confirmation_mismatch", nil)
				return
			}
			for i, q := range st.projects {
				if q == p {
					st.projects = append(st.projects[:i], st.projects[i+1:]...)
					break
				}
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, st
}

func TestProjectsCommands(t *testing.T) {
	srv, st := projectsServer(t)
	isolate(t)
	loginAs(t, srv.URL, "tok-1")

	// list: the default project (from the user config) is marked with "*".
	if err := config.Save(config.Config{Server: srv.URL, Project: "homelab"}); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "", "projects")
	if err != nil || !columnsInOrder(out, "SLUG", "NAME", "YOUR ROLES", "ENVIRONMENTS", "CREATED") ||
		!columnsInOrder(out, "homelab *", "Homelab", "admin", "dev, prod", "2026-09-07") || !strings.Contains(out, "* default project") {
		t.Fatalf("list: %v\n%s", err, out)
	}
	// --all is instance admins only.
	st.denyAll = true
	if _, err := run(t, "", "projects", "list", "--all"); err == nil || !strings.Contains(err.Error(), "permission_denied") {
		t.Fatalf("list --all denied: %v", err)
	}
	st.denyAll = false

	// create: environments in order, --use records it as the default, and
	// the two notes about admin and default land on one line.
	out, err = run(t, "", "projects", "create", "Billing service", "--env", "dev", "--env", "prod=Production", "--use")
	if err != nil || !strings.Contains(out, "created project billing-service (Billing service) with environments dev, prod") ||
		!strings.Contains(out, "You are its admin. It is now your default project.") {
		t.Fatalf("create: %v\n%s", err, out)
	}
	cfg, err := config.Load()
	if err != nil || cfg.Project != "billing-service" || cfg.ProjectID != "p-1" {
		t.Fatalf("create --use: %+v %v", cfg, err)
	}
	if _, err := run(t, "", "projects", "create", "Billing service"); err == nil || !strings.Contains(err.Error(), "project_slug_taken") {
		t.Fatalf("duplicate: %v", err)
	}
	if _, err := run(t, "", "projects", "create", "x", "--env", "dev", "--envs-from", "homelab"); err == nil || !strings.Contains(err.Error(), "not both") {
		t.Fatalf("both env sources: %v", err)
	}
	out, err = run(t, "", "projects", "create", "Platform", "--envs-from", "homelab", "-o", "json")
	if err != nil {
		t.Fatal(err)
	}
	var rec map[string]any
	if err := json.Unmarshal([]byte(out), &rec); err != nil || len(rec["environments"].([]any)) != 2 {
		t.Fatalf("envs-from json: %v %q", err, out)
	}
	// --color is sent when given and checked before anything is sent.
	out, err = run(t, "", "projects", "create", "Media", "--color", "teal", "-o", "json")
	if err != nil || !strings.Contains(out, `"color": "teal"`) {
		t.Fatalf("create --color: %v %q", err, out)
	}
	if _, err := run(t, "", "projects", "create", "Nope", "--color", "mauve"); err == nil || !strings.Contains(err.Error(), "choose one of red, orange") {
		t.Fatalf("create bad colour: %v", err)
	}
	// A member without the instance permission is told who to ask.
	st.denyCreate = true
	if _, err := run(t, "", "projects", "create", "Nope"); err == nil || !strings.Contains(err.Error(), "Creating projects needs the project:create permission") {
		t.Fatalf("permission denied: %v", err)
	}
	st.denyCreate = false

	// show: defaults to the resolved project when PROJECT is omitted.
	out, err = run(t, "", "projects", "show", "homelab")
	if err != nil || !strings.Contains(out, "dev, prod") || !strings.Contains(out, "admin") {
		t.Fatalf("show: %v\n%s", err, out)
	}
	if _, err := run(t, "", "projects", "show", "nope"); err == nil || !strings.Contains(err.Error(), "project_not_found") {
		t.Fatalf("show missing: %v", err)
	}

	// use: writes the id beside the slug, and refuses an unknown environment.
	out, err = run(t, "", "projects", "use", "homelab", "--env", "prod")
	if err != nil || !strings.Contains(out, "homelab is now the default project and prod the default environment") {
		t.Fatalf("use: %v %q", err, out)
	}
	cfg, err = config.Load()
	if err != nil || cfg.Project != "homelab" || cfg.ProjectID != "p-homelab" || cfg.Environment != "prod" {
		t.Fatalf("use config: %+v %v", cfg, err)
	}
	if _, err := run(t, "", "projects", "use", "homelab", "--env", "nope"); err == nil || !strings.Contains(err.Error(), `no environment "nope"`) {
		t.Fatalf("use bad env: %v", err)
	}

	// update: renaming the slug prints the .hearthkey.json reminder.
	out, err = run(t, "", "projects", "update", "homelab", "--description", "Home lab services")
	if err != nil || !strings.Contains(out, "updated homelab") || strings.Contains(out, "still resolve") {
		t.Fatalf("update description: %v\n%s", err, out)
	}
	out, err = run(t, "", "projects", "update", "homelab", "--slug", "home")
	if err != nil || !strings.Contains(out, "updated home") || !strings.Contains(out, "keep the project's id beside the slug") {
		t.Fatalf("update slug: %v\n%s", err, out)
	}
	if _, err := run(t, "", "projects", "update", "home"); err == nil || !strings.Contains(err.Error(), "nothing to change") {
		t.Fatalf("update nothing: %v", err)
	}

	// update: the colour and the two secret settings, which show prints.
	out, err = run(t, "", "projects", "update", "home", "--color", "violet", "--secret-overwrite", "error", "--default-envs", "dev,prod")
	if err != nil || !strings.Contains(out, "updated home") {
		t.Fatalf("update settings: %v\n%s", err, out)
	}
	if p := st.find("home"); p.color != "violet" || p.secretOverwrite != "error" || strings.Join(p.defaultEnvs, ",") != "dev,prod" || p.description != "Home lab services" {
		t.Fatalf("update settings stored: %+v", p)
	}
	out, err = run(t, "", "projects", "show", "home")
	if err != nil || !strings.Contains(out, "violet") || !strings.Contains(out, "dev, prod") || !strings.Contains(out, "error") {
		t.Fatalf("show settings: %v\n%s", err, out)
	}
	if _, err := run(t, "", "projects", "update", "home", "--default-envs", ""); err != nil || st.find("home").defaultEnvs == nil || len(st.find("home").defaultEnvs) != 0 {
		t.Fatalf("clear default envs: %v %+v", err, st.find("home").defaultEnvs)
	}
	for _, bad := range [][]string{{"--color", "mauve"}, {"--secret-overwrite", "never"}} {
		if _, err := run(t, "", append([]string{"projects", "update", "home"}, bad...)...); err == nil || !strings.Contains(err.Error(), "choose one of") {
			t.Fatalf("update %v: %v", bad, err)
		}
	}

	// Two-step verification is the instance's or an organization's to
	// require, never a project's: the flag is gone.
	if _, err := run(t, "", "projects", "update", "home", "--enforce-mfa"); err == nil || !strings.Contains(err.Error(), "unknown flag") {
		t.Fatalf("update --enforce-mfa: %v", err)
	}

	// leave: asks first unless --yes.
	if _, err := run(t, "", "projects", "leave", "billing-service"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("leave without confirmation: %v", err)
	}
	out, err = run(t, "", "projects", "leave", "billing-service", "-y")
	if err != nil || !strings.Contains(out, "left billing-service") {
		t.Fatalf("leave: %v %q", err, out)
	}

	// rm needs --confirm, not just -y, and the slug must match.
	if _, err := run(t, "", "projects", "rm", "home"); err == nil || !strings.Contains(err.Error(), "confirm") {
		t.Fatalf("rm without confirm: %v", err)
	}
	if _, err := run(t, "", "projects", "rm", "home", "--confirm", "wrong"); err == nil || !strings.Contains(err.Error(), "confirmation_mismatch") {
		t.Fatalf("rm wrong confirm: %v", err)
	}
	out, err = run(t, "", "projects", "rm", "home", "--confirm", "home")
	if err != nil || !strings.Contains(out, "deleted home") {
		t.Fatalf("rm: %v %q", err, out)
	}

	// --all lists deleted projects too, with a MEMBER column, and restore
	// brings one back (optionally onto a new slug).
	out, err = run(t, "", "projects", "list", "--all")
	if err != nil || !columnsInOrder(out, "SLUG", "NAME", "YOUR ROLES", "ENVIRONMENTS", "MEMBER", "DELETED", "CREATED") ||
		!columnsInOrder(out, "home", "yes", "2026-09-19") {
		t.Fatalf("list --all: %v\n%s", err, out)
	}
	out, err = run(t, "", "projects", "restore", "home", "--slug", "homelab-2")
	if err != nil || !strings.Contains(out, "restored homelab-2") {
		t.Fatalf("restore: %v %q", err, out)
	}
	if _, err := run(t, "", "projects", "restore", "homelab-2"); err == nil || !strings.Contains(err.Error(), "project_not_found") {
		t.Fatalf("restore not deleted: %v", err)
	}

	// purge only works on a deleted project and needs the matching slug.
	if _, err := run(t, "", "projects", "purge", "homelab-2", "--confirm", "homelab-2"); err == nil || !strings.Contains(err.Error(), "project_not_found") {
		t.Fatalf("purge live project: %v", err)
	}
	if _, err := run(t, "", "projects", "rm", "homelab-2", "--confirm", "homelab-2"); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "", "projects", "purge", "homelab-2", "--confirm", "homelab-2")
	if err != nil || !strings.Contains(out, "purged homelab-2") {
		t.Fatalf("purge: %v %q", err, out)
	}

	// join: an instance admin joining a project explains itself before asking.
	if _, err := run(t, "", "projects", "join", "platform"); err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("join without confirmation: %v", err)
	}
	out, err = run(t, "", "projects", "join", "platform", "-y")
	if err != nil || !strings.Contains(out, "joined platform as admin") {
		t.Fatalf("join: %v %q", err, out)
	}
	if _, err := run(t, "", "projects", "join", "nope", "-y"); err == nil || !strings.Contains(err.Error(), "project_not_found") {
		t.Fatalf("join missing: %v", err)
	}
}

// A project belongs to the instance or to one organization: created there,
// moved in and out, and shown with it and with whose two-step requirement
// applies.
func TestProjectsOrganization(t *testing.T) {
	srv, st := projectsServer(t)
	isolate(t)
	if err := config.Save(config.Config{Server: srv.URL, Token: "tok-1"}); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, "", "projects", "create", "Billing", "--org", "acme")
	if err != nil || !strings.Contains(out, "It belongs to the organization acme.") {
		t.Fatalf("create --org: %v\n%s", err, out)
	}
	if st.find("billing").organization == nil {
		t.Fatal("the organization id was not sent")
	}
	if _, err := run(t, "", "projects", "create", "Nope", "--org", "globex"); err == nil || !strings.Contains(err.Error(), "organization_not_found") {
		t.Fatalf("create --org unknown: %v", err)
	}

	out, err = run(t, "", "projects", "list")
	if err != nil || !columnsInOrder(out, "SLUG", "NAME", "ORG", "YOUR ROLES") || !columnsInOrder(out, "billing", "Billing", "acme") ||
		!columnsInOrder(out, "homelab", "Homelab", "-", "admin") {
		t.Fatalf("list names the organization: %v\n%s", err, out)
	}
	st.find("billing").mfaRequiredBy = "organization"
	out, err = run(t, "", "projects", "show", "billing")
	if err != nil || !columnsInOrder(out, "organization", "acme (Acme)") || !columnsInOrder(out, "two-step", "required of you by the organization acme") {
		t.Fatalf("show: %v\n%s", err, out)
	}
	if strings.Contains(out, "enforce") {
		t.Fatalf("show still has the project switch:\n%s", out)
	}
	out, err = run(t, "", "projects", "show", "homelab")
	if err != nil || !columnsInOrder(out, "organization", "(none: instance-level)") || !columnsInOrder(out, "two-step", "not required of you") {
		t.Fatalf("show instance-level: %v\n%s", err, out)
	}

	// Moving: out to the instance, refused while acme's own principals are
	// members; in again; and never straight from one organization to
	// another.
	st.ownedMembers = 2
	_, err = run(t, "", "projects", "update", "billing", "--no-org")
	if err == nil || !strings.Contains(err.Error(), "(2 users)") || !strings.Contains(err.Error(), "hk members rm") {
		t.Fatalf("move out refused: %v", err)
	}
	st.ownedMembers = 0
	st.orgRolesHeld = 2
	_, err = run(t, "", "projects", "update", "billing", "--no-org")
	if err == nil || !strings.Contains(err.Error(), "custom roles of its organization (2 memberships)") || !strings.Contains(err.Error(), "hk members set-roles") {
		t.Fatalf("move out with its roles held: %v", err)
	}
	st.orgRolesHeld = 0
	out, err = run(t, "", "projects", "update", "billing", "--no-org")
	if err != nil || !strings.Contains(out, "moved billing out to the instance") || st.find("billing").organization != nil {
		t.Fatalf("move out: %v\n%s", err, out)
	}
	out, err = run(t, "", "projects", "update", "homelab", "--org", "acme")
	if err != nil || !strings.Contains(out, "moved homelab into the organization acme") {
		t.Fatalf("move in: %v\n%s", err, out)
	}
	_, err = run(t, "", "projects", "update", "homelab", "--org", "acme")
	if err == nil || !strings.Contains(err.Error(), "--no-org first, then --org acme") {
		t.Fatalf("move between: %v", err)
	}
	if _, err := run(t, "", "projects", "update", "homelab", "--org", "acme", "--no-org"); err == nil || !strings.Contains(err.Error(), "not both") {
		t.Fatalf("both: %v", err)
	}
}
