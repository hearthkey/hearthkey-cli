package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newInstancePrivilegesCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "privileges",
		Short: "List every instance permission granted beyond admins",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			list, err := client.ListInstancePrivileges(cmd.Context(), "", "")
			if err != nil {
				return err
			}
			if list == nil {
				list = []api.InstancePrivilege{}
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"privileges": list})
			}
			rows := make([][]string, 0, len(list))
			for _, p := range list {
				rows = append(rows, []string{p.Subject.Type, privilegeSubjectName(p), "project-create", privilegeUntil(p), p.CreatedBy.DisplayName()})
			}
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), ui.Table([]string{"TYPE", "NAME", "PRIVILEGE", "UNTIL", "GRANTED BY"}, rows))
			return nil
		},
	}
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
