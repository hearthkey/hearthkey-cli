package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newOrgsRmCmd(g *globals) *cobra.Command {
	var confirmSlug string
	cmd := &cobra.Command{
		Use:     "rm ORG --confirm SLUG",
		Aliases: []string{"delete", "remove"},
		Short:   "Delete an organization that owns nothing any more (a soft delete)",
		Long: `An organization is deleted only once it owns no projects, users,
identities or groups: move its projects out and transfer or remove its
principals first. An instance admin can restore it, or purge it for good.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			if err := client.DeleteOrganization(cmd.Context(), args[0], confirmSlug); err != nil {
				return orgHint(err, args[0])
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"organization": args[0], "deleted": true})
			}
			ui.Successf(cmd.OutOrStdout(), "deleted %s", args[0])
			return nil
		},
	}
	cmd.Flags().StringVar(&confirmSlug, "confirm", "", "the organization's slug, to confirm (required)")
	_ = cmd.MarkFlagRequired("confirm")
	return cmd
}
