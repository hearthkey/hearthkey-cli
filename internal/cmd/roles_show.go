package cmd

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newRolesShowCmd(g *globals, c *contextFlags) *cobra.Command {
	var document bool
	cmd := &cobra.Command{
		Use:   "show ROLE [--json]",
		Short: "Show a role's rules as a table",
		Long: `Prints the role, what holds it, and one line per rule: what it allows or
forbids, on which subject, and where. --json prints only the permissions
document, ready to pipe into "hk roles create --file -"; -o json prints the
whole role as the API returns it.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			client, p, err := g.projectFor(ctx, c)
			if err != nil {
				return err
			}
			role, err := findRole(ctx, client, p.in(), args[0])
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if document {
				_, _ = fmt.Fprintln(out, ui.Clean(indentDocument(role.Permissions)))
				return nil
			}
			if g.json() {
				return ui.JSON(out, role)
			}
			rules, err := role.Rules()
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintln(out, ui.Title.Render(ui.Clean(role.Slug))+ui.Clean(roleSummary(role, p.org)))
			rows := make([][]string, 0, len(rules))
			for i, r := range rules {
				rows = append(rows, append([]string{strconv.Itoa(i + 1)}, ruleCells(r)...))
			}
			_, _ = fmt.Fprintln(out, ui.Table(append([]string{""}, ruleHeaders...), rows))
			return nil
		},
	}
	cmd.Flags().BoolVar(&document, "json", false, "print only the permissions document, as --file takes it")
	return cmd
}

// roleSummary is the line above the rules: what the role is called, whether
// it is built in, how many hold it and whether it is still offered.
func roleSummary(r api.Role, inOrg bool) string {
	out := ""
	if r.Name != "" {
		out += " · " + r.Name
	}
	out += " · " + roleKind(r, inOrg)
	switch r.AssignedCount {
	case 0:
		out += " · assigned to nobody"
	case 1:
		out += " · assigned to 1 member"
	default:
		out += fmt.Sprintf(" · assigned to %d members", r.AssignedCount)
	}
	if r.Hidden {
		out += " · " + hiddenCell(r)
	}
	return out
}
