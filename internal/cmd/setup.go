package cmd

import (
	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newSetupCmd(g *globals) *cobra.Command {
	var creds credentialFlags
	var name string
	cmd := &cobra.Command{
		Use:   "setup",
		Short: "Create the admin user on a fresh server and log in",
		Long: `Creates the first (admin) user on a server that has none yet, then stores
the returned session token in the config file. The server refuses a second setup.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var extra []*huh.Input
			if name == "" && !cmd.Flags().Changed("name") {
				extra = append(extra, huh.NewInput().Title("Display name").Description("Optional").Value(&name))
			}
			if err := creds.resolve(cmd.InOrStdin(), extra...); err != nil {
				return err
			}
			sess, err := g.client().Setup(cmd.Context(), api.SetupRequest{Email: creds.email, Password: creds.password, DisplayName: name})
			if err != nil {
				return err
			}
			if err := g.saveSession(sess); err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), sess.User)
			}
			ui.Successf(cmd.OutOrStdout(), "created %s and logged in to %s", sess.User.Email, g.serverURL())
			return nil
		},
	}
	creds.bind(cmd.Flags())
	cmd.Flags().StringVar(&name, "name", "", "display name (prompted when omitted)")
	return cmd
}
