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
	return &cobra.Command{
		Use:   "show GROUP",
		Short: "Show a group's members and the projects it reaches",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.client(cmd.Context())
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
			members, err := client.ListGroupMembers(cmd.Context(), group.ID)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if g.json() {
				return ui.JSON(out, struct {
					api.GroupDetail
					Members []api.GroupMember `json:"members"`
				}{GroupDetail: detail, Members: members})
			}
			_, _ = fmt.Fprintln(out, ui.Title.Render(ui.Clean(detail.Name))+" "+ui.Muted.Render(detail.Slug))
			_, _ = fmt.Fprint(out, ui.KeyValues([][2]string{
				{"description", emptyCell(detail.Description)},
				{"instance role", instanceRoleCell(detail.InstanceRole)},
				{"members", strconv.Itoa(detail.MemberCount)},
			}))
			_, _ = fmt.Fprintln(out)
			_, _ = fmt.Fprintln(out, ui.Muted.Render("MEMBERS"))
			_, _ = fmt.Fprintln(out, ui.Table([]string{"MEMBER", "TYPE", "ADDED"}, memberRows(members)))
			_, _ = fmt.Fprintln(out, ui.Muted.Render("PROJECTS"))
			_, _ = fmt.Fprintln(out, ui.Table([]string{"PROJECT", "ROLES"}, projectRows(detail.Projects)))
			return nil
		},
	}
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
			rows = append(rows, []string{m.User.Name, "user", relativeTime(m.CreatedAt)})
		case m.Identity != nil:
			rows = append(rows, []string{m.Identity.Name, "identity", relativeTime(m.CreatedAt)})
		}
	}
	return rows
}

func projectRows(projects []api.GroupProject) [][]string {
	rows := make([][]string, 0, len(projects))
	for _, p := range projects {
		rows = append(rows, []string{p.Slug, roleLabels(p.Roles)})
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
		labels = append(labels, roleLabel(r))
	}
	return strings.Join(labels, ", ")
}

// roleLabel is one role assignment as a person reads it: the custom role's
// own slug in place of the generic "custom", and a note when it is temporary.
func roleLabel(r api.RoleAssignment) string {
	name := r.Role
	if r.CustomRoleSlug != nil && *r.CustomRoleSlug != "" {
		name = *r.CustomRoleSlug
	}
	if r.IsTemporary {
		name += " (temporary)"
	}
	return name
}
