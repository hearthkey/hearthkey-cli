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
		Long: `Refuses a folder that holds a subfolder, or a secret in any environment,
unless -r is given; -r deletes everything beneath it, the secrets of every
environment included.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := cleanFolderPath(args[0])
			if err != nil {
				return err
			}
			if path == "/" {
				return errRootFolder
			}
			client, p, err := g.projectFor(cmd.Context(), c)
			if err != nil {
				return err
			}
			folder, err := resolveFolder(cmd.Context(), client, p.ref, path)
			if err != nil {
				return err
			}
			var descendants []api.Folder
			if recursive {
				list, err := client.ListFolders(cmd.Context(), p.ref, api.FoldersQuery{Path: path, Recursive: true}, api.Page{})
				if err != nil {
					return err
				}
				descendants = list.Items
			}
			description := deleteFolderDescription(path, p.label, folder, descendants, recursive)
			if err := confirm(yes, "Delete "+path+"?", description); err != nil {
				return err
			}
			if err := client.DeleteFolder(cmd.Context(), p.ref, folder.ID, recursive); err != nil {
				return notEmptyHint(err)
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"path": path, "deleted": true})
			}
			ui.Successf(cmd.OutOrStdout(), "deleted %s", path)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&recursive, "recursive", "r", false, "delete everything inside it too, in every environment")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}

// deleteFolderDescription is what "folders rm" says under its question. A
// recursive delete counts what it takes from the folder and descendants'
// own counts, which span every environment but only take in the secrets
// the caller may describe.
func deleteFolderDescription(path, project string, folder api.Folder, descendants []api.Folder, recursive bool) string {
	if recursive {
		secrets := folder.SecretCount
		for _, f := range descendants {
			secrets += f.SecretCount
		}
		return fmt.Sprintf("This deletes %s in %d folder(s), including %s itself, across every environment of %s.",
			pluralize(secrets, "secret"), len(descendants)+1, path, project)
	}
	if folder.SecretCount > 0 || folder.FolderCount > 0 {
		return "It is not empty; add -r to delete everything in it too, in every environment."
	}
	return "Its history stays readable until purged."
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
