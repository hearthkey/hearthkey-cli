package api

import (
	"context"
	"net/http"
	"strconv"
	"time"
)

// Folder is one folder inside an environment.
type Folder struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Path     string  `json:"path"`
	ParentID *string `json:"parentId"`
	EnvID    string  `json:"envId"`
	// Description is optional, as Infisical has.
	Description string `json:"description"`
	// SecretCount and FolderCount are this folder's own direct children,
	// not its whole subtree.
	SecretCount int       `json:"secretCount"`
	FolderCount int       `json:"folderCount"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// ListFolders lists the folders under path, and with recursive everything
// beneath them too. It follows the cursor until the server has no more
// pages.
func (c *Client) ListFolders(ctx context.Context, s Scope, path string, recursive bool) ([]Folder, error) {
	return pages(func(cursor string) ([]Folder, string, error) {
		q := listQuery(cursor)
		q.Set("path", path)
		q.Set("recursive", strconv.FormatBool(recursive))
		var page struct {
			Folders    []Folder `json:"folders"`
			NextCursor string   `json:"nextCursor"`
		}
		err := c.do(ctx, http.MethodGet, s.path("/folders?"+q.Encode()), nil, &page)
		return page.Folders, page.NextCursor, err
	})
}
