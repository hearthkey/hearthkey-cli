package cmd

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newProjectsUpdateCmd(g *globals) *cobra.Command {
	var name, slug, description, color, overwrite string
	var defaultEnvs []string
	var enforceMfa bool
	cmd := &cobra.Command{
		Use:   "update [PROJECT] [--name NAME] [--slug SLUG] [--description TEXT] [--color COLOR] [--enforce-mfa[=false]] [--secret-overwrite error|warn|overwrite] [--default-envs SLUG,...]",
		Short: "Change a project's name, slug, description, colour or settings",
		Long: `Changes only what is given. --secret-overwrite is what "hk secrets set --add"
(and adding a secret in the web UI) does when the key is already there:
error refuses, warn refuses until repeated with --acknowledge-warnings, and
overwrite writes a new version. --default-envs is the whole set of
environments the web UI starts a new secret in; --default-envs "" clears it.`,
		Example: `  hk projects update homelab --color teal --secret-overwrite error --default-envs dev,staging`,
		Args:    cobra.MaximumNArgs(1),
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
			if cmd.Flags().Changed("color") {
				if err := oneOf("--color", color, api.ProjectColors); err != nil {
					return err
				}
				patch.Color = &color
			}
			if cmd.Flags().Changed("enforce-mfa") {
				patch.EnforceMFA = &enforceMfa
			}
			if cmd.Flags().Changed("secret-overwrite") {
				if err := oneOf("--secret-overwrite", overwrite, api.SecretOverwrites); err != nil {
					return err
				}
				patch.SecretOverwrite = &overwrite
			}
			if cmd.Flags().Changed("default-envs") {
				envs := slices.DeleteFunc(defaultEnvs, func(s string) bool { return strings.TrimSpace(s) == "" })
				if envs == nil {
					envs = []string{}
				}
				patch.DefaultEnvironments = &envs
			}
			if patch == (api.UpdateProjectRequest{}) {
				return errors.New("nothing to change: pass --name, --slug, --description, --color, --enforce-mfa, --secret-overwrite or --default-envs")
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
	cmd.Flags().StringVar(&color, "color", "", "colour the project is shown in: "+strings.Join(api.ProjectColors, ", "))
	cmd.Flags().BoolVar(&enforceMfa, "enforce-mfa", false, "require two-step verification of every user who opens this project (--enforce-mfa=false to turn off)")
	cmd.Flags().StringVar(&overwrite, "secret-overwrite", "", "what adding a key that is already there does: error, warn or overwrite")
	cmd.Flags().StringSliceVar(&defaultEnvs, "default-envs", nil, "environments a new secret starts in, comma-separated, the whole set (\"\" for none)")
	return cmd
}

// oneOf refuses a flag value outside a fixed set before anything is sent,
// naming the choices, which the server's setting_invalid does not.
func oneOf(flag, value string, choices []string) error {
	if slices.Contains(choices, value) {
		return nil
	}
	return fmt.Errorf("%s %q: choose one of %s", flag, value, strings.Join(choices, ", "))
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
