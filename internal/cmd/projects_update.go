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
	var name, slug, description, color, overwrite, org string
	var defaultEnvs []string
	var noOrg bool
	cmd := &cobra.Command{
		Use:   "update [PROJECT] [--name NAME] [--slug SLUG] [--description TEXT] [--color COLOR] [--secret-overwrite error|warn|overwrite] [--default-envs SLUG,...] [--org ORG | --no-org]",
		Short: "Change a project's name, slug, description, colour or settings, or its organization",
		Long: `Changes only what is given. --secret-overwrite is what "hk secrets set --add"
(and adding a secret in the web UI) does when the key is already there:
error refuses, warn refuses until repeated with --acknowledge-warnings, and
overwrite writes a new version. --default-envs is the whole set of
environments the web UI starts a new secret in; --default-envs "" clears it.

--org moves an instance-level project into an organization, which then
owns it: its policy, guardrails and project roles apply there. --no-org
moves it back out to the instance; that is refused while principals the
organization owns are members, so remove those first. A project moves
between organizations in two steps, out and then in. Two-step
verification is required by the instance or the organization, never by a
project.`,
		Example: `  hk projects update homelab --color teal --secret-overwrite error --default-envs dev,staging
  hk projects update billing-service --org acme`,
		Args: cobra.MaximumNArgs(1),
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
			if org != "" && noOrg {
				return errors.New("give --org or --no-org, not both")
			}
			moving := org != "" || noOrg
			if patch == (api.UpdateProjectRequest{}) && !moving {
				return errors.New("nothing to change: pass --name, --slug, --description, --color, --secret-overwrite, --default-envs, --org or --no-org")
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			if noOrg {
				var none *string
				patch.OrganizationID = &none
			}
			if org != "" {
				o, err := client.GetOrganization(cmd.Context(), org)
				if err != nil {
					return err
				}
				id := &o.ID
				patch.OrganizationID = &id
			}
			ref, err := g.projectArgOrDefault(cmd.Context(), client, args)
			if err != nil {
				return err
			}
			p, err := client.UpdateProject(cmd.Context(), ref, patch)
			if err != nil {
				return moveHint(externalMembersHint(err), org)
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), p)
			}
			out := cmd.OutOrStdout()
			switch {
			case moving && p.Organization != nil:
				ui.Successf(out, "moved %s into the organization %s", p.Slug, p.Organization.Slug)
			case moving:
				ui.Successf(out, "moved %s out to the instance", p.Slug)
			default:
				ui.Successf(out, "updated %s", p.Slug)
			}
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
	cmd.Flags().StringVar(&overwrite, "secret-overwrite", "", "what adding a key that is already there does: error, warn or overwrite")
	cmd.Flags().StringSliceVar(&defaultEnvs, "default-envs", nil, "environments a new secret starts in, comma-separated, the whole set (\"\" for none)")
	cmd.Flags().StringVar(&org, "org", "", "move the project into this organization, by slug or id")
	cmd.Flags().BoolVar(&noOrg, "no-org", false, "move the project out of its organization to the instance")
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

// moveHint explains the refusals of moving a project between the instance
// and an organization: straight across is two moves, and moving out is
// refused while the organization's own principals are direct members or
// direct memberships hold its custom roles, neither of which can stay.
func moveHint(err error, org string) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) {
		return err
	}
	switch {
	case apiErr.Code == api.ErrRoleInUse && org == "":
		held := ""
		if n, ok := apiErr.Params["count"].(float64); ok && n > 0 {
			held = " (" + pluralize(int(n), "membership") + ")"
		}
		return withHint(err, "Direct members here still hold custom roles of its organization"+held+", which do not leave with the project; give them other roles (`hk members set-roles`), then move it out")
	case apiErr.Code != api.ErrPrincipalOutOfScope:
		return err
	case org != "":
		return withHint(err, "A project moves between organizations in two steps: --no-org first, then --org "+ui.Clean(org))
	}
	var counts []string
	for _, kind := range []struct{ key, one, many string }{
		{"users", "user", "users"},
		{"identities", "identity", "identities"},
		{"groups", "group", "groups"},
	} {
		switch n, _ := apiErr.Params[kind.key].(float64); {
		case n == 1:
			counts = append(counts, "1 "+kind.one)
		case n > 1:
			counts = append(counts, fmt.Sprintf("%d %s", int(n), kind.many))
		}
	}
	lead := "Principals the organization owns are still members"
	if len(counts) > 0 {
		lead += " (" + strings.Join(counts, ", ") + ")"
	}
	return withHint(err, lead+"; remove them with `hk members rm`, then move the project out")
}
