package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newStatusCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show the server's version and health",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			st, err := api.New(g.serverURL(), "").Status(cmd.Context())
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), st)
			}
			out := cmd.OutOrStdout()
			_, _ = fmt.Fprintln(out, ui.Title.Render(ui.Clean(st.Name))+" "+ui.Muted.Render("at "+g.serverURL()))
			_, _ = fmt.Fprint(out, ui.KeyValues([][2]string{
				{"version", st.Version},
				{"commit", st.Commit},
				{"built", st.Date},
				{"uptime", st.Uptime},
				{"database", ui.Status(st.Database)},
				{"web ui", webUIDescription(st)},
				{"data key", fmt.Sprintf("v%d", st.DataKeyVersion)},
			}))
			if st.SetupRequired {
				_, _ = fmt.Fprintln(out, ui.Muted.Render("no admin user yet; run \"hk init\""))
			}
			return nil
		},
	}
}

func webUIDescription(st api.Status) string {
	if st.WebURL != "" {
		return "external at " + st.WebURL
	}
	return st.UI
}
