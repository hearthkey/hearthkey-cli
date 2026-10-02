package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newMembersRevokeCmd(g *globals, c *contextFlags) *cobra.Command {
	var who principalFlags
	var yes bool
	cmd := &cobra.Command{
		Use:   "revoke (--user USER | --identity IDENTITY | --group GROUP) SLUG",
		Short: "Take back one additional privilege (asks first unless --yes)",
		Long: `Removes the privilege SLUG from this membership. The member keeps
whatever their roles give them.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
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
			if err := confirm(yes, "Revoke "+args[0]+" from "+name+"?", "The rules it granted stop applying at once."); err != nil {
				return err
			}
			if err := client.DeletePrivilege(ctx, p.in(), member.ID, args[0]); err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"slug": args[0], "membership": member.ID, "revoked": true})
			}
			ui.Successf(cmd.OutOrStdout(), "revoked %s from %s in %s", args[0], name, p.label)
			return nil
		},
	}
	who.bind(cmd.Flags())
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}
