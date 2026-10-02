package cmd

import (
	"errors"
	"strings"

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

// environmentSlugInUseHint adds the counts and the way forward to the
// server's refusal, so a rename that would silently break rules is not
// retried blind. The project's own roles and privileges can be rewritten in
// the same change; its organization's custom roles, privileges and
// guardrails never are from a project, so while any of those names the
// slug the rename waits for the organization to change them.
func environmentSlugInUseHint(err error) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) || apiErr.Code != "environment_slug_in_use" {
		return err
	}
	count := func(key string) int {
		n, _ := apiErr.Params[key].(float64)
		return int(n)
	}
	own := []string{}
	if n := count("roles"); n > 0 {
		own = append(own, pluralize(n, "role"))
	}
	if n := count("privileges"); n > 0 {
		own = append(own, pluralize(n, "privilege"))
	}
	org := []string{}
	if n := count("organizationRoles"); n > 0 {
		org = append(org, pluralize(n, "custom role"))
	}
	if n := count("organizationPrivileges"); n > 0 {
		org = append(org, pluralize(n, "privilege"))
	}
	if n := count("guardrails"); n > 0 {
		org = append(org, pluralize(n, "guardrail"))
	}
	var hints []string
	if len(own) > 0 {
		hints = append(hints, "This project's "+strings.Join(own, " and ")+" still name the old slug; --rewrite-rules updates them in the same change.")
	}
	if len(org) > 0 {
		hints = append(hints, "Its organization names it too ("+strings.Join(org, ", ")+"), which a project never rewrites: change those through the organization (`hk roles --org`, `hk members privileges --org`, `hk orgs guardrails`) first")
	}
	if len(hints) == 0 {
		hints = append(hints, "Rules still name the old slug; add --rewrite-rules to update them too")
	}
	return withHint(err, hints...)
}
