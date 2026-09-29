package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

// grant is one parsed --grant PROJECT=ROLE[,ROLE] flag: rolesShown is what
// the person typed, for the confirmation; roles is normalized, for the
// request.
type grant struct {
	project    string
	rolesShown []string
	roles      []string
}

// parseGrant parses one --grant flag.
func parseGrant(raw string) (grant, error) {
	project, roleList, ok := strings.Cut(raw, "=")
	if !ok || project == "" || roleList == "" {
		return grant{}, fmt.Errorf("--grant %q must be PROJECT=ROLE[,ROLE]", raw)
	}
	shown := strings.Split(roleList, ",")
	roles := make([]string, len(shown))
	for i, r := range shown {
		shown[i] = strings.TrimSpace(r)
		roles[i] = normalizeRoleSlug(shown[i])
	}
	return grant{project: project, rolesShown: shown, roles: roles}, nil
}

func newUsersInviteCmd(g *globals) *cobra.Command {
	var role string
	var groups, grants []string
	var noMail bool
	cmd := &cobra.Command{
		Use:   "invite EMAIL [--role admin|member] [--group GROUP]... [--grant PROJECT=ROLE[,ROLE]...]... [--no-mail]",
		Short: "Invite a user by email and print the invite link once",
		Long: `Creates the account as invited and prints a link that works once and
expires in 72 hours; "hk users resend-invite" makes a new one. --grant is
not called --project, since that flag means the project a command already
acts in everywhere else; it needs grant-privileges in each project named.`,
		Example: `  hk users invite dana@example.com --group platform --grant billing-service=developer`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			email := args[0]
			if role == "" {
				role = "member"
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			req := api.InviteUserRequest{Email: email, InstanceRole: role, SendMail: !noMail}
			for _, slug := range groups {
				gr, err := resolveGroupSlug(cmd.Context(), client, slug)
				if err != nil {
					return err
				}
				req.Groups = append(req.Groups, gr.ID)
			}
			var parsed []grant
			for _, raw := range grants {
				pg, err := parseGrant(raw)
				if err != nil {
					return err
				}
				req.Projects = append(req.Projects, api.ProjectGrantRequest{Project: pg.project, Roles: pg.roles})
				parsed = append(parsed, pg)
			}
			res, err := client.InviteUser(cmd.Context(), req)
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), res)
			}
			out := cmd.OutOrStdout()
			ui.Successf(out, "invited %s as %s", email, role)
			if len(groups) > 0 {
				_, _ = fmt.Fprint(out, ui.KeyValues([][2]string{{"groups", strings.Join(groups, ", ")}}))
			}
			if len(parsed) > 0 {
				parts := make([]string, len(parsed))
				for i, pg := range parsed {
					parts[i] = fmt.Sprintf("%s (%s)", pg.project, strings.Join(pg.rolesShown, ", "))
				}
				_, _ = fmt.Fprint(out, ui.KeyValues([][2]string{{"projects", strings.Join(parts, ", ")}}))
			}
			printLinkResult(cmd, g, "invite", res.User.FirstName, email, res.Link, res.LinkExpiresAt, res.MailSent, "hk users resend-invite "+email)
			return nil
		},
	}
	cmd.Flags().StringVar(&role, "role", "member", "instance role: admin or member")
	cmd.Flags().StringArrayVar(&groups, "group", nil, "add to this group now (repeatable)")
	cmd.Flags().StringArrayVar(&grants, "grant", nil, "add to this project with these roles now (repeatable; needs grant-privileges in the project)")
	cmd.Flags().BoolVar(&noMail, "no-mail", false, "do not send mail even if SMTP is configured; only print the link")
	return cmd
}
