package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newAccountMFARecoveryCodesCmd(g *globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "recovery-codes",
		Aliases: []string{"recovery-code"},
		Short:   "Manage the recovery codes of your account",
		Args:    cobra.NoArgs,
	}
	cmd.AddCommand(newAccountMFARecoveryCodesRegenerateCmd(g))
	return cmd
}

func newAccountMFARecoveryCodesRegenerateCmd(g *globals) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "regenerate [-y]",
		Short: "Issue a new set of recovery codes and print them once (asks first unless --yes)",
		Long: `Issues ten fresh codes and prints them once; whatever is left of the old
ones stops working. On a terminal it offers to save them to
hearthkey-recovery-codes.txt, mode 0600.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := confirm(yes, "Issue new recovery codes?",
				"The codes you have now stop working, so replace anything you have written down or stored."); err != nil {
				return err
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			var codes []string
			if err := withStepUp(cmd, client, func() error {
				var serr error
				codes, serr = client.RegenerateRecoveryCodes(cmd.Context())
				return serr
			}); err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"recoveryCodes": codes})
			}
			ui.Successf(cmd.OutOrStdout(), "issued %d new recovery codes", len(codes))
			printRecoveryCodes(cmd, codes)
			return offerRecoveryCodesFile(cmd, codes)
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}
