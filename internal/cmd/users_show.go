package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newUsersShowCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "show USER",
		Short: "Show one user",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.principalClient(cmd)
			if err != nil {
				return err
			}
			u, err := resolveUser(cmd.Context(), client, args[0])
			if err != nil {
				return err
			}
			external := false
			if client.Organization() != "" {
				ou, err := client.GetOrganizationUser(cmd.Context(), u.ID)
				if err != nil {
					return err
				}
				if g.json() {
					return ui.JSON(cmd.OutOrStdout(), ou)
				}
				u, external = ou.AdminUser, ou.External
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), u)
			}
			out := cmd.OutOrStdout()
			_, _ = fmt.Fprintln(out, ui.Title.Render(ui.Clean(u.Name)))
			pairs := [][2]string{{"email", u.Email}}
			// An organization's routes carry no instance role, and only
			// they say whether someone is an external member.
			if client.Organization() == "" {
				pairs = append(pairs, [2]string{"role", instanceRoleText(u.InstanceRole)})
			}
			pairs = append(pairs, [2]string{"organization", ownerText(u.Organization)})
			if client.Organization() != "" {
				pairs = append(pairs, [2]string{"external member", yesNo(external)})
			}
			pairs = append(pairs,
				[2]string{"status", string(u.Status)},
				[2]string{"2-step", mfaColumn(u.MFA)},
			)
			if len(u.Groups) > 0 {
				slugs := make([]string, len(u.Groups))
				for i, gr := range u.Groups {
					slugs[i] = gr.Slug
				}
				pairs = append(pairs, [2]string{"groups", strings.Join(slugs, ", ")})
			}
			pairs = append(pairs,
				[2]string{"may create projects", yesNo(u.CanCreateProjects)},
				[2]string{"may create identities", yesNo(u.CanCreateIdentities)},
			)
			if u.Status == api.UserInvited && u.InviteExpiresAt != nil {
				pairs = append(pairs, [2]string{"invite expires", u.InviteExpiresAt.Local().Format("2006-01-02 15:04")})
			}
			pairs = append(pairs,
				[2]string{"last login", lastLoginColumn(u.LastLoginAt)},
				[2]string{"created", u.CreatedAt.Local().Format("2006-01-02")},
			)
			_, _ = fmt.Fprint(out, ui.KeyValues(pairs))
			return nil
		},
	}
}
