package cmd

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newGroupsShowCmd(g *globals) *cobra.Command {
	var flags searchPageFlags
	cmd := &cobra.Command{
		Use:   "show GROUP [--search TEXT] [--limit N] [--cursor CURSOR]",
		Short: "Show a group's members and the projects it reaches",
		Long: `Shows the group, its members and the projects it reaches. --search,
--limit and --cursor page the members; the projects are always all shown.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			page, err := flags.page.page()
			if err != nil {
				return err
			}
			client, err := g.principalClient(cmd)
			if err != nil {
				return err
			}
			group, err := resolveGroup(cmd.Context(), client, args[0])
			if err != nil {
				return err
			}
			detail, err := client.GetGroup(cmd.Context(), group.ID)
			if err != nil {
				return err
			}
			res, err := client.ListGroupMembers(cmd.Context(), group.ID, flags.search, page)
			if err != nil {
				return err
			}
			members, end := res.Items, endOf("members", res)
			out := cmd.OutOrStdout()
			if g.json() {
				// The group itself, with its members' envelope beside its
				// own fields.
				return ui.JSON(out, struct {
					api.GroupDetail
					Members []api.GroupMember `json:"members"`
					api.PageInfo
				}{GroupDetail: detail, Members: members, PageInfo: end.pageInfo()})
			}
			_, _ = fmt.Fprintln(out, ui.Title.Render(ui.Clean(detail.Name))+" "+ui.Muted.Render(detail.Slug))
			pairs := [][2]string{{"description", emptyCell(detail.Description)}}
			if detail.Organization != nil {
				// An organization's group holds no instance role.
				pairs = append(pairs, [2]string{"organization", ownerText(detail.Organization)})
			} else {
				pairs = append(pairs, [2]string{"instance role", instanceRoleCell(detail.InstanceRole)})
			}
			pairs = append(pairs, [2]string{"members", strconv.Itoa(detail.MemberCount)})
			_, _ = fmt.Fprint(out, ui.KeyValues(pairs))
			_, _ = fmt.Fprintln(out)
			_, _ = fmt.Fprintln(out, ui.Muted.Render("MEMBERS"))
			_, _ = fmt.Fprintln(out, ui.Table([]string{"MEMBER", "TYPE", "ADDED"}, memberRows(members)))
			_, _ = fmt.Fprintln(out, ui.Muted.Render("PROJECTS"))
			_, _ = fmt.Fprintln(out, ui.Table([]string{"PROJECT", "ROLES", "VIA"}, projectRows(detail.Projects)))
			end.hint(cmd, args)
			return nil
		},
	}
	flags.bind(cmd.Flags(), "only members whose name (or a user's email) contains TEXT")
	return cmd
}

// emptyCell renders a placeholder for an optional server string left blank.
func emptyCell(s string) string {
	if s == "" {
		return ui.Dim("(none)")
	}
	return s
}

func memberRows(members []api.GroupMember) [][]string {
	rows := make([][]string, 0, len(members))
	for _, m := range members {
		switch {
		case m.User != nil:
			rows = append(rows, []string{m.User.DisplayName(), "user", relativeTime(m.CreatedAt)})
		case m.Identity != nil:
			rows = append(rows, []string{m.Identity.Name, "identity", relativeTime(m.CreatedAt)})
		}
	}
	return rows
}

func projectRows(projects []api.GroupProject) [][]string {
	rows := make([][]string, 0, len(projects))
	for _, p := range projects {
		via := "direct"
		if p.Inherited && p.Organization != nil {
			via = "org " + p.Organization.Slug
		}
		rows = append(rows, []string{p.Slug, roleLabels(p.Roles), via})
	}
	return rows
}

// roleLabels renders the roles a group holds in one project as one cell.
func roleLabels(roles []api.RoleAssignment) string {
	if len(roles) == 0 {
		return ui.Dim("none")
	}
	labels := make([]string, 0, len(roles))
	for _, r := range roles {
		labels = append(labels, groupRoleLabel(r))
	}
	return strings.Join(labels, ", ")
}

// groupRoleLabel is one role assignment as a person reads it: the custom
// role's own slug in place of the generic "custom", and a note when it is
// temporary.
func groupRoleLabel(r api.RoleAssignment) string {
	name := r.Role
	if r.CustomRoleSlug != nil && *r.CustomRoleSlug != "" {
		name = *r.CustomRoleSlug
	}
	if r.IsTemporary {
		name += " (temporary)"
	}
	return name
}
