package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newInstanceLicenseCheckInCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "check-in",
		Short: "Check the licence in with the licence service now",
		Long: `Does now what the server does once a day: renews the lease, or learns
that the subscription has ended. A failed attempt is recorded either way,
and "hk instance license show" says how it went.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			l, err := client.CheckInLicense(cmd.Context())
			if err != nil {
				return licenseHint(err)
			}
			if !g.json() {
				ui.Successf(cmd.OutOrStdout(), "checked in")
			}
			return printLicense(cmd, g, l)
		},
	}
}
