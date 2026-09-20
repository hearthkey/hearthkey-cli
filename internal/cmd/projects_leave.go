package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newProjectsLeaveCmd(g *globals) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "leave [PROJECT]",
		Short: "Leave a project (asks first unless --yes)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			ref, err := g.projectArgOrDefault(cmd.Context(), client, args)
			if err != nil {
				return err
			}
			if err := confirm(yes, "Leave "+ref+"?", "You lose whatever access you have to it."); err != nil {
				return err
			}
			if err := client.LeaveProject(cmd.Context(), ref); err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"project": ref, "left": true})
			}
			ui.Successf(cmd.OutOrStdout(), "left %s", ref)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}
