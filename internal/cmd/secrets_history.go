package cmd

import (
	"fmt"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newSecretsHistoryCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "history KEY",
		Short: "Show who wrote each version and when",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			h, err := client.SecretVersions(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), h)
			}
			rows := make([][]string, 0, len(h.Versions))
			for _, v := range h.Versions {
				by := v.CreatedByName
				if by == "" {
					by = ui.Dim("(deleted " + v.CreatedBy.Type + ")")
				}
				rows = append(rows, []string{strconv.Itoa(v.Version), by, v.CreatedBy.Type, v.CreatedAt.Local().Format(time.RFC1123)})
			}
			out := cmd.OutOrStdout()
			_, _ = fmt.Fprintln(out, ui.Title.Render(ui.Clean(h.Key))+" "+ui.Muted.Render(fmt.Sprintf("current version %d", h.CurrentVersion)))
			_, _ = fmt.Fprintln(out, ui.Table([]string{"VERSION", "BY", "TYPE", "WHEN"}, rows))
			return nil
		},
	}
}
