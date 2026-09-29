package cmd

import (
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
		Short:   "Manage who is in a project (lists them when run on its own)",
		Long: `A membership gives a user, a machine identity or a group roles in one
project, each optionally for a while, plus any additional privileges
granted to that member alone. A person can also hold roles through a
group, which the list shows as well.

--project is the only context these commands take: --env on "members
grant" names the environment a rule is about, not one to act in.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return flags.run(cmd, g, c) },
	}
	c.bindProject(cmd.PersistentFlags())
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
	kind   string
	role   string
	search searchPageFlags
}

func (f *memberListFlags) bind(fs *pflag.FlagSet) {
	fs.StringVar(&f.kind, "type", "", "only members of this kind: user, identity or group")
	fs.StringVar(&f.role, "role", "", "only members holding the role SLUG, directly or through a group")
	f.search.bind(fs, "only members whose name, email or group slug contains TEXT")
}

func newMembersListCmd(g *globals, c *contextFlags) *cobra.Command {
	var flags memberListFlags
	cmd := &cobra.Command{
		Use:     "list [--type user|identity|group] [--role SLUG] [--search TEXT] [--limit N] [--cursor CURSOR]",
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
	ctx := cmd.Context()
	client, p, err := g.projectFor(ctx, c)
	if err != nil {
		return err
	}
	filter := api.MembershipFilter{Type: api.PrincipalType(f.kind), Search: f.search.search, Role: normalizeRoleSlug(f.role)}
	res, err := client.ListMemberships(ctx, p.ref, filter, page)
	if err != nil {
		return err
	}
	members, end := res.Items, endOf("memberships", res)
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), end.envelope(members))
	}
	rows := make([][]string, 0, len(members))
	for _, m := range members {
		rows = append(rows, []string{string(m.Subject.Type), memberListName(m), memberRoles(m), memberPrivileges(m), memberVia(m)})
	}
	_, _ = fmt.Fprintln(cmd.OutOrStdout(), ui.Table([]string{"TYPE", "NAME", "ROLES", "PRIVILEGES", "VIA"}, rows))
	end.hint(cmd, nil)
	return nil
}

// memberListName is the NAME column: what Membership.Name reports, except
// for a user who has not accepted their invitation yet, whose name is still
// empty; PersonRef.DisplayName says so rather than showing the email, which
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

// memberVia says how the member comes by their roles. A group's own
// membership is neither direct nor through anything.
func memberVia(m api.Membership) string {
	if m.Subject.Type == api.PrincipalGroup {
		return ui.Dim("-")
	}
	var parts []string
	if len(m.Roles) > 0 {
		parts = append(parts, "direct")
	}
	for _, via := range m.ViaGroups {
		parts = append(parts, "group "+via.Slug)
	}
	if len(parts) == 0 {
		return ui.Dim("-")
	}
	return strings.Join(parts, ", ")
}
