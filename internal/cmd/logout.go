package cmd

import (
	"errors"
	"fmt"
	"net/http"
	"os"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

// newLogoutCmd revokes and forgets the stored session for the resolved
// server. Credentials that come from the environment are the environment's
// business: a machine identity has no session to revoke (and is not logged
// in just to log out again), and HEARTHKEY_TOKEN is left as it is.
func newLogoutCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Revoke the stored session token and forget it",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			server := g.serverURL()
			if id, secret := identityCredentials(); id != "" || secret != "" {
				if g.json() {
					return ui.JSON(cmd.OutOrStdout(), map[string]any{"loggedOut": false, "reason": "identity credentials come from the environment"})
				}
				ui.Successf(cmd.OutOrStdout(), "credentials come from HEARTHKEY_CLIENT_ID and HEARTHKEY_CLIENT_SECRET; there is no session to log out of")
				return nil
			}
			token, err := g.store.Get(server)
			if err != nil {
				return err
			}
			if token == "" {
				if g.json() {
					return ui.JSON(cmd.OutOrStdout(), map[string]any{"loggedOut": false, "reason": "not logged in"})
				}
				ui.Successf(cmd.OutOrStdout(), "not logged in")
				return nil
			}
			// A token the server no longer knows is already as good as revoked.
			var apiErr *api.Error
			err = api.New(server, token).Logout(cmd.Context())
			if errors.As(err, &apiErr) && apiErr.Status == http.StatusUnauthorized {
				err = nil
			}
			if err != nil {
				return err
			}
			if err := g.store.Delete(server); err != nil {
				return err
			}
			if os.Getenv("HEARTHKEY_TOKEN") != "" {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), ui.Muted.Render("HEARTHKEY_TOKEN is still set in this shell and was left alone; unset it to stop using it"))
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"loggedOut": true})
			}
			ui.Successf(cmd.OutOrStdout(), "logged out of %s", server)
			return nil
		},
	}
}
