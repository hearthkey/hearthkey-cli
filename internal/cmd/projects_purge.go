package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newProjectsPurgeCmd(g *globals) *cobra.Command {
	var confirmSlug string
	cmd := &cobra.Command{
		Use:   "purge PROJECT --confirm SLUG",
		Short: "Permanently destroy a deleted project's ciphertext (instance admins only)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			if err := client.PurgeProject(cmd.Context(), args[0], confirmSlug); err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"project": args[0], "purged": true})
			}
			ui.Successf(cmd.OutOrStdout(), "purged %s", args[0])
			return nil
		},
	}
	cmd.Flags().StringVar(&confirmSlug, "confirm", "", "the project's slug, to confirm (required)")
	_ = cmd.MarkFlagRequired("confirm")
	return cmd
}
