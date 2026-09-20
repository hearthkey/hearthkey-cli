package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newEnvsCreateCmd(g *globals, c *contextFlags) *cobra.Command {
	var name string
	var position int
	cmd := &cobra.Command{
		Use:   "create SLUG [--name NAME] [--position N]",
		Short: "Add an environment to a project",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			p, err := g.resolveProject(cmd.Context(), client, c)
			if err != nil {
				return err
			}
			var pos *int
			if cmd.Flags().Changed("position") {
				pos = &position
			}
			e, err := client.CreateEnvironment(cmd.Context(), p.ref, args[0], name, pos)
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), e)
			}
			ui.Successf(cmd.OutOrStdout(), "created environment %s (%s) in %s", e.Slug, e.Name, p.label)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "display name (defaults to the slug)")
	cmd.Flags().IntVar(&position, "position", 0, "where to insert it (appended by default)")
	return cmd
}
