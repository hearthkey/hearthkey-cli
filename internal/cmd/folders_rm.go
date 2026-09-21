package cmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newFoldersRmCmd(g *globals, c *contextFlags) *cobra.Command {
	var recursive, yes bool
	cmd := &cobra.Command{
		Use:     "rm PATH [-r] [-y]",
		Aliases: []string{"delete", "remove"},
		Short:   "Delete a folder (refuses a non-empty one without -r)",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := cleanFolderPath(args[0])
			if err != nil {
				return err
			}
			if path == "/" {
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
			folder, err := resolveFolder(cmd.Context(), client, wc.scope, path)
			if err != nil {
				return err
			}
			description := "Its history stays readable until purged."
			if recursive {
				descendants, err := client.ListFolders(cmd.Context(), wc.scope, path, true)
				if err != nil {
					return err
				}
				secrets := folder.SecretCount
				for _, f := range descendants {
					secrets += f.SecretCount
				}
				description = fmt.Sprintf("This deletes %s in %d folder(s), including %s itself.", pluralize(secrets, "secret"), len(descendants)+1, path)
			} else if folder.SecretCount > 0 || folder.FolderCount > 0 {
				description = "It is not empty; add -r to delete everything in it too."
			}
			if err := confirm(yes, "Delete "+path+"?", description); err != nil {
				return err
			}
			if err := client.DeleteFolder(cmd.Context(), wc.scope, folder.ID, recursive); err != nil {
				return notEmptyHint(err)
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"path": path, "deleted": true})
			}
			ui.Successf(cmd.OutOrStdout(), "deleted %s", path)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&recursive, "recursive", "r", false, "delete everything inside it too")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}

// notEmptyHint adds the way forward to the server's refusal to delete a
// folder that still holds something, the way missingFolderHint does for
// "secrets set" against folder_not_found.
func notEmptyHint(err error) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) || apiErr.Code != api.ErrFolderNotEmpty {
		return err
	}
	return withHint(err, "Repeat with -r to delete what is in it")
}
