package cmd

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newMembersCmd(g *globals) *cobra.Command {
	c := &contextFlags{}
	var flags memberListFlags
	cmd := &cobra.Command{
		Use:     "members",
		Aliases: []string{"member"},
		Short:   "Manage who is in a project or an organization (lists them when run on its own)",
		Long: `A membership gives a user, a machine identity or a group roles in one
project, each optionally for a while, plus any additional privileges
granted to that member alone. A person can also hold roles through a
group, which the list shows as well.

With --org ORG these commands act on an organization's memberships
instead. Those hold an organization role (admin, member or no-access) and,
with --project-role, project roles that apply in every project the
organization owns; a project's list shows those as inherited rows, which
are changed through the organization, never the project.

--project or --org is the only context these commands take: --env on
"members grant" names the environment a rule is about, not one to act in.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return flags.run(cmd, g, c) },
	}
	c.bindProject(cmd.PersistentFlags())
	c.bindOrg(cmd.PersistentFlags())
	flags.bind(cmd.Flags())
	cmd.AddCommand(
		newMembersListCmd(g, c),
		newMembersAddCmd(g, c),
		newMembersSetRolesCmd(g, c),
		newMembersRmCmd(g, c),
		newMembersGrantCmd(g, c),
		newMembersPrivilegesCmd(g, c),
		newMembersRevokeCmd(g, c),
	)
	return cmd
}

// memberListFlags are shared by "hk members" and "hk members list".
type memberListFlags struct {
	kind     string
	role     string
	external bool
	search   searchPageFlags
}

func (f *memberListFlags) bind(fs *pflag.FlagSet) {
	fs.StringVar(&f.kind, "type", "", "only members of this kind: user, identity or group")
	fs.StringVar(&f.role, "role", "", "only members holding the role SLUG, directly or through a group")
	fs.BoolVar(&f.external, "external", false, "with --org: only its external members (--external=false: only its own principals)")
	f.search.bind(fs, "only members whose name, email or group slug contains TEXT")
}

func newMembersListCmd(g *globals, c *contextFlags) *cobra.Command {
	var flags memberListFlags
	cmd := &cobra.Command{
		Use:     "list [--type user|identity|group] [--role SLUG] [--external[=false]] [--search TEXT] [--limit N] [--cursor CURSOR]",
		Aliases: []string{"ls"},
		Short:   "List the project's members, their roles and their privileges",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return flags.run(cmd, g, c) },
	}
	flags.bind(cmd.Flags())
	return cmd
}

func (f *memberListFlags) run(cmd *cobra.Command, g *globals, c *contextFlags) error {
	switch api.PrincipalType(f.kind) {
	case "", api.PrincipalUser, api.PrincipalIdentity, api.PrincipalGroup:
	default:
		return fmt.Errorf("--type takes user, identity or group, not %q", f.kind)
	}
	page, err := f.search.page.page()
	if err != nil {
		return err
	}
	if cmd.Flags().Changed("external") && c.org == "" {
		return errors.New("only an organization's member list tells external members apart: add --org ORG to use --external")
	}
	ctx := cmd.Context()
	client, p, err := g.projectFor(ctx, c)
	if err != nil {
		return err
	}
	role := normalizeRoleSlug(f.role)
	if p.org {
		role = f.role
	}
	filter := api.MembershipFilter{Type: api.PrincipalType(f.kind), Search: f.search.search, Role: role}
	if cmd.Flags().Changed("external") {
		filter.External = &f.external
	}
	res, err := client.ListMemberships(ctx, p.in(), filter, page)
	if err != nil {
		return err
	}
	members, end := res.Items, endOf("memberships", res)
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), end.envelope(members))
	}
	rows := make([][]string, 0, len(members))
	headers := []string{"TYPE", "NAME", "ROLES", "PRIVILEGES", "VIA", "INHERITED"}
	if p.org {
		headers = []string{"TYPE", "NAME", "ROLES", "PROJECT ROLES", "PRIVILEGES", "VIA", "EXTERNAL"}
	}
	for _, m := range members {
		if p.org {
			rows = append(rows, []string{string(m.Subject.Type), memberListName(m), orgMemberRoles(m), projectRolesCell(m.ProjectRoles),
				memberPrivileges(m), memberVia(m), yesOrDash(m.External)})
			continue
		}
		rows = append(rows, []string{string(m.Subject.Type), memberListName(m), memberRoles(m), memberPrivileges(m), memberVia(m), yesOrDash(m.Inherited)})
	}
	_, _ = fmt.Fprintln(cmd.OutOrStdout(), ui.Table(headers, rows))
	end.hint(cmd, nil)
	return nil
}

// yesOrDash is a flag column: "yes", or a muted dash for no.
func yesOrDash(b bool) string {
	if b {
		return "yes"
	}
	return ui.Dim("-")
}

// orgMemberRoles is the ROLES column of an organization's member list:
// the organization roles held directly and through groups, which keep
// their own names.
func orgMemberRoles(m api.Membership) string {
	var labels []string
	seen := map[string]bool{}
	for _, r := range m.Roles {
		if label := orgAssignmentLabel(r); !seen[label] {
			seen[label] = true
			labels = append(labels, label)
		}
	}
	for _, via := range m.ViaGroups {
		for _, slug := range via.Roles {
			if !seen[slug] {
				seen[slug] = true
				labels = append(labels, slug)
			}
		}
	}
	if len(labels) == 0 {
		return ui.Dim("none")
	}
	return strings.Join(labels, ", ")
}

// projectRolesCell is the project roles an organization membership holds in
// every project the organization owns.
func projectRolesCell(roles []api.RoleAssignment) string {
	if len(roles) == 0 {
		return ui.Dim("-")
	}
	labels := make([]string, 0, len(roles))
	for _, r := range roles {
		labels = append(labels, assignmentLabel(r))
	}
	return strings.Join(labels, ", ")
}

// memberListName is the NAME column: what Membership.Name reports, except
// for a user who has not accepted their invitation yet, whose name is still
// empty; UserRef.DisplayName says so rather than showing the email, which
// this table has no column for.
func memberListName(m api.Membership) string {
	if m.User != nil {
		return m.User.DisplayName()
	}
	return m.Name()
}

// memberRoles is everything the member holds: their own roles and the ones
// a group gives them.
func memberRoles(m api.Membership) string {
	var labels []string
	seen := map[string]bool{}
	for _, r := range m.Roles {
		label := assignmentLabel(r)
		if !seen[label] {
			seen[label] = true
			labels = append(labels, label)
		}
	}
	for _, via := range m.ViaGroups {
		for _, slug := range via.Roles {
			if label := roleLabel(slug); !seen[label] {
				seen[label] = true
				labels = append(labels, label)
			}
		}
	}
	if len(labels) == 0 {
		return ui.Dim("none")
	}
	return strings.Join(labels, ", ")
}

func memberPrivileges(m api.Membership) string {
	if m.PrivilegeCount == 0 {
		return ui.Dim("-")
	}
	return strconv.Itoa(m.PrivilegeCount)
}

// memberVia says how the member comes by their roles: directly, through a
// group, or, on a project's inherited row, through the project's
// organization ("org acme", or "org acme, group platform" for a group's
// organization membership). A group's own membership is neither direct nor
// through anything, unless it is inherited.
func memberVia(m api.Membership) string {
	org := ""
	if m.Inherited && m.Organization != nil {
		org = "org " + m.Organization.Slug
	}
	if m.Subject.Type == api.PrincipalGroup {
		if org != "" {
			return org
		}
		return ui.Dim("-")
	}
	var parts []string
	if len(m.Roles) > 0 {
		if org != "" {
			parts = append(parts, org)
		} else {
			parts = append(parts, "direct")
		}
	}
	for _, via := range m.ViaGroups {
		if via.Organization != nil {
			parts = append(parts, "org "+via.Organization.Slug+", group "+via.Slug)
		} else {
			parts = append(parts, "group "+via.Slug)
		}
	}
	if len(parts) == 0 {
		return ui.Dim("-")
	}
	// A part that names an organization and a group has a comma of its own,
	// so the parts are then told apart with semicolons.
	sep := ", "
	for _, part := range parts {
		if strings.Contains(part, ", ") {
			sep = "; "
		}
	}
	return strings.Join(parts, sep)
}
