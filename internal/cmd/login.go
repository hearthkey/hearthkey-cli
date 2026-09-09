package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/config"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newLoginCmd(g *globals) *cobra.Command {
	var creds credentialFlags
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Log in and store the session token",
		Long: `Logs in with an email and password and stores the session token, together
with the server URL, in the config file (mode 0600). Sessions last 12 hours
from last use, up to 30 days.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := creds.resolve(cmd.InOrStdin()); err != nil {
				return err
			}
			sess, err := g.client().Login(cmd.Context(), creds.email, creds.password)
			if err != nil {
				return err
			}
			if err := g.saveSession(sess); err != nil {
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

// saveSession records the token and the server it belongs to, so later
// commands talk to the same server without --server.
func (g *globals) saveSession(sess api.Session) error {
	g.cfg.Server = g.serverURL()
	g.cfg.Token = sess.Token
	return config.Save(g.cfg)
}
