package cmd

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newProjectsShowCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "show [PROJECT]",
		Short: "Show one project (your default project when PROJECT is omitted)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			ref, err := g.projectArgOrDefault(cmd.Context(), client, args)
			if err != nil {
				return err
			}
			p, err := client.GetProject(cmd.Context(), ref)
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), p)
			}
			roles := strings.Join(p.Roles, ", ")
			if roles == "" {
				roles = ui.Dim("(none)")
			}
			via := strings.Join(p.ViaGroups, ", ")
			if via == "" {
				via = ui.Dim("(direct)")
			}
			defaults := strings.Join(p.DefaultEnvironments, ", ")
			if defaults == "" {
				defaults = ui.Dim("(none: every environment you may create in)")
			}
			pairs := [][2]string{
				{"slug", p.Slug},
				{"name", p.Name},
				{"description", orDim(p.Description)},
				{"color", p.Color},
				{"environments", strings.Join(envSlugs(p.Environments), ", ")},
				{"default envs", defaults},
				{"secret overwrite", p.SecretOverwrite},
				{"organization", projectOrganization(p)},
				{"two-step", projectTwoStep(p)},
				{"your roles", roles},
				{"via groups", via},
				{"created", p.CreatedAt.Local().Format("2006-01-02")},
			}
			if p.DeletedAt != nil {
				pairs = append(pairs, [2]string{"deleted", p.DeletedAt.Local().Format("2006-01-02")})
			}
			cmd.Print(ui.KeyValues(pairs))
			return nil
		},
	}
}

// projectOrganization names the organization that owns a project, or says
// it is the instance's.
func projectOrganization(p api.Project) string {
	if p.Organization == nil {
		return ui.Dim("(none: instance-level)")
	}
	return p.Organization.Slug + " (" + p.Organization.Name + ")"
}

// projectTwoStep says whether you need a second step to act here, and whose
// requirement that is: a project has none of its own.
func projectTwoStep(p api.Project) string {
	if p.MFARequiredBy == nil {
		return ui.Dim("not required of you")
	}
	by := "the instance"
	if *p.MFARequiredBy == api.MFARequiredByOrganization {
		by = "the organization"
		if p.Organization != nil {
			by += " " + p.Organization.Slug
		}
	}
	line := "required of you by " + by
	if p.MFARequired {
		line += "; this session has none, so sign in again with it"
	}
	return line
}
