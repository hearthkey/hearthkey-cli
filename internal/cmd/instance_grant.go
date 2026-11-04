package cmd

import (
	"errors"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newInstanceGrantCmd(g *globals) *cobra.Command {
	var user, group, duration string
	var permissions []string
	cmd := &cobra.Command{
		Use:   "grant (--user USER | --group GROUP) --permission PERMISSION... [--for DURATION]",
		Short: "Give one user or group an instance permission without making them admin",
		Long: `The instance permissions are project:create (create instance-level
projects), identity:create (create instance-level machine identities) and
organization:create (create organizations, which needs organizations
turned on in the server). Admins always hold all three and nobody else does until
granted; a user or group an organization owns gets these from the
organization instead ("hk members grant --org"). --permission is
repeatable, one grant each. --for takes the same durations as "hk members"
(30m, 4h, 7d); permanent when omitted.`,
		Example: `  hk instance grant --user dana@example.com --permission project:create --for 7d
  hk instance grant --group platform --permission identity:create --permission organization:create`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if (user == "") == (group == "") {
				return errors.New("give exactly one of --user or --group")
			}
			if len(permissions) == 0 {
				return errors.New("name the permission with --permission: " + strings.Join(api.GrantablePermissions, ", "))
			}
			for _, p := range permissions {
				if err := oneOf("--permission", p, api.GrantablePermissions); err != nil {
					return err
				}
			}
			if err := checkTemporary(duration); err != nil {
				return err
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			subject, subjectName, err := instanceSubject(cmd, client, user, group)
			if err != nil {
				return err
			}
			var granted []api.InstancePrivilege
			for _, p := range permissions {
				req := api.GrantInstancePrivilegeRequest{Subject: subject, Permissions: []api.Rule{api.PermissionRule(p)}, TemporaryRange: duration}
				priv, err := client.GrantInstancePrivilege(cmd.Context(), req)
				if err != nil {
					return err
				}
				granted = append(granted, priv)
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"privileges": granted})
			}
			for _, priv := range granted {
				ui.Successf(cmd.OutOrStdout(), "%s holds %s%s.", subjectName, strings.Join(grantPermissions(priv), ", "), untilClause(priv))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&user, "user", "", "the user to grant this to (email or id)")
	cmd.Flags().StringVar(&group, "group", "", "the group to grant this to (slug)")
	cmd.Flags().StringArrayVar(&permissions, "permission", nil, "permission to grant: "+strings.Join(api.GrantablePermissions, ", ")+" (repeatable)")
	cmd.Flags().StringVar(&duration, "for", "", "how long the grant lasts (30m, 4h, 7d); permanent when omitted")
	return cmd
}

// instanceSubject resolves --user or --group to the principal an instance
// grant names, and how output names them.
func instanceSubject(cmd *cobra.Command, client *api.Client, user, group string) (api.Principal, string, error) {
	if user != "" {
		u, err := resolveUser(cmd.Context(), client, user)
		if err != nil {
			return api.Principal{}, "", err
		}
		return api.Principal{Type: api.PrincipalUser, ID: u.ID}, u.Name, nil
	}
	gr, err := resolveGroupSlug(cmd.Context(), client, group)
	if err != nil {
		return api.Principal{}, "", err
	}
	return api.Principal{Type: api.PrincipalGroup, ID: gr.ID}, "group " + gr.Slug, nil
}
