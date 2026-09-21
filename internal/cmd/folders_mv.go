package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newFoldersMvCmd(g *globals, c *contextFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mv PATH NEW_PATH",
		Short: "Rename or move a folder",
		Long:  "Renames when only the last segment differs, and moves the folder otherwise.",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			from, err := cleanFolderPath(args[0])
			if err != nil {
				return err
			}
			to, err := cleanFolderPath(args[1])
			if err != nil {
				return err
			}
			if from == "/" || to == "/" {
				return errRootFolder
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			wc, err := g.resolveContext(cmd.Context(), client, c)
			if err != nil {
				return err
			}
			folder, err := resolveFolder(cmd.Context(), client, wc.scope, from)
			if err != nil {
				return err
			}
			fromParent, _ := splitFolderPath(from)
			toParent, toName := splitFolderPath(to)
			patch := api.FolderPatch{}
			if toName != folder.Name {
				patch.Name = &toName
			}
			if toParent != fromParent {
				patch.ParentPath = &toParent
			}
			if patch.Name == nil && patch.ParentPath == nil {
				return fmt.Errorf("nothing to move: %s and %s are the same folder", from, to)
			}
			updated, err := client.UpdateFolder(cmd.Context(), wc.scope, folder.ID, patch)
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), updated)
			}
			ui.Successf(cmd.OutOrStdout(), "moved %s to %s", from, updated.Path)
			return nil
		},
	}
	return cmd
}
