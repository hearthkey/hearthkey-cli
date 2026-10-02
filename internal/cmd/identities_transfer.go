package cmd

import (
	"github.com/spf13/cobra"
)

func newIdentitiesTransferCmd(g *globals) *cobra.Command {
	var noOrg bool
	cmd := &cobra.Command{
		Use:   "transfer IDENTITY (--org ORG | --no-org)",
		Short: "Move an identity between the instance and an organization",
		Long: transferLong + `

Its client id, secret and tokens are unchanged.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			orgID, where, err := transferTarget(cmd, client, noOrg)
			if err != nil {
				return err
			}
			id, err := resolveIdentity(cmd.Context(), client, args[0])
			if err != nil {
				return err
			}
			moved, err := client.TransferIdentity(cmd.Context(), id.ID, orgID)
			if err != nil {
				return transferHint(err, "identity")
			}
			return printTransfer(cmd, g, moved, id.Name, where)
		},
	}
	cmd.Flags().BoolVar(&noOrg, "no-org", false, "move the identity out of its organization, to the instance")
	// Its own --org, shadowing the group's: here it is where the identity goes.
	cmd.Flags().String(orgFlag, "", "move the identity into this organization, by slug or id")
	return cmd
}
