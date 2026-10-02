package cmd

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

// roleFlags are the principal and the roles, which add and set-roles share.
type roleFlags struct {
	who          principalFlags
	roles        []string
	projectRoles []string
	temporarily  string
}

func (f *roleFlags) bind(cmd *cobra.Command) {
	f.who.bind(cmd.Flags())
	cmd.Flags().StringSliceVar(&f.roles, "role", nil, "role slug to give, repeatable and comma-separated (admin, member alias developer, viewer, no-access, or a custom slug; with --org: admin, member or no-access)")
	cmd.Flags().StringSliceVar(&f.projectRoles, "project-role", nil, "with --org: project role held in every project the organization owns, repeatable and comma-separated (a built-in or one of the organization's custom roles)")
	cmd.Flags().StringVar(&f.temporarily, "for", "", "give the roles for this long only, such as 30m, 4h or 7d")
}

// request reads the flags as the roles to send: --role as project roles on
// a project, as organization roles on an organization, and --project-role
// (an organization's only) as the project roles it holds everywhere. need
// says whether --role must be given; set-roles on an organization may
// replace either set alone.
func (f *roleFlags) request(ctx context.Context, client *api.Client, p projectRef, needRole bool) (roles, projectRoles []api.RoleAssignmentRequest, err error) {
	if !p.org {
		if len(f.projectRoles) > 0 {
			return nil, nil, errors.New("--project-role belongs to an organization membership (--org); on a project, give the roles with --role")
		}
		roles, err = resolveRoles(ctx, client, p.in(), f.roles, f.temporarily)
		return roles, nil, err
	}
	if len(f.roles) == 0 && (needRole || len(f.projectRoles) == 0) {
		return nil, nil, errors.New("name the organization role with --role: admin, member or no-access (no-access gives project roles alone)")
	}
	if len(f.roles) > 0 {
		if roles, err = resolveOrgRoles(f.roles, f.temporarily); err != nil {
			return nil, nil, err
		}
	}
	if len(f.projectRoles) > 0 {
		if projectRoles, err = resolveRoles(ctx, client, p.in(), f.projectRoles, f.temporarily); err != nil {
			return nil, nil, err
		}
	}
	return roles, projectRoles, nil
}

func newMembersAddCmd(g *globals, c *contextFlags) *cobra.Command {
	var flags roleFlags
	cmd := &cobra.Command{
		Use:   "add (--user USER | --identity IDENTITY | --group GROUP) --role ROLE[,ROLE]... [--project-role ROLE]... [--for DURATION]",
		Short: "Add a user, identity or group to the project or organization",
		Long: `The roles are the built-in admin, member (also accepted as developer,
which is what the web UI calls it), viewer and no-access, or any custom
role of the project. --for makes every role named here temporary.

With --org, --role is the organization role (admin, member or no-access)
and --project-role names the project roles the member then holds in every
project the organization owns. A principal from outside the organization
becomes an external member, which its policy may refuse.`,
		Example: `  hk members add --user dana@example.com --role developer --for 4h -p billing-service
  hk members add --identity jellyfin --role no-access
  hk members add --org acme --group platform --role no-access --project-role viewer`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			if err := checkTemporary(flags.temporarily); err != nil {
				return err
			}
			if len(flags.roles) == 0 {
				return errors.New("name at least one role with --role")
			}
			client, p, err := g.projectFor(ctx, c)
			if err != nil {
				return err
			}
			who, err := flags.who.resolve(ctx, client, p.in())
			if err != nil {
				return err
			}
			roles, projectRoles, err := flags.request(ctx, client, p, true)
			if err != nil {
				return err
			}
			member, err := client.CreateMembership(ctx, p.in(), api.CreateMembershipRequest{Subject: who.Principal, Roles: roles, ProjectRoles: projectRoles})
			if err != nil {
				return externalMembersHint(err)
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), member)
			}
			ui.Successf(cmd.OutOrStdout(), "added %s to %s as %s", memberName(member, who), p.label, membershipRoles(member, p.org))
			return nil
		},
	}
	flags.bind(cmd)
	return cmd
}

func newMembersSetRolesCmd(g *globals, c *contextFlags) *cobra.Command {
	var flags roleFlags
	cmd := &cobra.Command{
		Use:   "set-roles (--user USER | --identity IDENTITY | --group GROUP) [--role ROLE[,ROLE]...] [--project-role ROLE]... [--for DURATION]",
		Short: "Replace the whole set of roles a member holds",
		Long: `Whatever roles the member held are replaced by the ones named here.
Additional privileges are left alone; "hk members revoke" removes those.
With --org, --role replaces the organization roles and --project-role the
project roles held in every owned project; either may be given alone.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			if err := checkTemporary(flags.temporarily); err != nil {
				return err
			}
			if c.org == "" && len(flags.roles) == 0 {
				return errors.New("name at least one role with --role")
			}
			client, p, err := g.projectFor(ctx, c)
			if err != nil {
				return err
			}
			who, err := flags.who.resolve(ctx, client, p.in())
			if err != nil {
				return err
			}
			member, err := findMembership(ctx, client, p.in(), who)
			if err != nil {
				return err
			}
			roles, projectRoles, err := flags.request(ctx, client, p, false)
			if err != nil {
				return err
			}
			var req api.UpdateMembershipRequest
			if roles != nil {
				req.Roles = &roles
			}
			if projectRoles != nil {
				req.ProjectRoles = &projectRoles
			}
			member, err = client.UpdateMembership(ctx, p.in(), member.ID, req)
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), member)
			}
			ui.Successf(cmd.OutOrStdout(), "%s now holds %s in %s", memberName(member, who), membershipRoles(member, p.org), p.label)
			return nil
		},
	}
	flags.bind(cmd)
	return cmd
}

// membershipRoles reads back what a membership now holds: its roles, and on
// an organization its project roles after them.
func membershipRoles(m api.Membership, org bool) string {
	if !org {
		return grantedRoles(m.Roles)
	}
	out := grantedRoles(m.Roles, orgRoleName)
	if len(m.ProjectRoles) > 0 {
		out += ", and " + grantedRoles(m.ProjectRoles) + " in every project it owns"
	}
	return out
}

// orgRoleName labels an organization role, which keeps its own slug.
func orgRoleName(r api.RoleAssignment) string { return r.Slug() }

// externalMembersHint adds the way forward to a refusal to add someone from
// outside the organization while its policy allows no external members.
func externalMembersHint(err error) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) || apiErr.Code != api.ErrExternalMembersNotAllowed {
		return err
	}
	org, _ := apiErr.Params["organizationSlug"].(string)
	if org == "" {
		org = "ORG"
	}
	return withHint(err, "The organization allows only its own principals; an admin there allows others with `hk orgs policy set "+ui.Clean(org)+" --external-members`")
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
// run out. A role is labelled the way a project names it (developer for
// member) unless label says otherwise.
func grantedRoles(roles []api.RoleAssignment, label ...func(api.RoleAssignment) string) string {
	name := func(r api.RoleAssignment) string { return roleLabel(r.Slug()) }
	if len(label) > 0 {
		name = label[0]
	}
	names := make([]string, 0, len(roles))
	var until *time.Time
	window := ""
	for _, r := range roles {
		names = append(names, name(r))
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
