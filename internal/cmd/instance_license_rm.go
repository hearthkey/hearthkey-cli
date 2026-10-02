package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newInstanceLicenseRmCmd(g *globals) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "rm",
		Aliases: []string{"delete", "remove"},
		Short:   "Remove the stored licence key (asks first unless --yes)",
		Long: `Removes the key set with "hk instance license set". Organizations that
exist keep working, access and enforcement included, but stop growing until
a key is set again.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := confirm(yes, "Remove the licence key?", "Organizations keep working but stop growing until a key is set again."); err != nil {
				return err
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			if err := client.DeleteLicense(cmd.Context()); err != nil {
				return licenseHint(err)
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"removed": true})
			}
			ui.Successf(cmd.OutOrStdout(), "removed the licence key")
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}
