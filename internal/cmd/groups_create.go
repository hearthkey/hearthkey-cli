package cmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newGroupsCreateCmd(g *globals) *cobra.Command {
	var slug, description, role string
	cmd := &cobra.Command{
		Use:   "create NAME [--slug SLUG] [--description TEXT] [--role admin|member]",
		Short: "Create a group",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := checkGroupRole(role, false); err != nil {
				return err
			}
			client, err := g.principalClient(cmd)
			if err != nil {
				return err
			}
			if role != "" && client.Organization() != "" {
				return errors.New("an organization's group holds no instance role; give it project roles with `hk members add --org " + client.Organization() + " --group SLUG`")
			}
			group, err := client.CreateGroup(cmd.Context(), args[0], slug, description, api.InstanceRole(role))
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), group)
			}
			ui.Successf(cmd.OutOrStdout(), "created %s", group.Slug)
			return nil
		},
	}
	cmd.Flags().StringVar(&slug, "slug", "", "URL-safe slug (derived from the name by default)")
	cmd.Flags().StringVar(&description, "description", "", "short description")
	cmd.Flags().StringVar(&role, "role", "", "instance role everyone in the group holds: admin or member")
	return cmd
}

// checkGroupRole validates a --role value. allowNone also accepts "none",
// which "hk groups update" uses to clear a group's instance role.
func checkGroupRole(role string, allowNone bool) error {
	switch role {
	case "", "admin", "member":
		return nil
	case "none":
		if allowNone {
			return nil
		}
	}
	if allowNone {
		return fmt.Errorf("--role must be admin, member or none, got %q", role)
	}
	return fmt.Errorf("--role must be admin or member, got %q", role)
}
