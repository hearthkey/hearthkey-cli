package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newProjectsRestoreCmd(g *globals) *cobra.Command {
	var newSlug string
	cmd := &cobra.Command{
		Use:   "restore PROJECT [--slug NEW_SLUG]",
		Short: "Restore a deleted project (instance admins only)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			p, err := client.RestoreProject(cmd.Context(), args[0], newSlug)
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), p)
			}
			ui.Successf(cmd.OutOrStdout(), "restored %s", p.Slug)
			return nil
		},
	}
	cmd.Flags().StringVar(&newSlug, "slug", "", "new slug, if the old one has been taken since")
	return cmd
}
