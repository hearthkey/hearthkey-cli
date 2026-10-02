package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newMembersRmCmd(g *globals, c *contextFlags) *cobra.Command {
	var who principalFlags
	var yes bool
	cmd := &cobra.Command{
		Use:     "rm (--user USER | --identity IDENTITY | --group GROUP)",
		Aliases: []string{"delete", "remove"},
		Short:   "Remove a member from the project or organization (asks first unless --yes)",
		Long: `Removes the membership, its roles and its additional privileges. Roles
held through a group stay: leave the group to lose those. A project or an
organization keeps at least one admin, so the last one cannot be removed.
A user the organization owns keeps their home membership; removing them
from it is "hk users rm --org".`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			client, p, err := g.projectFor(ctx, c)
			if err != nil {
				return err
			}
			resolved, err := who.resolve(ctx, client, p.in())
			if err != nil {
				return err
			}
			member, err := findMembership(ctx, client, p.in(), resolved)
			if err != nil {
				return err
			}
			name := memberName(member, resolved)
			if err := confirm(yes, "Remove "+name+" from "+p.label+"?", "Their roles and additional privileges in this project go with them."); err != nil {
				return err
			}
			if err := client.DeleteMembership(ctx, p.in(), member.ID); err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"id": member.ID, "subject": member.Subject, "removed": true})
			}
			ui.Successf(cmd.OutOrStdout(), "removed %s from %s", name, p.label)
			return nil
		},
	}
	who.bind(cmd.Flags())
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}
