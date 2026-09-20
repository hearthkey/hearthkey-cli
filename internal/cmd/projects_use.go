package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/config"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newProjectsUseCmd(g *globals) *cobra.Command {
	var env string
	var local bool
	cmd := &cobra.Command{
		Use:   "use PROJECT [--env ENV] [--local]",
		Short: "Make PROJECT the default project",
		Long: `Writes the project, and its id beside it so a rename still resolves, to
the user config, or to .hearthkey.json with --local. --env also saves a
default environment.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			p, err := client.GetProject(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if env != "" && !hasEnvironment(p, env) {
				return fmt.Errorf("%s has no environment %q; it has %s", p.Slug, env, strings.Join(envSlugs(p.Environments), ", "))
			}
			if err := g.useProject(p, env, local); err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"project": p.Slug, "projectId": p.ID, "environment": env, "local": local})
			}
			where := "the user config"
			if local {
				where = config.LocalFile
			}
			out := cmd.OutOrStdout()
			if env != "" {
				ui.Successf(out, "%s is now the default project and %s the default environment, in %s", p.Slug, env, where)
			} else {
				ui.Successf(out, "%s is now the default project, in %s", p.Slug, where)
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&env, "env", "e", "", "also save this environment as the default")
	cmd.Flags().BoolVar(&local, "local", false, "write to .hearthkey.json instead of the user config")
	return cmd
}
