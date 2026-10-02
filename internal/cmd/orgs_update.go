package cmd

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newOrgsUpdateCmd(g *globals) *cobra.Command {
	var name, slug, description string
	cmd := &cobra.Command{
		Use:   "update ORG [--name NAME] [--slug SLUG] [--description TEXT]",
		Short: "Change an organization's name, slug or description",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var req api.UpdateOrganizationRequest
			if cmd.Flags().Changed("name") {
				req.Name = &name
			}
			if cmd.Flags().Changed("slug") {
				req.Slug = &slug
			}
			if cmd.Flags().Changed("description") {
				req.Description = &description
			}
			if req == (api.UpdateOrganizationRequest{}) {
				return errors.New("nothing to change: pass --name, --slug or --description")
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			o, err := client.UpdateOrganization(cmd.Context(), args[0], req)
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), o)
			}
			ui.Successf(cmd.OutOrStdout(), "updated %s", o.Slug)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "new name")
	cmd.Flags().StringVar(&slug, "slug", "", "new slug")
	cmd.Flags().StringVar(&description, "description", "", "new description (\"\" clears it)")
	return cmd
}
