package cmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newInstanceGrantCmd(g *globals) *cobra.Command {
	var user, group, duration string
	cmd := &cobra.Command{
		Use:   "grant (--user USER | --group GROUP) PRIVILEGE [--for DURATION]",
		Short: "Give one user or group an instance permission without making them admin",
		Long: `project-create is the only privilege there is; admins always have it and
nobody else does until granted. --for takes the same durations as
"hk members" (30m, 4h, 7d); permanent when omitted.`,
		Example: `  hk instance grant --user dana@example.com project-create --for 7d`,
		Args:    cobra.ExactArgs(1),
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
			req := api.GrantInstancePrivilegeRequest{Permissions: api.ProjectCreatePermissions(), TemporaryRange: duration}
			var subjectName string
			switch {
			case user != "":
				u, err := resolveUser(cmd.Context(), client, user)
				if err != nil {
					return err
				}
				req.Subject, subjectName = api.Principal{Type: api.PrincipalUser, ID: u.ID}, u.Name
			default:
				gr, err := resolveGroupSlug(cmd.Context(), client, group)
				if err != nil {
					return err
				}
				req.Subject, subjectName = api.Principal{Type: api.PrincipalGroup, ID: gr.ID}, "group "+gr.Slug
			}
			priv, err := client.GrantInstancePrivilege(cmd.Context(), req)
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), priv)
			}
			ui.Successf(cmd.OutOrStdout(), "%s may create projects%s.", subjectName, untilClause(priv))
			return nil
		},
	}
	cmd.Flags().StringVar(&user, "user", "", "the user to grant this to (email or id)")
	cmd.Flags().StringVar(&group, "group", "", "the group to grant this to (slug)")
	cmd.Flags().StringVar(&duration, "for", "", "how long the grant lasts (30m, 4h, 7d); permanent when omitted")
	return cmd
}
