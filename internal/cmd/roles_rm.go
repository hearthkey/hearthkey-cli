package cmd

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newRolesRmCmd(g *globals, c *contextFlags) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "rm ROLE",
		Aliases: []string{"delete", "remove"},
		Short:   "Delete a custom role nothing holds (asks first unless --yes)",
		Long: `A role that a membership still holds cannot be deleted: change those
memberships first. Built-in roles are hidden rather than deleted.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			client, p, err := g.projectFor(ctx, c)
			if err != nil {
				return err
			}
			if err := confirm(yes, "Delete the role "+args[0]+" from "+p.label+"?", "Anyone holding it loses what it granted."); err != nil {
				return err
			}
			if err := client.DeleteRole(ctx, p.in(), args[0]); err != nil {
				return orgRoleHint(ctx, client, p, args[0], roleInUseHint(err, p))
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"slug": args[0], "deleted": true})
			}
			ui.Successf(cmd.OutOrStdout(), "deleted the role %s from %s", args[0], p.label)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}

// roleInUseHint adds the way forward to the server's refusal: the role is
// still held, by how many memberships when the server counts them, and the
// member lists say by whom. An organization's custom role can be held in
// any of its projects as well as by its own memberships.
func roleInUseHint(err error, p projectRef) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) || apiErr.Code != api.ErrRoleInUse {
		return err
	}
	held := "It is still held"
	if n, ok := apiErr.Params["count"].(float64); ok && n > 0 {
		held = "It is still held by " + pluralize(int(n), "membership")
	}
	if p.org {
		return withHint(err, held+"; `hk members list --org "+p.label+"` and `hk members list -p PROJECT` in its projects show by whom; change those memberships first")
	}
	return withHint(err, held+"; `hk members list` shows by whom; change those memberships first")
}
