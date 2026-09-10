package cmd

import (
	"errors"
	"fmt"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newInitCmd(g *globals) *cobra.Command {
	var creds credentialFlags
	var name string
	var noBrowser bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Set up a fresh server: create the admin account and log in",
		Long: `Opens the web UI on a server that has no users yet, where you create the
admin account and approve this terminal; the CLI is then logged in and
remembers the server. Refuses to run once an account exists.

Pass --email with --password-stdin (or --password) to create the account
from the terminal instead, for headless installs.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client := api.New(g.serverURL(), "")
			st, err := client.Status(cmd.Context())
			if err != nil {
				return err
			}
			if !st.SetupRequired {
				return fmt.Errorf("%s is already set up; run \"hk login\"", g.serverURL())
			}

			var sess api.Session
			if creds.email != "" || creds.password != "" || creds.passwordStdin {
				var extra []*huh.Input
				if name == "" && !cmd.Flags().Changed("name") {
					extra = append(extra, huh.NewInput().Title("Display name").Description("Optional").Value(&name))
				}
				if err := creds.resolve(cmd.InOrStdin(), extra...); err != nil {
					return err
				}
				sess, err = client.Setup(cmd.Context(), api.SetupRequest{Email: creds.email, Password: creds.password, DisplayName: name})
			} else {
				if cmd.Flags().Changed("name") {
					return errors.New("--name only applies with --email; the browser asks for the name")
				}
				sess, err = g.browserLogin(cmd.Context(), cmd.ErrOrStderr(), cmd.InOrStdin(), browserLoginOptions{
					open:     !noBrowser,
					headline: "This server has no admin account yet. Open this link to create it and log in:",
				})
			}
			if err != nil {
				return err
			}
			if err := g.saveSession(cmd, sess); err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), sess.User)
			}
			ui.Successf(cmd.OutOrStdout(), "set up %s and logged in as %s", g.serverURL(), sess.User.Email)
			return nil
		},
	}
	creds.bind(cmd.Flags())
	cmd.Flags().StringVar(&name, "name", "", "display name, with --email (prompted when omitted)")
	cmd.Flags().BoolVar(&noBrowser, "no-browser", false, "print the link without opening a browser")
	return cmd
}
