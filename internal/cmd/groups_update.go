package cmd

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newGroupsUpdateCmd(g *globals) *cobra.Command {
	var name, slug, description, role string
	cmd := &cobra.Command{
		Use:   "update GROUP [--name NAME] [--slug NEW_SLUG] [--description TEXT] [--role admin|member|none]",
		Short: "Change a group's name, slug, description or instance role",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := checkGroupRole(role, true); err != nil {
				return err
			}
			fs := cmd.Flags()
			if !fs.Changed("name") && !fs.Changed("slug") && !fs.Changed("description") && !fs.Changed("role") {
				return errors.New("nothing to change: pass --name, --slug, --description or --role")
			}
			client, err := g.principalClient(cmd)
			if err != nil {
				return err
			}
			if fs.Changed("role") && client.Organization() != "" {
				return errors.New("an organization's group holds no instance role")
			}
			group, err := resolveGroup(cmd.Context(), client, args[0])
			if err != nil {
				return err
			}
			var namePtr, slugPtr, descPtr *string
			var rolePtr *api.InstanceRole
			if fs.Changed("name") {
				namePtr = &name
			}
			if fs.Changed("slug") {
				slugPtr = &slug
			}
			if fs.Changed("description") {
				descPtr = &description
			}
			if fs.Changed("role") {
				v := api.InstanceRole(role)
				if v == "none" {
					v = "" // UpdateGroup sends "" as a request to clear it
				}
				rolePtr = &v
			}
			updated, err := client.UpdateGroup(cmd.Context(), group.ID, namePtr, slugPtr, descPtr, rolePtr)
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), updated)
			}
			ui.Successf(cmd.OutOrStdout(), "updated %s", updated.Slug)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "new name")
	cmd.Flags().StringVar(&slug, "slug", "", "new slug")
	cmd.Flags().StringVar(&description, "description", "", "new description")
	cmd.Flags().StringVar(&role, "role", "", "new instance role: admin, member, or none to clear it")
	return cmd
}
