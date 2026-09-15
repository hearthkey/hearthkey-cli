package cmd

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newWhoamiCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "whoami",
		Short: "Show the principal behind the stored token",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			if client.Token == "" {
				return errors.New("not logged in; run \"hk login\" (or \"hk init\" on a new server)")
			}
			me, err := client.Me(cmd.Context())
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), me)
			}
			out := cmd.OutOrStdout()
			_, _ = fmt.Fprintln(out, ui.Title.Render(ui.Clean(me.Name))+" "+ui.Muted.Render("at "+g.serverURL()))
			pairs := [][2]string{{"type", me.Type}, {"id", me.ID}}
			if me.Email != "" {
				pairs = append(pairs, [2]string{"email", me.Email})
			}
			if me.ClientID != "" {
				pairs = append(pairs, [2]string{"client id", me.ClientID})
			}
			if len(me.AllowPatterns) > 0 {
				pairs = append(pairs, [2]string{"allow", strings.Join(me.AllowPatterns, ", ")})
			}
			pairs = append(pairs, [2]string{"token expires", me.TokenExpiresAt.Local().Format(time.RFC1123)})
			_, _ = fmt.Fprint(out, ui.KeyValues(pairs))
			return nil
		},
	}
}
