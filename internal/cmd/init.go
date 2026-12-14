package cmd

import (
	"errors"
	"fmt"
	"os"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newInitCmd(g *globals) *cobra.Command {
	var creds credentialFlags
	var firstName, lastName, setupToken string
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Set up a fresh server: create the admin account and log in",
		Long: `Opens the web UI on a server that has no users yet, where you create the
admin account and approve this terminal; the CLI is then logged in, and
the server becomes the default when none is set yet. Refuses to run once an
account exists.

Pass --email with --password-stdin (or --password) to create the account
from the terminal instead, for headless installs; --first-name and
--last-name are required then, and prompted for when omitted.

A server started with HEARTHKEY_REQUIRE_SETUP_TOKEN also asks for the token
it derived from its root key: pass it as --setup-token or in
HEARTHKEY_SETUP_TOKEN, or let the browser flow ask for it on the page.
"hearthkey-server -setup-token" prints it, and so does the server's log
while the instance is unclaimed.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			withPassword := creds.email != "" || creds.password != "" || creds.passwordStdin
			if withPassword {
				if err := g.allowCredential("a password is being sent"); err != nil {
					return err
				}
			}
			client := api.New(g.serverURL(), "")
			st, err := client.Status(cmd.Context())
			if err != nil {
				return err
			}
			if !st.SetupRequired {
				return fmt.Errorf("already set up: run \"hk login\" for %s", g.serverURL())
			}

			if setupToken == "" {
				setupToken = os.Getenv("HEARTHKEY_SETUP_TOKEN")
			}

			var sess api.Session
			if withPassword {
				var extra []*huh.Input
				if firstName == "" {
					extra = append(extra, huh.NewInput().Title("First name").Value(&firstName).Validate(notBlank("first name")))
				}
				if lastName == "" {
					extra = append(extra, huh.NewInput().Title("Last name").Value(&lastName).Validate(notBlank("last name")))
				}
				// Ask for the token only where the server says it wants one,
				// and say where to find it rather than letting the server
				// refuse a password that has already been typed.
				if st.SetupTokenRequired && setupToken == "" {
					if !interactive() {
						return errors.New("this server asks for a setup token: pass --setup-token or set HEARTHKEY_SETUP_TOKEN (\"hearthkey-server -setup-token\" prints it)")
					}
					extra = append(extra, huh.NewInput().Title("Setup token").Value(&setupToken).Validate(notBlank("setup token")))
				}
				if err := creds.resolve(cmd.InOrStdin(), extra...); err != nil {
					return err
				}
				sess, err = client.Setup(cmd.Context(), api.SetupRequest{
					Email:      creds.email,
					Password:   creds.password,
					FirstName:  firstName,
					LastName:   lastName,
					SetupToken: setupToken,
				})
			} else {
				if cmd.Flags().Changed("first-name") || cmd.Flags().Changed("last-name") {
					return errors.New("--first-name and --last-name only apply with --email; the browser asks for the name")
				}
				if cmd.Flags().Changed("setup-token") {
					return errors.New("--setup-token only applies with --email; the setup page asks for it")
				}
				headline := "This server has no admin account yet. Open this link to create it and log in:"
				if st.SetupTokenRequired {
					headline = "This server has no admin account yet. Open this link to create it and log in;\nthe page also asks for the setup token, which is in the server's start-up log:"
				}
				sess, err = g.browserLogin(cmd.Context(), cmd.ErrOrStderr(), browserLoginOptions{headline: headline})
			}
			if err != nil {
				return err
			}
			if err := g.saveSession(cmd, sess); err != nil {
				return err
			}
			if g.json() {
				err = ui.JSON(cmd.OutOrStdout(), sess.User)
			} else {
				ui.Successf(cmd.OutOrStdout(), "set up %s and logged in as %s", g.serverURL(), sess.User.Email)
			}
			g.defaultServerHint(cmd)
			return err
		},
	}
	creds.bind(cmd.Flags())
	cmd.Flags().StringVar(&firstName, "first-name", "", "first name, with --email (prompted when omitted)")
	cmd.Flags().StringVar(&lastName, "last-name", "", "last name, with --email (prompted when omitted)")
	cmd.Flags().StringVar(&setupToken, "setup-token", "", "setup token, with --email, where the server asks for one (or HEARTHKEY_SETUP_TOKEN)")
	return cmd
}
