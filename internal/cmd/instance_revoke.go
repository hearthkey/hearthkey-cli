package cmd

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newInstanceRevokeCmd(g *globals) *cobra.Command {
	var user, group, permission string
	var yes bool
	cmd := &cobra.Command{
		Use:   "revoke (--user USER | --group GROUP) --permission PERMISSION [-y]",
		Short: "Remove every grant of this instance permission held by one user or group",
		Long: `Removes each grant to the user or group that carries the permission. A
grant that also carries another permission goes as a whole, and the
confirmation says so.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := oneOf("--permission", permission, api.GrantablePermissions); err != nil {
				return err
			}
			if (user == "") == (group == "") {
				return errors.New("give exactly one of --user or --group")
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			subject, subjectName, err := instanceSubject(cmd, client, user, group)
			if err != nil {
				return err
			}
			list, err := client.ListInstancePrivileges(cmd.Context(), subject.Type, subject.ID, api.Page{})
			if err != nil {
				return err
			}
			var held []api.InstancePrivilege
			var others []string
			for _, p := range list.Items {
				carried := grantPermissions(p)
				if !slices.Contains(carried, permission) {
					continue
				}
				held = append(held, p)
				for _, c := range carried {
					if c != permission && !slices.Contains(others, c) {
						others = append(others, c)
					}
				}
			}
			if len(held) == 0 {
				return fmt.Errorf("nothing to revoke: %s holds no %s grant", ui.Clean(subjectName), permission)
			}
			note := "Removes " + pluralizeCount(len(held), "grant") + "."
			if len(others) > 0 {
				note += " They also carry " + strings.Join(others, ", ") + ", which goes with them."
			}
			if err := confirm(yes, "Revoke "+permission+" from "+subjectName+"?", note); err != nil {
				return err
			}
			for _, p := range held {
				if err := client.RevokeInstancePrivilege(cmd.Context(), p.ID); err != nil {
					return err
				}
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"subject": subjectName, "permission": permission, "revoked": len(held)})
			}
			ui.Successf(cmd.OutOrStdout(), "revoked %s from %s (%s)", permission, subjectName, pluralizeCount(len(held), "grant"))
			return nil
		},
	}
	cmd.Flags().StringVar(&user, "user", "", "the user to revoke this from (email or id)")
	cmd.Flags().StringVar(&group, "group", "", "the group to revoke this from (slug)")
	cmd.Flags().StringVar(&permission, "permission", "", "permission to revoke: "+strings.Join(api.GrantablePermissions, ", "))
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}
