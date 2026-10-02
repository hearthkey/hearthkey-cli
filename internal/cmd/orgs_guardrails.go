package cmd

import (
	"errors"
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
	cmd.AddCommand(newOrgsGuardrailsListCmd(g), newOrgsGuardrailsAddCmd(g), newOrgsGuardrailsUpdateCmd(g), newOrgsGuardrailsRmCmd(g))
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

// guardrailHint words a guardrail's refusals: one that is not there, a slug
// already taken, and a rule the server found allowing something.
func guardrailHint(err error, org, slug string) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) {
		return err
	}
	org, slug = ui.Clean(org), ui.Clean(slug)
	switch apiErr.Code {
	case api.ErrGuardrailNotFound:
		return withHint(err, "`hk orgs guardrails list "+org+"` lists them")
	case api.ErrGuardrailSlugTaken:
		return withHint(err, "Choose another slug, or change the one there with `hk orgs guardrails update "+org+" "+slug+"`")
	case api.ErrGuardrailAllows:
		if i, ok := apiErr.Params["index"].(float64); ok {
			return withHint(err, fmt.Sprintf("Rule %d allows something; a guardrail only forbids, so give every rule \"inverted\": true", int(i)+1))
		}
	}
	return err
}

// readGuardrailRules reads --rules as a permissions document and refuses,
// before anything is sent, a rule that is not a forbid.
func readGuardrailRules(cmd *cobra.Command, file string) ([]byte, error) {
	doc, err := readDocument(cmd, file)
	if err != nil {
		return nil, err
	}
	rules, err := api.DecodeRules(doc)
	if err != nil {
		return nil, err
	}
	for i, r := range rules {
		if !r.Inverted {
			return nil, fmt.Errorf("rule %d (%s) allows something: a guardrail only forbids, so give every rule \"inverted\": true", i+1, ui.Clean(rulePermission(r)))
		}
	}
	return doc, nil
}

// printGuardrail reports a guardrail added or changed, rule by rule.
func printGuardrail(cmd *cobra.Command, g *globals, gr api.Guardrail, format string, args ...any) error {
	out := cmd.OutOrStdout()
	if g.json() {
		return ui.JSON(out, gr)
	}
	ui.Successf(out, format, args...)
	rules, err := gr.Rules()
	if err != nil {
		return err
	}
	for _, r := range rules {
		_, _ = fmt.Fprintln(out, "  "+ui.Clean(ruleLine(r)))
	}
	return nil
}
