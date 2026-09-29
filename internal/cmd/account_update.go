package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newAccountUpdateCmd(g *globals) *cobra.Command {
	var firstName, lastName, displayName, language string
	cmd := &cobra.Command{
		Use:   "update [--first-name NAME] [--last-name NAME] [--display-name NAME] [--language LOCALE]",
		Short: "Change your name, display name or language",
		Long: `An empty --display-name clears it, so your first and last name are shown
again. --language is one of the web UI's locales and affects the web UI
only; this CLI stays in English.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var req api.UpdateAccountRequest
			if cmd.Flags().Changed("first-name") {
				req.FirstName = &firstName
			}
			if cmd.Flags().Changed("last-name") {
				req.LastName = &lastName
			}
			if cmd.Flags().Changed("display-name") {
				req.DisplayName = &displayName
			}
			if cmd.Flags().Changed("language") {
				req.Locale = &language
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			acct, err := client.UpdateAccount(cmd.Context(), req)
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), acct)
			}
			ui.Successf(cmd.OutOrStdout(), "updated %s", acct.User.Name)
			return nil
		},
	}
	cmd.Flags().StringVar(&firstName, "first-name", "", "first name")
	cmd.Flags().StringVar(&lastName, "last-name", "", "last name")
	cmd.Flags().StringVar(&displayName, "display-name", "", "display name shown instead of your first and last name; an empty string clears it")
	cmd.Flags().StringVar(&language, "language", "", "web UI language code (\"hk account show\" prints the one you have set)")
	return cmd
}
