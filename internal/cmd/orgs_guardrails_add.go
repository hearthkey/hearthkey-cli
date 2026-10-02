package cmd

import (
	"errors"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
)

func newOrgsGuardrailsAddCmd(g *globals) *cobra.Command {
	var appliesTo, rulesFile, name, description string
	cmd := &cobra.Command{
		Use:   "add ORG SLUG --applies-to users|identities|all --rules FILE|- [--name NAME] [--description TEXT]",
		Short: "Add a guardrail to an organization",
		Long: `--rules is a permissions document, the same JSON "hk roles show --json"
prints ("-" reads standard input), in which every rule is a forbid
("inverted": true).`,
		Example: `  echo '[{"subject": "secrets", "action": ["readValue"], "inverted": true,
         "conditions": {"environment": "prod"}}]' |
    hk orgs guardrails add acme prod-human-only --applies-to identities --rules -`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := oneOf("--applies-to", appliesTo, api.GuardrailAppliesTos); err != nil {
				return err
			}
			if rulesFile == "" {
				return errors.New("give the rules with --rules FILE, or - for standard input")
			}
			doc, err := readGuardrailRules(cmd, rulesFile)
			if err != nil {
				return err
			}
			req := api.GuardrailRequest{Slug: args[1], AppliesTo: api.GuardrailAppliesTo(appliesTo), Permissions: doc}
			if cmd.Flags().Changed("name") {
				req.Name = &name
			}
			if cmd.Flags().Changed("description") {
				req.Description = &description
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			gr, err := client.CreateGuardrail(cmd.Context(), args[0], req)
			if err != nil {
				return guardrailHint(err, args[0], args[1])
			}
			return printGuardrail(cmd, g, gr, "added the guardrail %s to %s, for %s in its projects:", gr.Slug, args[0], appliesToText(gr.AppliesTo))
		},
	}
	cmd.Flags().StringVar(&appliesTo, "applies-to", "", "who it binds: "+strings.Join(api.GuardrailAppliesTos, ", "))
	cmd.Flags().StringVar(&rulesFile, "rules", "", "permissions document as JSON, every rule a forbid (\"-\" for stdin)")
	cmd.Flags().StringVar(&name, "name", "", "display name (the slug by default)")
	cmd.Flags().StringVar(&description, "description", "", "what it is for")
	_ = cmd.MarkFlagRequired("applies-to")
	return cmd
}
