package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newOrgsRestoreCmd(g *globals) *cobra.Command {
	var slug string
	cmd := &cobra.Command{
		Use:   "restore ORG [--slug NEW_SLUG]",
		Short: "Undelete an organization (instance admins only)",
		Long:  `--slug restores it under a new slug, for when the old one has been taken since.`,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			o, err := client.RestoreOrganization(cmd.Context(), args[0], slug)
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), o)
			}
			ui.Successf(cmd.OutOrStdout(), "restored %s", o.Slug)
			return nil
		},
	}
	cmd.Flags().StringVar(&slug, "slug", "", "restore it under this slug")
	return cmd
}
