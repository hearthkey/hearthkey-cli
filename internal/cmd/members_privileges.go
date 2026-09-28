package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newMembersPrivilegesCmd(g *globals, c *contextFlags) *cobra.Command {
	var who principalFlags
	var flags pageFlags
	cmd := &cobra.Command{
		Use:     "privileges (--user USER | --identity IDENTITY | --group GROUP) [--limit N] [--cursor CURSOR]",
		Aliases: []string{"privilege"},
		Short:   "List one member's additional privileges, rule by rule",
		Long: `Shows the rules granted to this member alone, beside whatever their
roles give them. An expired privilege stays listed, marked, until someone
removes it, because who had access last week is a question worth asking.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			page, err := flags.page()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			client, p, err := g.projectFor(ctx, c)
			if err != nil {
				return err
			}
			resolved, err := who.resolve(ctx, client, p.ref)
			if err != nil {
				return err
			}
			member, err := findMembership(ctx, client, p.ref, resolved)
			if err != nil {
				return err
			}
			res, err := client.ListPrivileges(ctx, p.ref, member.ID, page)
			if err != nil {
				return err
			}
			privileges, end := res.Items, endOf("privileges", res, page)
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), end.envelope(privileges))
			}
			var rows [][]string
			for _, privilege := range privileges {
				rules, err := privilege.Rules()
				if err != nil {
					return err
				}
				if len(rules) == 0 {
					rows = append(rows, append([]string{privilege.Slug, "", "", "", "", "", ""}, memberPrivilegeUntil(privilege)))
					continue
				}
				for i, r := range rules {
					slug := privilege.Slug
					until := memberPrivilegeUntil(privilege)
					if i > 0 {
						// One privilege, several rules: the slug and the
						// expiry belong to the first line of the group.
						slug, until = "", ""
					}
					rows = append(rows, append(append([]string{slug}, ruleCells(r)...), until))
				}
			}
			headers := append(append([]string{"PRIVILEGE"}, ruleHeaders...), "UNTIL")
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), ui.Table(headers, rows))
			end.hint(cmd, nil)
			return nil
		},
	}
	who.bind(cmd.Flags())
	flags.bind(cmd.Flags())
	return cmd
}

// memberPrivilegeUntil is when a membership privilege runs out, for the table.
func memberPrivilegeUntil(p api.Privilege) string {
	switch {
	case p.Expired:
		return "expired"
	case p.TemporaryAccessEndTime != nil:
		return untilTime(*p.TemporaryAccessEndTime)
	}
	return ui.Dim("-")
}
