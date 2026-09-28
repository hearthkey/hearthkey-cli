package cmd

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newFoldersCmd(g *globals) *cobra.Command {
	c := &contextFlags{}
	var tree bool
	cmd := &cobra.Command{
		Use:     "folders",
		Aliases: []string{"folder"},
		Short:   "Manage a project's folders (lists the root folder when run on its own)",
		Long: `A project has one folder tree, shared by all of its environments: each
environment keeps its own secrets inside the same folders. So these
commands take a project and no environment.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return listFolders(cmd, g, c, args, tree) },
	}
	c.bindProject(cmd.PersistentFlags())
	cmd.Flags().BoolVar(&tree, "tree", false, "draw the whole hierarchy")
	cmd.AddCommand(
		newFoldersListCmd(g, c),
		newFoldersCreateCmd(g, c),
		newFoldersMvCmd(g, c),
		newFoldersRmCmd(g, c),
	)
	return cmd
}

func newFoldersListCmd(g *globals, c *contextFlags) *cobra.Command {
	var tree bool
	cmd := &cobra.Command{
		Use:     "list [PATH] [--tree]",
		Aliases: []string{"ls"},
		Short:   "List folders under PATH (the root folder by default)",
		Args:    cobra.MaximumNArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return listFolders(cmd, g, c, args, tree) },
	}
	cmd.Flags().BoolVar(&tree, "tree", false, "draw the whole hierarchy")
	return cmd
}

// listFolders draws the whole hierarchy from one recursive call with --tree,
// or lists PATH's immediate children otherwise. A secret count spans every
// environment.
func listFolders(cmd *cobra.Command, g *globals, c *contextFlags, args []string, tree bool) error {
	ctx := cmd.Context()
	path := "/"
	if len(args) == 1 {
		var err error
		path, err = cleanFolderPath(args[0])
		if err != nil {
			return err
		}
	}
	client, p, err := g.projectFor(ctx, c)
	if err != nil {
		return err
	}
	folders, err := client.ListFolders(ctx, p.ref, path, tree)
	if err != nil {
		return err
	}
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), map[string]any{"folders": folders})
	}
	out := cmd.OutOrStdout()
	if tree {
		_, _ = fmt.Fprintln(out, renderFolderTree(path, folders))
		return nil
	}
	rows := make([][]string, len(folders))
	for i, f := range folders {
		rows[i] = []string{f.Name, strconv.Itoa(f.FolderCount), strconv.Itoa(f.SecretCount), orDim(f.Description)}
	}
	_, _ = fmt.Fprintln(out, ui.Table([]string{"NAME", "FOLDERS", "SECRETS", "DESCRIPTION"}, rows))
	return nil
}

// renderFolderTree draws root and every folder beneath it, connectors and
// all, from the flat list one recursive listing returns.
func renderFolderTree(root string, folders []api.Folder) string {
	childrenOf := map[string][]api.Folder{}
	for _, f := range folders {
		parent := parentPath(f.Path)
		childrenOf[parent] = append(childrenOf[parent], f)
	}
	var b strings.Builder
	b.WriteString(root + "\n")
	renderFolderChildren(&b, "", childrenOf[root], childrenOf)
	return strings.TrimRight(b.String(), "\n")
}

func renderFolderChildren(b *strings.Builder, prefix string, folders []api.Folder, childrenOf map[string][]api.Folder) {
	for i, f := range folders {
		last := i == len(folders)-1
		connector, nextPrefix := "├── ", prefix+"│   "
		if last {
			connector, nextPrefix = "└── ", prefix+"    "
		}
		// This builds the line itself rather than going through ui.Table, so
		// the folder name (server data) is cleaned by hand.
		fmt.Fprintf(b, "%s%s%s  %s\n", prefix, connector, ui.Clean(f.Name), pluralize(f.SecretCount, "secret"))
		renderFolderChildren(b, nextPrefix, childrenOf[f.Path], childrenOf)
	}
}

// parentPath is path's folder path, or root ("/") if it has none.
func parentPath(path string) string {
	i := strings.LastIndex(path, "/")
	if i <= 0 {
		return "/"
	}
	return path[:i]
}

// splitFolderPath splits an already-cleaned, non-root folder path into its
// parent path and its own last segment.
func splitFolderPath(path string) (parent, name string) {
	i := strings.LastIndex(path, "/")
	return parentPath(path), path[i+1:]
}

// pluralize renders a count with word made plural when n is not 1.
func pluralize(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// resolveFolder finds the folder at path by listing its parent, since the
// list API describes a folder's contents, not the folder itself.
func resolveFolder(ctx context.Context, client *api.Client, project, path string) (api.Folder, error) {
	parent, name := splitFolderPath(path)
	children, err := client.ListFolders(ctx, project, parent, false)
	if err != nil {
		return api.Folder{}, err
	}
	for _, f := range children {
		if f.Name == name {
			return f, nil
		}
	}
	return api.Folder{}, fmt.Errorf("no folder at %s", path)
}

// errRootFolder is returned by any command asked to touch the root folder,
// which always exists and is not addressed by these routes.
var errRootFolder = errors.New("the root folder always exists and cannot be created, moved or deleted")
