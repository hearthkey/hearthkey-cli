package cmd

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/spf13/pflag"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

// Built-in role slugs, and the name the web UI gives "member", which the
// CLI accepts for it. admin is the one a project cannot do without:
// creating projects, joining one and the last-admin guard all depend on it.
const (
	roleAdmin     = "admin"
	roleMember    = "member"
	roleViewer    = "viewer"
	roleNoAccess  = "no-access"
	roleDeveloper = "developer"
)

// projectFor opens a client and resolves the project a command acts on, the
// two things every roles, members and access command starts with. --org
// (on the groups that bind it) names an organization instead, and excludes
// --project; the lower layers that name a project give way to it.
func (g *globals) projectFor(ctx context.Context, c *contextFlags) (*api.Client, projectRef, error) {
	if c != nil && c.org != "" && c.project != "" {
		return nil, projectRef{}, errors.New("--org and --project name different things to act on; give one")
	}
	client, err := g.client(ctx)
	if err != nil {
		return nil, projectRef{}, err
	}
	if c != nil && c.org != "" {
		return client, projectRef{ref: c.org, label: c.org, source: "--org", org: true}, nil
	}
	p, err := g.resolveProject(ctx, client, c)
	if err != nil {
		return nil, projectRef{}, err
	}
	return client, p, nil
}

// principalFlags name who a membership or a check is about.
type principalFlags struct {
	user     string
	identity string
	group    string
}

func (p *principalFlags) bind(fs *pflag.FlagSet) {
	fs.StringVar(&p.user, "user", "", "user, by email or id")
	fs.StringVar(&p.identity, "identity", "", "machine identity, by name, id or client id")
	fs.StringVar(&p.group, "group", "", "group, by slug or id")
}

// given is the one flag that was set, as the type the API names and the
// text the person typed.
func (p *principalFlags) given() (kind api.PrincipalType, ref string, err error) {
	set := 0
	for _, f := range []struct {
		kind api.PrincipalType
		ref  string
	}{
		{api.PrincipalUser, p.user},
		{api.PrincipalIdentity, p.identity},
		{api.PrincipalGroup, p.group},
	} {
		if f.ref != "" {
			set++
			kind, ref = f.kind, f.ref
		}
	}
	switch set {
	case 1:
		return kind, ref, nil
	case 0:
		return "", "", errors.New("name who this is about: --user, --identity or --group")
	}
	return "", "", errors.New("name one of --user, --identity or --group, not several")
}

// principal is who a command acts on: what the API names, and the person's
// own words for it, which is what output repeats back.
type principal struct {
	api.Principal
	label string
}

// resolve turns the flag into the principal the API names, looking the
// subject up wherever an email, a name or a slug has to become an id.
func (p *principalFlags) resolve(ctx context.Context, client *api.Client, in api.Container) (principal, error) {
	kind, ref, err := p.given()
	if err != nil {
		return principal{}, err
	}
	out := principal{Principal: api.Principal{Type: kind, ID: ref}, label: ref}
	if _, err := uuid.Parse(ref); err == nil {
		return out, nil
	}
	switch kind {
	case api.PrincipalUser:
		id, err := findUserByEmail(ctx, client, ref)
		if err != nil {
			return principal{}, err
		}
		out.ID = id
	case api.PrincipalIdentity:
		ident, err := resolveIdentity(ctx, client, ref)
		var notFound identityNotFoundError
		if errors.As(err, &notFound) {
			// An identity the caller does not manage (an organization's
			// external one, seen by its admin) is still named in the
			// member list it belongs to.
			if id, ok := memberIdentity(ctx, client, in, ref); ok {
				ident, err = id, nil
			}
		}
		if err != nil {
			return principal{}, err
		}
		out.ID, out.label = ident.ID, ident.Name
	case api.PrincipalGroup:
		group, err := findGroup(ctx, client, in, ref)
		if err != nil {
			return principal{}, err
		}
		out.ID, out.label = group.ID, group.Slug
	}
	return out, nil
}

// memberIdentity finds an identity by name among the members of a project
// or an organization.
func memberIdentity(ctx context.Context, client *api.Client, in api.Container, name string) (api.Identity, bool) {
	members, err := client.ListMemberships(ctx, in, api.MembershipFilter{Type: api.PrincipalIdentity}, api.Page{})
	if err != nil {
		return api.Identity{}, false
	}
	for _, m := range members.Items {
		if m.Identity != nil && m.Identity.Name == name {
			return api.Identity{ID: m.Identity.ID, Name: m.Identity.Name}, true
		}
	}
	return api.Identity{}, false
}

// findUserByEmail turns an email address into a user id through the
// directory, which is the route that answers about a user the caller does
// not administer.
func findUserByEmail(ctx context.Context, client *api.Client, email string) (string, error) {
	if !strings.Contains(email, "@") {
		return "", fmt.Errorf("--user takes an email address or an id, not %q", email)
	}
	users, err := client.SearchDirectory(ctx, email)
	if err != nil {
		return "", err
	}
	for _, u := range users {
		if strings.EqualFold(u.Email, email) {
			return u.ID, nil
		}
	}
	return "", fmt.Errorf("no user with the email %q", email)
}

// findGroup turns a group slug into the group the API names. The project's
// or organization's own members answer first, so naming a group that is
// already a member needs no instance permission; for an organization, its
// own groups come next; one that is neither comes from the instance list.
func findGroup(ctx context.Context, client *api.Client, in api.Container, slug string) (api.GroupRef, error) {
	members, err := client.ListMemberships(ctx, in, api.MembershipFilter{Type: api.PrincipalGroup}, api.Page{})
	if err == nil {
		for _, m := range members.Items {
			if m.Group != nil && m.Group.Slug == slug {
				return m.Group.GroupRef, nil
			}
		}
	}
	if in.IsOrganization() {
		owned, err := client.ForOrganization(in.Ref()).ListGroupRefs(ctx)
		if err == nil {
			for _, g := range owned {
				if g.Slug == slug {
					return g, nil
				}
			}
		}
	}
	groups, err := client.ListGroupRefs(ctx)
	if err != nil {
		return api.GroupRef{}, err
	}
	for _, g := range groups {
		if g.Slug == slug {
			return g, nil
		}
	}
	return api.GroupRef{}, fmt.Errorf("no group with the slug %q", slug)
}

// findMembership finds one principal's own membership of a project or an
// organization. Everything but "members add" acts on a membership that
// already exists. A project member whose only row is inherited from the
// project's organization is changed through the organization, so that is
// what the refusal says.
func findMembership(ctx context.Context, client *api.Client, in api.Container, p principal) (api.Membership, error) {
	list, err := client.ListMemberships(ctx, in, api.MembershipFilter{Type: p.Type}, api.Page{})
	if err != nil {
		return api.Membership{}, err
	}
	var inherited *api.Membership
	for i, m := range list.Items {
		if m.Subject.ID != p.ID {
			continue
		}
		if !m.Inherited {
			return m, nil
		}
		inherited = &list.Items[i]
	}
	where := "this project"
	if in.IsOrganization() {
		where = "this organization"
	}
	if inherited != nil && inherited.Organization != nil {
		return api.Membership{}, inheritedError(p.label, *inherited.Organization)
	}
	return api.Membership{}, fmt.Errorf("no member of %s is %s; add them with `hk members add`", where, p.label)
}

// inheritedError is a project member whose access here comes from the
// project's organization: there is nothing to change in the project.
func inheritedError(who string, org api.OrganizationRef) error {
	return withHint(fmt.Errorf("the access %s holds here comes through the organization %s, not a membership of this project", who, ui.Clean(org.Slug)),
		"Change it there: hk members … --org "+ui.Clean(org.Slug)+" (their --project-role values apply in every project it owns)")
}

// builtInRole reports whether slug is one of the four roles every project
// has, after --role developer has been read as member.
func builtInRole(slug string) bool {
	switch slug {
	case roleAdmin, roleMember, roleViewer, roleNoAccess:
		return true
	}
	return false
}

// roleSlug canonicalises what --role was given: developer is the web UI's
// name for the built-in member.
func roleSlug(name string) string {
	if name == roleDeveloper {
		return roleMember
	}
	return name
}

// roleLabel is the other direction, for output: the built-in member is
// shown as developer, the way the web UI names it.
func roleLabel(slug string) string {
	if slug == roleMember {
		return roleDeveloper
	}
	return slug
}

// resolveRoles turns --role values (or, for an organization, its
// --project-role values) into project role assignments. A custom role is
// named by id, as a membership carries it, so its slug is looked up once in
// the container's own role list: an organization's lists the custom roles
// every project it owns can use.
func resolveRoles(ctx context.Context, client *api.Client, in api.Container, names []string, temporary string) ([]api.RoleAssignmentRequest, error) {
	if len(names) == 0 {
		return nil, errors.New("name at least one role with --role")
	}
	var roles []api.Role
	out := make([]api.RoleAssignmentRequest, 0, len(names))
	for _, name := range names {
		slug := roleSlug(strings.TrimSpace(name))
		if slug == "" {
			return nil, errors.New("--role was given an empty role")
		}
		req := api.RoleAssignmentRequest{Role: slug, TemporaryRange: temporary}
		if !builtInRole(slug) {
			if roles == nil {
				list, err := client.ListRoles(ctx, in, "", api.Page{})
				if err != nil {
					return nil, err
				}
				roles = list.Items
			}
			id, err := customRoleID(roles, slug)
			if err != nil {
				return nil, err
			}
			req.Role, req.CustomRoleID = api.RoleCustom, id
		}
		out = append(out, req)
	}
	return out, nil
}

// resolveOrgRoles turns --role values on an organization membership into
// role assignments: only the built-in organization roles exist there, and
// "developer" is a project role's name, so it is not read as member.
func resolveOrgRoles(names []string, temporary string) ([]api.RoleAssignmentRequest, error) {
	out := make([]api.RoleAssignmentRequest, 0, len(names))
	for _, name := range names {
		slug := strings.TrimSpace(name)
		if !slices.Contains(api.OrgRoles, slug) {
			return nil, fmt.Errorf("--role %q: an organization role is one of %s; project roles go in --project-role", slug, strings.Join(api.OrgRoles, ", "))
		}
		out = append(out, api.RoleAssignmentRequest{Role: slug, TemporaryRange: temporary})
	}
	return out, nil
}

// customRoleID finds the id of a custom role by its slug.
func customRoleID(roles []api.Role, slug string) (string, error) {
	for _, r := range roles {
		if r.Slug == slug && !r.BuiltIn && r.ID != nil {
			return *r.ID, nil
		}
	}
	return "", fmt.Errorf("no role %q in this project; `hk roles` lists them", slug)
}

// temporaryRange is a --for value: a count and a unit, as the server's
// temporaryRange takes it.
var temporaryRange = regexp.MustCompile(`^[0-9]+[smhdw]$`)

// checkTemporary refuses a --for value the server would only refuse after a
// round trip.
func checkTemporary(v string) error {
	if v == "" || temporaryRange.MatchString(v) {
		return nil
	}
	return fmt.Errorf("--for takes a count and a unit, such as 30m, 4h or 7d, not %q", v)
}

// untilTime renders when a temporary grant ends: the time of day when that
// is today, the date and the time otherwise.
func untilTime(t time.Time) string {
	t = t.Local()
	now := time.Now()
	if t.YearDay() == now.YearDay() && t.Year() == now.Year() {
		return t.Format("15:04")
	}
	return t.Format("2006-01-02 15:04")
}

// assignmentLabel is a project role in a table: its slug, and when it
// runs out.
func assignmentLabel(r api.RoleAssignment) string {
	return windowLabel(roleLabel(r.Slug()), r)
}

// orgAssignmentLabel is an organization role in a table. Its "member" is
// the organization's own role, not the project role the web UI calls
// developer, so it keeps its slug.
func orgAssignmentLabel(r api.RoleAssignment) string {
	return windowLabel(r.Slug(), r)
}

// windowLabel adds when a role runs out to its label.
func windowLabel(label string, r api.RoleAssignment) string {
	switch {
	case r.Expired:
		return label + " (expired)"
	case r.TemporaryAccessEndTime != nil:
		return label + " (until " + untilTime(*r.TemporaryAccessEndTime) + ")"
	}
	return label
}
