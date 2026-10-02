package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newOrgsLeaveCmd(g *globals) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "leave ORG",
		Short: "Leave an organization (asks first unless --yes)",
		Long: `Removes your own organization membership, and with it the roles it gave
you in its projects. A user the organization owns cannot leave it, and its
last admin cannot either.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ref := args[0]
			if err := confirm(yes, "Leave "+ref+"?", "You lose its roles, and the project roles it gave you."); err != nil {
				return err
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			if err := client.LeaveOrganization(cmd.Context(), ref); err != nil {
				return orgHint(err, ref)
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"organization": ref, "left": true})
			}
			ui.Successf(cmd.OutOrStdout(), "left %s", ref)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}
