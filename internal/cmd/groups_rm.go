package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newGroupsRmCmd(g *globals) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "rm GROUP",
		Aliases: []string{"delete"},
		Short:   "Delete a group, after listing the projects that will lose it (asks first unless --yes)",
		Long: `Deleting a group takes its instance role and its project access away from
everyone in it who does not also hold that access another way. "hk groups
remove" is the separate command for taking members out without deleting the
group itself.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.principalClient(cmd)
			if err != nil {
				return err
			}
			group, err := resolveGroup(cmd.Context(), client, args[0])
			if err != nil {
				return err
			}
			detail, err := client.GetGroup(cmd.Context(), group.ID)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if !g.json() && len(detail.Projects) > 0 {
				_, _ = fmt.Fprintln(out, "This removes "+group.Slug+"'s access from:")
				_, _ = fmt.Fprintln(out, ui.Table([]string{"PROJECT", "ROLES", "VIA"}, projectRows(detail.Projects)))
			}
			if err := confirm(yes, "Delete "+group.Slug+"?", "Its members keep any access they hold another way."); err != nil {
				return err
			}
			if err := client.DeleteGroup(cmd.Context(), group.ID); err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(out, map[string]any{"id": group.ID, "slug": group.Slug, "deleted": true})
			}
			ui.Successf(out, "deleted %s", group.Slug)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}
