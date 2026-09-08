package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
	"github.com/hearthkey/hearthkey-cli/internal/version"
)

func newVersionCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Show CLI build information",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			info := map[string]string{
				"version": version.Version,
				"commit":  version.Commit,
				"date":    version.Date,
				"go":      version.GoVersion(),
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), info)
			}
			cmd.Print(ui.Table(
				[]string{"Version", "Commit", "Built", "Go"},
				[][]string{{info["version"], info["commit"], info["date"], info["go"]}},
			) + "\n")
			return nil
		},
	}
}
