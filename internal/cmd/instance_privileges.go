package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newInstancePrivilegesCmd(g *globals) *cobra.Command {
	var flags pageFlags
	cmd := &cobra.Command{
		Use:   "privileges [--limit N] [--cursor CURSOR]",
		Short: "List every instance permission granted beyond admins",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			page, err := flags.page()
			if err != nil {
				return err
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			res, err := client.ListInstancePrivileges(cmd.Context(), "", "", page)
			if err != nil {
				return err
			}
			list, end := res.Items, endOf("privileges", res)
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), end.envelope(list))
			}
			rows := make([][]string, 0, len(list))
			for _, p := range list {
				rows = append(rows, []string{string(p.Subject.Type), privilegeSubjectName(p), strings.Join(grantPermissions(p), ", "), privilegeUntil(p), privilegeGrantedBy(p)})
			}
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), ui.Table([]string{"TYPE", "NAME", "PERMISSIONS", "UNTIL", "GRANTED BY"}, rows))
			end.hint(cmd, nil)
			return nil
		},
	}
	flags.bind(cmd.Flags())
	return cmd
}

func privilegeSubjectName(p api.InstancePrivilege) string {
	switch {
	case p.Group != nil:
		return p.Group.Slug
	case p.User != nil:
		return p.User.DisplayName()
	default:
		return p.Subject.ID
	}
}

// privilegeGrantedBy is the GRANTED BY column: who made the grant, or a
// placeholder when the server no longer knows.
func privilegeGrantedBy(p api.InstancePrivilege) string {
	if p.CreatedBy == nil {
		return ui.Dim("-")
	}
	return p.CreatedBy.DisplayName()
}

func privilegeUntil(p api.InstancePrivilege) string {
	if !p.IsTemporary || p.TemporaryAccessEndTime == nil {
		return ui.Dim("-")
	}
	when := p.TemporaryAccessEndTime.Local().Format("2006-01-02 15:04")
	if p.Expired {
		when += " (expired)"
	}
	return when
}
