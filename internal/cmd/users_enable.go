package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newUsersEnableCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "enable USER",
		Short: "Re-enable a disabled user's account",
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
			status := api.UserActive
			updated, err := client.UpdateUser(cmd.Context(), u.ID, api.UpdateUserRequest{Status: &status})
			if err != nil {
				return externalAccountHint(err, client, u)
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), updated)
			}
			ui.Successf(cmd.OutOrStdout(), "enabled %s", updated.Email)
			return nil
		},
	}
}
