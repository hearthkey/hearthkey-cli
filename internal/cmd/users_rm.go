package cmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newUsersRmCmd(g *globals) *cobra.Command {
	var confirmEmail string
	cmd := &cobra.Command{
		Use:     "rm USER --confirm EMAIL",
		Aliases: []string{"delete", "remove"},
		Short:   "Anonymise a user permanently (needs --confirm EMAIL)",
		Long: `Anonymises the account, removes its memberships and its photo, and keeps
its history as "Deleted user". This cannot be undone. For off-boarding
someone who may come back, use "hk users disable" instead.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.principalClient(cmd)
			if err != nil {
				return err
			}
			u, err := resolveUser(cmd.Context(), client, args[0])
			if err != nil {
				return err
			}
			if !g.json() {
				out := cmd.OutOrStdout()
				email := ui.Clean(u.Email)
				_, _ = fmt.Fprintln(out, "Deleting "+email+" anonymises the account, removes its memberships and photo, and keeps its history as \"Deleted user\". This cannot be undone.")
				disable := "hk users disable " + email
				if org := client.Organization(); org != "" {
					disable += " --org " + ui.Clean(org)
				}
				_, _ = fmt.Fprintln(out, "For off-boarding someone who may come back, use `"+disable+"` instead.")
			}
			switch {
			case confirmEmail == "":
				return errors.New("give --confirm EMAIL, matching the user's email exactly")
			case confirmEmail != u.Email:
				return fmt.Errorf("--confirm %q does not match %s", confirmEmail, ui.Clean(u.Email))
			}
			if err := client.DeleteUser(cmd.Context(), u.ID, confirmEmail); err != nil {
				return externalAccountHint(err, client, u)
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"id": u.ID, "email": u.Email, "deleted": true})
			}
			ui.Successf(cmd.OutOrStdout(), "deleted %s", u.Email)
			return nil
		},
	}
	cmd.Flags().StringVar(&confirmEmail, "confirm", "", "the user's email, to confirm permanent deletion")
	return cmd
}
