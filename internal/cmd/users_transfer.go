package cmd

import (
	"github.com/spf13/cobra"
)

func newUsersTransferCmd(g *globals) *cobra.Command {
	var noOrg bool
	cmd := &cobra.Command{
		Use:   "transfer USER (--org ORG | --no-org)",
		Short: "Move a user between the instance and an organization",
		Long: transferLong + `

A user moved in keeps their account and sign-in, and their instance role
becomes an organization membership with the member role.`,
		Example: `  hk users transfer dana@example.com --org acme
  hk users transfer dana@example.com --no-org`,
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
			u, err := resolveUser(cmd.Context(), client, args[0])
			if err != nil {
				return err
			}
			moved, err := client.TransferUser(cmd.Context(), u.ID, orgID)
			if err != nil {
				return transferHint(err, "user")
			}
			return printTransfer(cmd, g, moved, u.Email, where)
		},
	}
	cmd.Flags().BoolVar(&noOrg, "no-org", false, "move the user out of their organization, to the instance")
	// Its own --org, shadowing the group's: here it is where the user goes.
	cmd.Flags().String(orgFlag, "", "move the user into this organization, by slug or id")
	return cmd
}
