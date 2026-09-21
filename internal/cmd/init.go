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
	var firstName, lastName string
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Set up a fresh server: create the admin account and log in",
		Long: `Opens the web UI on a server that has no users yet, where you create the
admin account and approve this terminal; the CLI is then logged in and
remembers the server. Refuses to run once an account exists.

Pass --email with --password-stdin (or --password) to create the account
from the terminal instead, for headless installs; --first-name and
--last-name are required then, and prompted for when omitted.`,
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

			var sess api.Session
			if withPassword {
				var extra []*huh.Input
				if firstName == "" {
					extra = append(extra, huh.NewInput().Title("First name").Value(&firstName).Validate(notBlank("first name")))
				}
				if lastName == "" {
					extra = append(extra, huh.NewInput().Title("Last name").Value(&lastName).Validate(notBlank("last name")))
				}
				if err := creds.resolve(cmd.InOrStdin(), extra...); err != nil {
					return err
				}
				sess, err = client.Setup(cmd.Context(), api.SetupRequest{Email: creds.email, Password: creds.password, FirstName: firstName, LastName: lastName})
			} else {
				if cmd.Flags().Changed("first-name") || cmd.Flags().Changed("last-name") {
					return errors.New("--first-name and --last-name only apply with --email; the browser asks for the name")
				}
				sess, err = g.browserLogin(cmd.Context(), cmd.ErrOrStderr(), browserLoginOptions{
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
	cmd.Flags().StringVar(&firstName, "first-name", "", "first name, with --email (prompted when omitted)")
	cmd.Flags().StringVar(&lastName, "last-name", "", "last name, with --email (prompted when omitted)")
	return cmd
}
