package cmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newProjectsUpdateCmd(g *globals) *cobra.Command {
	var name, slug, description string
	var enforceMfa bool
	cmd := &cobra.Command{
		Use:   "update [PROJECT] [--name NAME] [--slug SLUG] [--description TEXT] [--enforce-mfa[=false]]",
		Short: "Change a project's name, slug, description or MFA requirement",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			patch := api.UpdateProjectRequest{}
			if cmd.Flags().Changed("name") {
				patch.Name = &name
			}
			if cmd.Flags().Changed("slug") {
				patch.Slug = &slug
			}
			if cmd.Flags().Changed("description") {
				patch.Description = &description
			}
			if cmd.Flags().Changed("enforce-mfa") {
				patch.EnforceMFA = &enforceMfa
			}
			if patch.Name == nil && patch.Slug == nil && patch.Description == nil && patch.EnforceMFA == nil {
				return errors.New("nothing to change: pass --name, --slug, --description or --enforce-mfa")
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			ref, err := g.projectArgOrDefault(cmd.Context(), client, args)
			if err != nil {
				return err
			}
			p, err := client.UpdateProject(cmd.Context(), ref, patch)
			if err != nil {
				return enforceMfaHint(err)
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), p)
			}
			out := cmd.OutOrStdout()
			ui.Successf(out, "updated %s", p.Slug)
			if patch.Slug != nil {
				_, _ = fmt.Fprintln(out, "Local .hearthkey.json files keep the project's id beside the slug, so they still resolve.")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "new name")
	cmd.Flags().StringVar(&slug, "slug", "", "new slug")
	cmd.Flags().StringVar(&description, "description", "", "new description")
	cmd.Flags().BoolVar(&enforceMfa, "enforce-mfa", false, "require two-step verification of every user who opens this project (--enforce-mfa=false to turn off)")
	return cmd
}

// enforceMfaHint adds the way forward to the server's refusal to turn on
// enforceMfa when the caller's own session has no second step: turning it
// on would lock this session out.
func enforceMfaHint(err error) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) || apiErr.Code != api.ErrMFARequiredForProject {
		return err
	}
	return withHint(err, "The requirement would lock this session out; sign in again with a second step (`hk login`) or set one up (`hk account mfa`), then repeat")
}
