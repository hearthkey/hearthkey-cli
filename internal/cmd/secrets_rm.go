package cmd

import (
	"errors"

	"github.com/charmbracelet/huh"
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
			if !yes {
				if !interactive() {
					return errors.New("no terminal to confirm on; pass --yes")
				}
				var confirm bool
				err := huh.NewForm(huh.NewGroup(
					huh.NewConfirm().Title("Delete " + key + "?").Description("Its history stays readable until the key is created again.").Value(&confirm),
				)).Run()
				if err != nil || !confirm {
					return errors.New("cancelled")
				}
			}
			client, err := g.client()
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
