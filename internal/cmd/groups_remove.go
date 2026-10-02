package cmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newGroupsRemoveCmd(g *globals) *cobra.Command {
	var users, identities []string
	var yes bool
	cmd := &cobra.Command{
		Use:   "remove GROUP (--user USER | --identity IDENTITY)... [-y]",
		Short: "Take members out of a group (asks first unless --yes)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(users) == 0 && len(identities) == 0 {
				return errors.New("give at least one --user or --identity")
			}
			client, err := g.principalClient(cmd)
			if err != nil {
				return err
			}
			group, err := resolveGroup(cmd.Context(), client, args[0])
			if err != nil {
				return err
			}
			list, err := client.ListGroupMembers(cmd.Context(), group.ID, "", api.Page{})
			if err != nil {
				return err
			}
			members := list.Items
			subjects, labels, err := resolveSubjects(cmd.Context(), client, users, identities, members)
			if err != nil {
				return err
			}
			targets := make([]api.GroupMember, 0, len(subjects))
			for i, s := range subjects {
				m, ok := findMember(members, s)
				if !ok {
					return fmt.Errorf("cannot remove: %s is not a member of %s", labels[i], group.Slug)
				}
				targets = append(targets, m)
			}
			if err := confirm(yes, "Remove "+strings.Join(labels, ", ")+" from "+group.Slug+"?",
				"They keep any access they hold another way."); err != nil {
				return err
			}
			for _, m := range targets {
				if err := client.RemoveGroupMember(cmd.Context(), group.ID, m.ID); err != nil {
					return err
				}
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"group": group.Slug, "removed": labels})
			}
			ui.Successf(cmd.OutOrStdout(), "removed %s from %s", strings.Join(labels, ", "), group.Slug)
			return nil
		},
	}
	cmd.Flags().StringArrayVar(&users, "user", nil, "user to remove, by email or id (repeatable)")
	cmd.Flags().StringArrayVar(&identities, "identity", nil, "identity to remove, by name or id (repeatable)")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}

// findMember finds the membership row a resolved principal already holds.
func findMember(members []api.GroupMember, p api.Principal) (api.GroupMember, bool) {
	for _, m := range members {
		switch p.Type {
		case api.PrincipalUser:
			if m.User != nil && m.User.ID == p.ID {
				return m, true
			}
		case api.PrincipalIdentity:
			if m.Identity != nil && m.Identity.ID == p.ID {
				return m, true
			}
		}
	}
	return api.GroupMember{}, false
}
