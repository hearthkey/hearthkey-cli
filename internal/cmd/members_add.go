package cmd

import (
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

// roleFlags are the principal and the roles, which add and set-roles share.
type roleFlags struct {
	who         principalFlags
	roles       []string
	temporarily string
}

func (f *roleFlags) bind(cmd *cobra.Command) {
	f.who.bind(cmd.Flags())
	cmd.Flags().StringSliceVar(&f.roles, "role", nil, "role slug to give, repeatable and comma-separated (admin, member alias developer, viewer, no-access, or a custom slug)")
	cmd.Flags().StringVar(&f.temporarily, "for", "", "give the roles for this long only, such as 30m, 4h or 7d")
	_ = cmd.MarkFlagRequired("role")
}

func newMembersAddCmd(g *globals, c *contextFlags) *cobra.Command {
	var flags roleFlags
	cmd := &cobra.Command{
		Use:   "add (--user USER | --identity IDENTITY | --group GROUP) --role ROLE[,ROLE]... [--for DURATION]",
		Short: "Add a user, identity or group to the project",
		Long: `The roles are the built-in admin, member (also accepted as developer,
which is what the web UI calls it), viewer and no-access, or any custom
role of the project. --for makes every role named here temporary.`,
		Example: `  hk members add --user dana@example.com --role developer --for 4h -p billing-service
  hk members add --identity jellyfin --role no-access`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			if err := checkTemporary(flags.temporarily); err != nil {
				return err
			}
			client, p, err := g.projectFor(ctx, c)
			if err != nil {
				return err
			}
			who, err := flags.who.resolve(ctx, client, p.ref)
			if err != nil {
				return err
			}
			roles, err := resolveRoles(ctx, client, p.ref, flags.roles, flags.temporarily)
			if err != nil {
				return err
			}
			member, err := client.CreateMembership(ctx, p.ref, who.Principal, roles)
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), member)
			}
			ui.Successf(cmd.OutOrStdout(), "added %s to %s as %s", memberName(member, who), p.label, grantedRoles(member.Roles))
			return nil
		},
	}
	flags.bind(cmd)
	return cmd
}

func newMembersSetRolesCmd(g *globals, c *contextFlags) *cobra.Command {
	var flags roleFlags
	cmd := &cobra.Command{
		Use:   "set-roles (--user USER | --identity IDENTITY | --group GROUP) --role ROLE[,ROLE]... [--for DURATION]",
		Short: "Replace the whole set of roles a member holds",
		Long: `Whatever roles the member held are replaced by the ones named here.
Additional privileges are left alone; "hk members revoke" removes those.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			if err := checkTemporary(flags.temporarily); err != nil {
				return err
			}
			client, p, err := g.projectFor(ctx, c)
			if err != nil {
				return err
			}
			who, err := flags.who.resolve(ctx, client, p.ref)
			if err != nil {
				return err
			}
			member, err := findMembership(ctx, client, p.ref, who)
			if err != nil {
				return err
			}
			roles, err := resolveRoles(ctx, client, p.ref, flags.roles, flags.temporarily)
			if err != nil {
				return err
			}
			member, err = client.SetMembershipRoles(ctx, p.ref, member.ID, roles)
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), member)
			}
			ui.Successf(cmd.OutOrStdout(), "%s now holds %s in %s", memberName(member, who), grantedRoles(member.Roles), p.label)
			return nil
		},
	}
	flags.bind(cmd)
	return cmd
}

// memberName is the member as output names them: what the server calls
// them, or what the person typed when the server said nothing.
func memberName(m api.Membership, who principal) string {
	if name := m.Name(); name != "" && name != m.Subject.ID {
		return name
	}
	return who.label
}

// grantedRoles reads back the roles a membership now holds, and when they
// run out.
func grantedRoles(roles []api.RoleAssignment) string {
	names := make([]string, 0, len(roles))
	var until *time.Time
	window := ""
	for _, r := range roles {
		names = append(names, roleLabel(r.Slug()))
		if r.TemporaryAccessEndTime != nil && until == nil {
			until, window = r.TemporaryAccessEndTime, r.TemporaryRange
		}
	}
	out := strings.Join(names, ", ")
	if until != nil {
		out += " until " + until.Local().Format("2006-01-02 15:04")
		if window != "" {
			out += " (" + window + ")"
		}
	}
	return out
}
