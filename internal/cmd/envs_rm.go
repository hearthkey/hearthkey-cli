package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newEnvsRmCmd(g *globals, c *contextFlags) *cobra.Command {
	var confirmSlug string
	cmd := &cobra.Command{
		Use:     "rm ENV --confirm SLUG",
		Aliases: []string{"delete", "remove"},
		Short:   "Delete an environment; identities reading it get environment_not_found at once",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			p, err := g.resolveProject(cmd.Context(), client, c)
			if err != nil {
				return err
			}
			if err := client.DeleteEnvironment(cmd.Context(), p.ref, args[0], confirmSlug); err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"environment": args[0], "deleted": true})
			}
			ui.Successf(cmd.OutOrStdout(), "deleted %s", args[0])
			return nil
		},
	}
	cmd.Flags().StringVar(&confirmSlug, "confirm", "", "the environment's slug, to confirm (required)")
	_ = cmd.MarkFlagRequired("confirm")
	return cmd
}
