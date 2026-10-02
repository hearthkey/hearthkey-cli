package cmd

import (
	"github.com/spf13/cobra"
)

func newGroupsTransferCmd(g *globals) *cobra.Command {
	var noOrg bool
	cmd := &cobra.Command{
		Use:   "transfer GROUP (--org ORG | --no-org)",
		Short: "Move a group between the instance and an organization",
		Long: transferLong + `

A group moves in only when every member is the organization's own or an
external member it allows, and it then holds no instance role.`,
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
			group, err := resolveGroup(cmd.Context(), client, args[0])
			if err != nil {
				return err
			}
			moved, err := client.TransferGroup(cmd.Context(), group.ID, orgID)
			if err != nil {
				return transferHint(err, "group")
			}
			return printTransfer(cmd, g, moved, group.Slug, where)
		},
	}
	cmd.Flags().BoolVar(&noOrg, "no-org", false, "move the group out of its organization, to the instance")
	// Its own --org, shadowing the group's: here it is where the group goes.
	cmd.Flags().String(orgFlag, "", "move the group into this organization, by slug or id")
	return cmd
}
