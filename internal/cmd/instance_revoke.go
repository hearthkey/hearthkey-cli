package cmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newInstanceRevokeCmd(g *globals) *cobra.Command {
	var user, group string
	var yes bool
	cmd := &cobra.Command{
		Use:   "revoke (--user USER | --group GROUP) PRIVILEGE [-y]",
		Short: "Remove every grant of this instance permission held by one user or group",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if args[0] != "project-create" {
				return fmt.Errorf("got %q, but project-create is the only privilege there is", args[0])
			}
			if (user == "") == (group == "") {
				return errors.New("give exactly one of --user or --group")
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			var subjectType api.PrincipalType
			var subjectID, subjectName string
			switch {
			case user != "":
				u, err := resolveUser(cmd.Context(), client, user)
				if err != nil {
					return err
				}
				subjectType, subjectID, subjectName = api.PrincipalUser, u.ID, u.Name
			default:
				gr, err := resolveGroupSlug(cmd.Context(), client, group)
				if err != nil {
					return err
				}
				subjectType, subjectID, subjectName = api.PrincipalGroup, gr.ID, "group "+gr.Slug
			}
			list, err := client.ListInstancePrivileges(cmd.Context(), subjectType, subjectID, api.Page{})
			if err != nil {
				return err
			}
			held := list.Items
			if len(held) == 0 {
				return fmt.Errorf("nothing to revoke: %s holds no project-create grant", ui.Clean(subjectName))
			}
			if err := confirm(yes, "Revoke project-create from "+subjectName+"?", "Removes "+pluralizeCount(len(held), "grant")+"."); err != nil {
				return err
			}
			for _, p := range held {
				if err := client.RevokeInstancePrivilege(cmd.Context(), p.ID); err != nil {
					return err
				}
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"subject": subjectName, "revoked": len(held)})
			}
			ui.Successf(cmd.OutOrStdout(), "revoked project-create from %s (%s)", subjectName, pluralizeCount(len(held), "grant"))
			return nil
		},
	}
	cmd.Flags().StringVar(&user, "user", "", "the user to revoke this from (email or id)")
	cmd.Flags().StringVar(&group, "group", "", "the group to revoke this from (slug)")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}
