package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newSecretsRmCmd(g *globals, c *contextFlags) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "rm ADDRESS",
		Aliases: []string{"delete", "remove"},
		Short:   "Delete a secret (asks first unless --yes)",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			addr, err := parseAddress(args[0])
			if err != nil {
				return err
			}
			if err := confirm(yes, "Delete "+addr.String()+"?", "Its history stays readable until the key is created again."); err != nil {
				return err
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			wc, err := g.resolveContext(cmd.Context(), client, c)
			if err != nil {
				return err
			}
			if err := client.DeleteSecret(cmd.Context(), wc.scope, addr); err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"path": addr.Path, "key": addr.Key, "deleted": true})
			}
			ui.Successf(cmd.OutOrStdout(), "deleted %s in %s:%s", addr, wc.project.label, wc.scope.Environment)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}
