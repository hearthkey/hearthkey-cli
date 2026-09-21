package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newLoginCmd(g *globals) *cobra.Command {
	var creds credentialFlags
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Log in through the browser and store the session token",
		Long: `Prints a link to the web UI and a short code. Open the link, log in there,
type the code to approve this terminal, and the CLI continues on its own.
The session token and the server URL are stored in the config file (mode
0600). Sessions last 12 hours from last use, up to 30 days.

Pass --email with --password-stdin (or --password) to log in with a password
directly, for scripts. On a server with no users yet, run "hk init" first.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var sess api.Session
			var err error
			if creds.email != "" || creds.password != "" || creds.passwordStdin {
				if err := g.allowCredential("a password is being sent"); err != nil {
					return err
				}
				if err := creds.resolve(cmd.InOrStdin()); err != nil {
					return err
				}
				var res api.LoginResult
				if res, err = api.New(g.serverURL(), "").Login(cmd.Context(), creds.email, creds.password); err == nil {
					sess = res.Session
				}
			} else {
				sess, err = g.browserLogin(cmd.Context(), cmd.ErrOrStderr(), browserLoginOptions{})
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
			ui.Successf(cmd.OutOrStdout(), "logged in to %s as %s", g.serverURL(), sess.User.Email)
			return nil
		},
	}
	creds.bind(cmd.Flags())
	return cmd
}
