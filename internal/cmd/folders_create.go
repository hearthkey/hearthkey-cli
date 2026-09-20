package cmd

import (
	"context"
	"errors"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newFoldersCreateCmd(g *globals, c *contextFlags) *cobra.Command {
	var description string
	cmd := &cobra.Command{
		Use:   "create PATH [--description TEXT]",
		Short: "Create a folder, making missing parents like mkdir -p",
		Args:  cobra.ExactArgs(1),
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
			f, err := createFolderPath(cmd.Context(), client, wc.scope, path, description)
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), f)
			}
			ui.Successf(cmd.OutOrStdout(), "created folder %s in %s:%s", path, wc.project.label, wc.scope.Environment)
			return nil
		},
	}
	cmd.Flags().StringVar(&description, "description", "", "description for the new folder")
	return cmd
}

// createFolderPath makes every missing level on the way to path, like
// mkdir -p: a level that already exists is left alone, and only the last
// one gets description.
func createFolderPath(ctx context.Context, client *api.Client, scope api.Scope, path, description string) (api.Folder, error) {
	segments := strings.Split(strings.Trim(path, "/"), "/")
	level := "/"
	var folder api.Folder
	for i, seg := range segments {
		parent := level
		if level == "/" {
			level = "/" + seg
		} else {
			level += "/" + seg
		}
		desc := ""
		if i == len(segments)-1 {
			desc = description
		}
		f, err := client.CreateFolder(ctx, scope, parent, seg, desc)
		var apiErr *api.Error
		switch {
		case err == nil:
			folder = f
		case errors.As(err, &apiErr) && apiErr.Code == "folder_exists":
			continue
		default:
			return api.Folder{}, err
		}
	}
	if folder.ID == "" {
		// Every level already existed: mkdir -p is silent about that, but
		// the caller still gets the folder back.
		return resolveFolder(ctx, client, scope, path)
	}
	return folder, nil
}
