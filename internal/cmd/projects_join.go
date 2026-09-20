package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newProjectsJoinCmd(g *globals) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "join PROJECT",
		Short: "Join a project as its admin (instance admins only; recorded in the audit log)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ref := args[0]
			if err := confirm(yes, "Join "+ref+"?",
				"You are an instance admin and not a member of "+ref+
					".\nJoining makes you an admin of it and is recorded in the audit log, where its other admins will see it."); err != nil {
				return err
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			if err := client.JoinProject(cmd.Context(), ref); err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"project": ref, "joined": true, "role": "admin"})
			}
			ui.Successf(cmd.OutOrStdout(), "joined %s as admin", ref)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}
