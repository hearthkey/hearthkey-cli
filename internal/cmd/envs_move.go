package cmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newEnvsMoveCmd(g *globals, c *contextFlags) *cobra.Command {
	var position int
	var before, after string
	cmd := &cobra.Command{
		Use:   "move ENV (--position N | --before ENV | --after ENV)",
		Short: "Reorder an environment",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			set := 0
			for _, changed := range []bool{cmd.Flags().Changed("position"), before != "", after != ""} {
				if changed {
					set++
				}
			}
			if set != 1 {
				return errors.New("give exactly one of --position, --before or --after")
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			p, err := g.resolveProject(cmd.Context(), client, c)
			if err != nil {
				return err
			}
			pos := position
			if before != "" || after != "" {
				envs, err := client.ListEnvironments(cmd.Context(), p.ref)
				if err != nil {
					return err
				}
				ref, offset := before, 0
				if after != "" {
					ref, offset = after, 1
				}
				found := false
				for _, e := range envs {
					if e.Slug == ref {
						pos, found = e.Position+offset, true
						break
					}
				}
				if !found {
					return fmt.Errorf("no environment %q in %s", ref, p.label)
				}
			}
			e, err := client.UpdateEnvironment(cmd.Context(), p.ref, args[0], api.UpdateEnvironmentRequest{Position: &pos})
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), e)
			}
			ui.Successf(cmd.OutOrStdout(), "moved %s to position %d", e.Slug, e.Position)
			return nil
		},
	}
	cmd.Flags().IntVar(&position, "position", 0, "1-based position to move it to")
	cmd.Flags().StringVar(&before, "before", "", "move it directly before this environment")
	cmd.Flags().StringVar(&after, "after", "", "move it directly after this environment")
	return cmd
}
