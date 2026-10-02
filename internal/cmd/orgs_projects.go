package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newOrgsProjectsCmd(g *globals) *cobra.Command {
	var flags searchPageFlags
	cmd := &cobra.Command{
		Use:   "projects ORG [--search TEXT] [--limit N] [--cursor CURSOR]",
		Short: "List the projects an organization owns, and your roles in each",
		Long: `Your roles include those the organization gives you in every project it
owns. "hk projects update PROJECT --org ORG" moves a project in, and
"--no-org" moves it out.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			page, err := flags.page.page()
			if err != nil {
				return err
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			res, err := client.ListOrganizationProjects(cmd.Context(), args[0], flags.search, page)
			if err != nil {
				return err
			}
			list, end := res.Items, endOf("projects", res)
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), end.envelope(list))
			}
			rows := make([][]string, 0, len(list))
			for _, p := range list {
				roles := strings.Join(p.Roles, ", ")
				if roles == "" {
					roles = ui.Dim("(none)")
				}
				rows = append(rows, []string{p.Slug, p.Name, roles, strings.Join(envSlugs(p.Environments), ", "), p.CreatedAt.Local().Format("2006-01-02")})
			}
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), ui.Table([]string{"SLUG", "NAME", "YOUR ROLES", "ENVIRONMENTS", "CREATED"}, rows))
			end.hint(cmd, args)
			return nil
		},
	}
	flags.bind(cmd.Flags(), "only projects whose name or slug contains TEXT")
	return cmd
}
