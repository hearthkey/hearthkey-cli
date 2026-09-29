package cmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newEnvsUpdateCmd(g *globals, c *contextFlags) *cobra.Command {
	var name, newSlug string
	var rewriteRules bool
	cmd := &cobra.Command{
		Use:   "update ENV [--name NAME] [--slug NEW_SLUG [--rewrite-rules]]",
		Short: "Rename an environment or change its display name",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if rewriteRules && !cmd.Flags().Changed("slug") {
				return errors.New("--rewrite-rules only makes sense with --slug")
			}
			patch := api.UpdateEnvironmentRequest{RewriteRules: rewriteRules}
			if cmd.Flags().Changed("name") {
				patch.Name = &name
			}
			if cmd.Flags().Changed("slug") {
				patch.Slug = &newSlug
			}
			if patch.Name == nil && patch.Slug == nil {
				return errors.New("nothing to change: pass --name or --slug")
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			p, err := g.resolveProject(cmd.Context(), client, c)
			if err != nil {
				return err
			}
			e, err := client.UpdateEnvironment(cmd.Context(), p.ref, args[0], patch)
			if err != nil {
				return environmentSlugInUseHint(err)
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), e)
			}
			ui.Successf(cmd.OutOrStdout(), "updated %s", e.Slug)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "new display name")
	cmd.Flags().StringVar(&newSlug, "slug", "", "new slug")
	cmd.Flags().BoolVar(&rewriteRules, "rewrite-rules", false, "rewrite roles and privileges that name the old slug, in the same change")
	return cmd
}

// environmentSlugInUseHint adds the counts and the flag to use to the
// server's refusal, so a rename that would silently break rules is not
// retried blind.
func environmentSlugInUseHint(err error) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) || apiErr.Code != "environment_slug_in_use" {
		return err
	}
	roles, _ := apiErr.Params["roles"].(float64)
	privileges, _ := apiErr.Params["privileges"].(float64)
	return withHint(err, fmt.Sprintf("%d role(s) and %d privilege(s) still name the old slug; add --rewrite-rules to update them too", int(roles), int(privileges)))
}
