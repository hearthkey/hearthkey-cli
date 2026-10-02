package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newUsersDisableCmd(g *globals) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "disable USER [-y]",
		Short: "Disable a user's account (asks first unless --yes)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.principalClient(cmd)
			if err != nil {
				return err
			}
			u, err := resolveUser(cmd.Context(), client, args[0])
			if err != nil {
				return err
			}
			if err := confirm(yes, "Disable "+u.Email+"?", "They can no longer sign in until re-enabled; their access and history are kept."); err != nil {
				return err
			}
			status := api.UserDisabled
			updated, err := client.UpdateUser(cmd.Context(), u.ID, api.UpdateUserRequest{Status: &status})
			if err != nil {
				return externalAccountHint(err, client, u)
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), updated)
			}
			ui.Successf(cmd.OutOrStdout(), "disabled %s", updated.Email)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}
