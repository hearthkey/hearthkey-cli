package cmd

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newRolesCmd(g *globals) *cobra.Command {
	c := &contextFlags{}
	var flags searchPageFlags
	cmd := &cobra.Command{
		Use:     "roles",
		Aliases: []string{"role"},
		Short:   "Manage a project's or an organization's roles (lists them when run on its own)",
		Long: `A role is a named list of rules: on a subject (secrets, secret-folders,
environments, member, identity, groups, role, project), these actions are
allowed, or forbidden, wherever the conditions hold. Forbid wins, whichever
role a rule came from.

Every project has the four built-in roles admin, member (shown as
developer), viewer and no-access. They cannot be edited, only hidden, so
that a project offers its own roles instead. A custom role is a JSON
document, written with --file, taken from another role with --from, or
edited in $EDITOR with --edit.

With --org ORG these commands act on an organization's roles: its
built-in admin, member and no-access, which an organization membership
holds and which cannot be changed, and its custom roles, written in the
project grammar and usable in every project it owns. Those show in each
such project's list as read-only organization roles.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return listRoles(cmd, g, c, &flags) },
	}
	c.bindProject(cmd.PersistentFlags())
	c.bindOrg(cmd.PersistentFlags())
	flags.bind(cmd.Flags(), rolesSearch)
	cmd.AddCommand(
		newRolesListCmd(g, c),
		newRolesShowCmd(g, c),
		newRolesCreateCmd(g, c),
		newRolesUpdateCmd(g, c),
		newRolesRmCmd(g, c),
		newRolesHideCmd(g, c, true),
		newRolesHideCmd(g, c, false),
	)
	return cmd
}

func newRolesListCmd(g *globals, c *contextFlags) *cobra.Command {
	var flags searchPageFlags
	cmd := &cobra.Command{
		Use:     "list [--search TEXT] [--limit N] [--cursor CURSOR]",
		Aliases: []string{"ls"},
		Short:   "List the project's roles, built-in ones first",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return listRoles(cmd, g, c, &flags) },
	}
	flags.bind(cmd.Flags(), rolesSearch)
	return cmd
}

// rolesSearch is the role --search usage.
const rolesSearch = "only roles whose name or slug contains TEXT"

func listRoles(cmd *cobra.Command, g *globals, c *contextFlags, f *searchPageFlags) error {
	page, err := f.page.page()
	if err != nil {
		return err
	}
	ctx := cmd.Context()
	client, p, err := g.projectFor(ctx, c)
	if err != nil {
		return err
	}
	res, err := client.ListRoles(ctx, p.in(), f.search, page)
	if err != nil {
		return err
	}
	roles, end := res.Items, endOf("roles", res)
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), end.envelope(roles))
	}
	rows := make([][]string, 0, len(roles))
	for _, r := range roles {
		rows = append(rows, []string{r.Slug, r.Name, roleKind(r, p.org), ruleCount(r), assignedCount(r), hiddenCell(r)})
	}
	_, _ = fmt.Fprintln(cmd.OutOrStdout(), ui.Table([]string{"SLUG", "NAME", "KIND", "RULES", "ASSIGNED", "HIDDEN"}, rows))
	end.hint(cmd, nil)
	return nil
}

// roleKind is a role's KIND: built-in or custom, and on a project's list,
// a custom role its organization defines, which only the organization
// changes. The server marks those by their organization alone (their scope
// is "project", like every role a project can assign); on the
// organization's own list every custom role is its own, so plain custom.
func roleKind(r api.Role, inOrg bool) string {
	switch {
	case r.BuiltIn:
		return "built-in"
	case r.Organization != nil && !inOrg:
		return "org " + r.Organization.Slug
	}
	return "custom"
}

// ruleCount is how many rules a role holds, or a mark when its document is
// not one the CLI can read.
func ruleCount(r api.Role) string {
	rules, err := r.Rules()
	if err != nil {
		return ui.Dim("?")
	}
	return strconv.Itoa(len(rules))
}

func assignedCount(r api.Role) string {
	if r.AssignedCount == 0 {
		return ui.Dim("-")
	}
	return strconv.Itoa(r.AssignedCount)
}

// hiddenCell says whether a role is offered in this project, and who
// decided: a role the instance or the organization hides cannot be shown
// again here.
func hiddenCell(r api.Role) string {
	switch {
	case !r.Hidden:
		return ui.Dim("-")
	case r.HiddenBy != nil && (*r.HiddenBy == "instance" || *r.HiddenBy == "organization"):
		return "hidden (" + *r.HiddenBy + ")"
	}
	return "hidden"
}

// orgRoleHint explains a project's role_not_found for a role the project
// lists but its organization owns: that role is changed only through the
// organization.
func orgRoleHint(ctx context.Context, client *api.Client, p projectRef, slug string, err error) error {
	var apiErr *api.Error
	if p.org || !errors.As(err, &apiErr) || apiErr.Code != api.ErrRoleNotFound {
		return err
	}
	r, lookErr := findRole(ctx, client, p.in(), slug)
	if lookErr != nil || r.Organization == nil {
		return err
	}
	org := ui.Clean(r.Organization.Slug)
	return withHint(err, "The role "+ui.Clean(slug)+" belongs to the organization "+org+", which every project it owns can assign; change it with `hk roles … --org "+org+"`")
}

// findRole finds one of a project's or organization's roles by slug,
// built-ins included, which is how show and --from reach them.
func findRole(ctx context.Context, client *api.Client, in api.Container, slug string) (api.Role, error) {
	roles, err := client.ListRoles(ctx, in, "", api.Page{})
	if err != nil {
		return api.Role{}, err
	}
	for _, r := range roles.Items {
		if r.Slug == slug {
			return r, nil
		}
	}
	where := "this project"
	if in.IsOrganization() {
		where = "this organization"
	}
	return api.Role{}, fmt.Errorf("no role %q in %s; `hk roles` lists them", slug, where)
}
