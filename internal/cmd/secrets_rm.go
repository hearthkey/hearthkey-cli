package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newSecretsRmCmd(g *globals) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "rm KEY",
		Aliases: []string{"delete", "remove"},
		Short:   "Delete a secret (asks first unless --yes)",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			key := args[0]
			if err := confirm(yes, "Delete "+key+"?", "Its history stays readable until the key is created again."); err != nil {
				return err
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			if err := client.DeleteSecret(cmd.Context(), key); err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"key": key, "deleted": true})
			}
			ui.Successf(cmd.OutOrStdout(), "deleted %s", key)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}
