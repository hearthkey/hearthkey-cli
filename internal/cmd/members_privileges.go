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
			resolved, err := who.resolve(ctx, client, p.in())
			if err != nil {
				return err
			}
			member, err := findMembership(ctx, client, p.in(), resolved)
			if err != nil {
				return err
			}
			res, err := client.ListPrivileges(ctx, p.in(), member.ID, page)
			if err != nil {
				return err
			}
			privileges, end := res.Items, endOf("privileges", res)
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), end.envelope(privileges))
			}
			// On an organization, each privilege also says where it applies:
			// the organization itself, or every project it owns.
			var rows [][]string
			for _, privilege := range privileges {
				rules, err := privilege.Rules()
				if err != nil {
					return err
				}
				if len(rules) == 0 {
					rules = []api.Rule{{}}
				}
				for i, r := range rules {
					slug, until, target := privilege.Slug, memberPrivilegeUntil(privilege), privilegeTarget(privilege, p.label)
					if i > 0 {
						// One privilege, several rules: the slug, the expiry and
						// the target belong to the first line of the group.
						slug, until, target = "", "", ""
					}
					cells := []string{"", "", "", "", "", ""}
					if r.Subject != "" || len(r.Action) > 0 {
						cells = ruleCells(r)
					}
					row := append(append([]string{slug}, cells...), until)
					if p.org {
						row = append(row, target)
					}
					rows = append(rows, row)
				}
			}
			headers := append(append([]string{"PRIVILEGE"}, ruleHeaders...), "UNTIL")
			if p.org {
				headers = append(headers, "APPLIES IN")
			}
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

// privilegeTarget is where an organization membership's privilege applies:
// the organization itself, or every project it owns.
func privilegeTarget(p api.Privilege, org string) string {
	if p.Target == api.TargetProjects {
		return "every project"
	}
	return "org " + org
}
