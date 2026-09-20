package cmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

// newRolesHideCmd builds hide and unhide, which are the same request with
// the opposite answer.
func newRolesHideCmd(g *globals, c *contextFlags, hide bool) *cobra.Command {
	use, short := "unhide ROLE", "Offer a built-in role in this project again"
	if hide {
		use, short = "hide ROLE", "Stop offering a built-in role in this project"
	}
	return &cobra.Command{
		Use:   use,
		Short: short,
		Long: `A hidden role is not offered in this project and cannot be newly
assigned. Memberships that hold it keep it and it still means what it
meant, so hiding takes away a choice, never access. admin cannot be
hidden, and a role the instance hides cannot be shown again here.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if args[0] == roleAdmin {
				return errors.New("admin cannot be hidden: creating projects, joining one and the last-admin guard all depend on it")
			}
			ctx := cmd.Context()
			client, p, err := g.projectFor(ctx, c)
			if err != nil {
				return err
			}
			role, err := client.SetRoleHidden(ctx, p.ref, args[0], hide)
			if err != nil {
				return instanceHiddenHint(err)
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), role)
			}
			if hide {
				ui.Successf(cmd.OutOrStdout(), "%s is no longer offered in %s; memberships that hold it keep it", role.Slug, p.label)
			} else {
				ui.Successf(cmd.OutOrStdout(), "%s is offered in %s again", role.Slug, p.label)
			}
			return nil
		},
	}
}

// instanceHiddenHint explains the refusal a project cannot do anything
// about: the instance hides the role for every project.
func instanceHiddenHint(err error) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) || apiErr.Code != api.ErrRoleHidden {
		return err
	}
	return fmt.Errorf("%w\n  The instance hides it for every project; an instance admin changes that with `hk instance set hidden-roles`", err)
}
