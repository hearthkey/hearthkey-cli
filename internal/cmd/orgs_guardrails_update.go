package cmd

import (
	"errors"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
)

func newOrgsGuardrailsUpdateCmd(g *globals) *cobra.Command {
	var newSlug, appliesTo, rulesFile, name, description string
	cmd := &cobra.Command{
		Use:   "update ORG SLUG [--slug NEW_SLUG] [--name NAME] [--description TEXT] [--applies-to users|identities|all] [--rules FILE|-]",
		Short: "Change a guardrail's slug, name, description, who it binds or its rules",
		Long: `Changes only what is given. --rules replaces the whole rule list with a
permissions document ("-" reads standard input) in which every rule is a
forbid ("inverted": true); "hk orgs guardrails list ORG -o json" prints
the current one.`,
		Example: `  hk orgs guardrails update acme prod-human-only --applies-to all
  hk orgs guardrails update acme prod-human-only --rules rules.json`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			fs := cmd.Flags()
			var req api.GuardrailRequest
			if fs.Changed("slug") {
				if newSlug == "" {
					return errors.New("--slug needs a new slug")
				}
				req.Slug = newSlug
			}
			if fs.Changed("applies-to") {
				if err := oneOf("--applies-to", appliesTo, api.GuardrailAppliesTos); err != nil {
					return err
				}
				req.AppliesTo = api.GuardrailAppliesTo(appliesTo)
			}
			if fs.Changed("name") {
				req.Name = &name
			}
			if fs.Changed("description") {
				req.Description = &description
			}
			if fs.Changed("rules") {
				doc, err := readGuardrailRules(cmd, rulesFile)
				if err != nil {
					return err
				}
				req.Permissions = doc
			}
			if req.Slug == "" && req.AppliesTo == "" && req.Name == nil && req.Description == nil && req.Permissions == nil {
				return errors.New("nothing to change: pass --slug, --name, --description, --applies-to or --rules")
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			gr, err := client.UpdateGuardrail(cmd.Context(), args[0], args[1], req)
			if err != nil {
				target := args[1]
				if req.Slug != "" {
					target = req.Slug
				}
				var apiErr *api.Error
				if errors.As(err, &apiErr) && apiErr.Code == api.ErrGuardrailSlugTaken {
					return withHint(err, "Another guardrail of "+args[0]+" is already called "+target+"; choose another --slug")
				}
				return guardrailHint(err, args[0], args[1])
			}
			return printGuardrail(cmd, g, gr, "updated the guardrail %s of %s, for %s in its projects:", gr.Slug, args[0], appliesToText(gr.AppliesTo))
		},
	}
	fs := cmd.Flags()
	fs.StringVar(&newSlug, "slug", "", "new slug")
	fs.StringVar(&appliesTo, "applies-to", "", "who it binds: "+strings.Join(api.GuardrailAppliesTos, ", "))
	fs.StringVar(&rulesFile, "rules", "", "the new permissions document as JSON, every rule a forbid (\"-\" for stdin)")
	fs.StringVar(&name, "name", "", "display name")
	fs.StringVar(&description, "description", "", "what it is for")
	return cmd
}
