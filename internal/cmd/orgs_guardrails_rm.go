package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newOrgsGuardrailsRmCmd(g *globals) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "rm ORG SLUG",
		Aliases: []string{"delete", "remove"},
		Short:   "Remove a guardrail (asks first unless --yes)",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			org, slug := args[0], args[1]
			if err := confirm(yes, "Remove the guardrail "+slug+" from "+org+"?", "What it forbids is allowed again wherever a role allows it."); err != nil {
				return err
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			if err := client.DeleteGuardrail(cmd.Context(), org, slug); err != nil {
				return guardrailHint(err, org, slug)
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"organization": org, "guardrail": slug, "deleted": true})
			}
			ui.Successf(cmd.OutOrStdout(), "removed the guardrail %s from %s", slug, org)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}
