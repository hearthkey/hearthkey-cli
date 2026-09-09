package cmd

import (
	"errors"
	"net/http"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/config"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newLogoutCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Revoke the session token and forget it",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if g.cfg.Token == "" {
				ui.Successf(cmd.OutOrStdout(), "not logged in")
				return nil
			}
			// A token the server no longer knows is already as good as revoked.
			var apiErr *api.Error
			err := g.client().Logout(cmd.Context())
			if errors.As(err, &apiErr) && apiErr.Status == http.StatusUnauthorized {
				err = nil
			}
			if err != nil {
				return err
			}
			g.cfg.Token = ""
			if err := config.Save(g.cfg); err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]bool{"loggedOut": true})
			}
			ui.Successf(cmd.OutOrStdout(), "logged out of %s", g.serverURL())
			return nil
		},
	}
}
