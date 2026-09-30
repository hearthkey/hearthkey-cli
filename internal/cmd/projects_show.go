package cmd

import (
	"strconv"
	"strings"

	"github.com/spf13/cobra"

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
				{"enforce mfa", strconv.FormatBool(p.EnforceMFA)},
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
