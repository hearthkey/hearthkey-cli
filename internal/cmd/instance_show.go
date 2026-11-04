package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newInstanceShowCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Show instance-wide settings and counts",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			st, err := client.Status(ctx)
			if err != nil {
				return err
			}
			settings, err := client.InstanceSettings(ctx)
			if err != nil {
				return err
			}
			grants, err := client.ListInstancePrivileges(ctx, "", "", api.Page{})
			if err != nil {
				return err
			}
			privileges := grants.Items
			all, err := client.ListUsers(ctx, api.UserFilter{}, api.Page{})
			if err != nil {
				return err
			}
			users := all.Items
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{
					"status": st, "settings": settings, "privileges": privileges,
				})
			}
			_, _ = fmt.Fprint(cmd.OutOrStdout(), ui.KeyValues([][2]string{
				{"instance id", settings.ID},
				{"public url", publicURLColumn(st)},
				{"mail", mailColumn(st)},
				{"passkeys", passkeysColumn(st)},
				{"require-mfa", string(settings.RequireMFA)},
				{"hidden-roles", hiddenRolesColumn(settings.HiddenBuiltInRoles)},
				{"organizations", organizationsColumn(st)},
				{"may create projects", mayCreateColumn(privileges, "project:create")},
				{"may create identities", mayCreateColumn(privileges, "identity:create")},
				{"may create organizations", mayCreateColumn(privileges, "organization:create")},
				{"users", userCountsColumn(users)},
			}))
			return nil
		},
	}
}
