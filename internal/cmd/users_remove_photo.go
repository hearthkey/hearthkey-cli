package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newUsersRemovePhotoCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "remove-photo USER",
		Short: "Remove a user's profile photo",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := instanceOnly(cmd, "Removing a photo"); err != nil {
				return err
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			u, err := resolveUser(cmd.Context(), client, args[0])
			if err != nil {
				return err
			}
			if err := client.RemoveUserPhoto(cmd.Context(), u.ID); err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"id": u.ID, "email": u.Email, "removed": true})
			}
			ui.Successf(cmd.OutOrStdout(), "removed %s's photo", u.Email)
			return nil
		},
	}
}
