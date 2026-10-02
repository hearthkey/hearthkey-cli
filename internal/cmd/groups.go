package cmd

import (
	"context"
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newGroupsCmd(g *globals) *cobra.Command {
	var flags searchPageFlags
	cmd := &cobra.Command{
		Use:     "groups",
		Aliases: []string{"group"},
		Short:   "Manage groups of users and identities (lists them when run on its own)",
		Long: `A group holds users and identities and, optionally, one instance role that
everyone in it holds. It also reaches whatever projects it has been given a
role in, shown by "hk groups show". Run without a subcommand, this lists them.

With --org ORG these commands act on an organization's own groups, which
hold its people and identities and its external members, reach only its
projects, and have no instance role. A user an organization owns acts on
that organization by default.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return listGroups(cmd, g, &flags) },
	}
	bindPrincipalOrg(cmd.PersistentFlags())
	flags.bind(cmd.Flags(), groupsSearch)
	cmd.AddCommand(
		newGroupsListCmd(g),
		newGroupsShowCmd(g),
		newGroupsCreateCmd(g),
		newGroupsUpdateCmd(g),
		newGroupsAddCmd(g),
		newGroupsRemoveCmd(g),
		newGroupsRmCmd(g),
		newGroupsTransferCmd(g),
	)
	return cmd
}

func newGroupsListCmd(g *globals) *cobra.Command {
	var flags searchPageFlags
	cmd := &cobra.Command{
		Use:     "list [--search TEXT] [--limit N] [--cursor CURSOR]",
		Aliases: []string{"ls"},
		Short:   "List groups with their instance role and member count",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return listGroups(cmd, g, &flags) },
	}
	flags.bind(cmd.Flags(), groupsSearch)
	return cmd
}

// groupsSearch is the group --search usage.
const groupsSearch = "only groups whose name or slug contains TEXT"

func listGroups(cmd *cobra.Command, g *globals, f *searchPageFlags) error {
	page, err := f.page.page()
	if err != nil {
		return err
	}
	client, err := g.principalClient(cmd)
	if err != nil {
		return err
	}
	res, err := client.ListGroups(cmd.Context(), f.search, page)
	if err != nil {
		return err
	}
	list, end := res.Items, endOf("groups", res)
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), end.envelope(list))
	}
	rows := make([][]string, 0, len(list))
	for _, group := range list {
		rows = append(rows, []string{group.Name, group.Slug, orgCell(group.Organization), instanceRoleCell(group.InstanceRole), strconv.Itoa(group.MemberCount)})
	}
	_, _ = fmt.Fprintln(cmd.OutOrStdout(), ui.Table([]string{"NAME", "SLUG", "ORG", "INSTANCE ROLE", "MEMBERS"}, rows))
	end.hint(cmd, nil)
	return nil
}

// instanceRoleCell renders a group's instance role, or a placeholder when it
// holds none.
func instanceRoleCell(role *api.InstanceRole) string {
	if role == nil || *role == "" {
		return ui.Dim("none")
	}
	return string(*role)
}

// resolveGroup finds a group by slug or id: GROUP is documented as a slug,
// but an id always works too, as it does for PROJECT and IDENTITY.
func resolveGroup(ctx context.Context, client *api.Client, ref string) (api.Group, error) {
	list, err := client.ListGroups(ctx, "", api.Page{})
	if err != nil {
		return api.Group{}, err
	}
	for _, group := range list.Items {
		if group.Slug == ref || group.ID == ref {
			return group, nil
		}
	}
	lister := "hk groups"
	if org := client.Organization(); org != "" {
		lister += " --org " + org
	}
	return api.Group{}, fmt.Errorf("no group %q; %q lists them", ref, lister)
}
