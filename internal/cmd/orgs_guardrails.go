package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newOrgsGuardrailsCmd(g *globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "guardrails",
		Aliases: []string{"guardrail"},
		Short:   "An organization's guardrails: forbid rules for everyone in its projects",
		Long: `A guardrail is a named list of forbid rules, in the project role grammar,
that the organization applies to every user, every identity, or both, in
every project it owns, whatever their roles. Forbid wins, so a guardrail
takes away and never gives. Guardrails apply inside projects only, never to
running the organization itself, so its admins can always undo one.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(newOrgsGuardrailsListCmd(g), newOrgsGuardrailsAddCmd(g), newOrgsGuardrailsRmCmd(g))
	return cmd
}

func newOrgsGuardrailsListCmd(g *globals) *cobra.Command {
	var flags searchPageFlags
	cmd := &cobra.Command{
		Use:     "list ORG [--search TEXT] [--limit N] [--cursor CURSOR]",
		Aliases: []string{"ls"},
		Short:   "List an organization's guardrails, rule by rule",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			page, err := flags.page.page()
			if err != nil {
				return err
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			res, err := client.ListGuardrails(cmd.Context(), args[0], flags.search, page)
			if err != nil {
				return err
			}
			list, end := res.Items, endOf("guardrails", res)
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), end.envelope(list))
			}
			var rows [][]string
			for _, gr := range list {
				rules, err := gr.Rules()
				if err != nil {
					return err
				}
				if len(rules) == 0 {
					rows = append(rows, []string{gr.Slug, string(gr.AppliesTo), "", "", "", "", "", ""})
				}
				for i, r := range rules {
					slug, applies := gr.Slug, string(gr.AppliesTo)
					if i > 0 {
						// One guardrail, several rules: its slug and who it
						// binds belong to the first line of the group.
						slug, applies = "", ""
					}
					rows = append(rows, append([]string{slug, applies}, ruleCells(r)...))
				}
			}
			headers := append([]string{"GUARDRAIL", "APPLIES TO"}, ruleHeaders...)
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), ui.Table(headers, rows))
			end.hint(cmd, args)
			return nil
		},
	}
	flags.bind(cmd.Flags(), "only guardrails whose name or slug contains TEXT")
	return cmd
}

// appliesToText says who a guardrail binds, as a sentence fragment.
func appliesToText(a api.GuardrailAppliesTo) string {
	switch a {
	case api.GuardrailUsers:
		return "every user"
	case api.GuardrailIdentities:
		return "every identity"
	}
	return "everyone"
}
