package api

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// ErrFolderNotEmpty is folder deletion's refusal to touch what a folder
// holds unless the caller says so with recursive.
const ErrFolderNotEmpty = "folder_not_empty"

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

// CreateFolder creates one folder directly inside parentPath, which must
// already exist. A caller wanting mkdir -p behaviour creates each missing
// level itself, from the root down.
func (c *Client) CreateFolder(ctx context.Context, s Scope, parentPath, name, description string) (Folder, error) {
	body := map[string]any{"path": parentPath, "name": name, "description": description}
	var f Folder
	err := c.do(ctx, http.MethodPost, s.path("/folders"), body, &f)
	return f, err
}

// FolderPatch is a folder update, a rename and/or a move: a nil field
// leaves it alone.
type FolderPatch struct {
	Name        *string
	Description *string
	ParentPath  *string
}

func (p FolderPatch) body() map[string]any {
	body := map[string]any{}
	if p.Name != nil {
		body["name"] = *p.Name
	}
	if p.Description != nil {
		body["description"] = *p.Description
	}
	if p.ParentPath != nil {
		body["parentPath"] = *p.ParentPath
	}
	return body
}

// UpdateFolder renames and/or moves a folder, addressed by id.
func (c *Client) UpdateFolder(ctx context.Context, s Scope, id string, patch FolderPatch) (Folder, error) {
	var f Folder
	err := c.do(ctx, http.MethodPatch, s.path("/folders/"+url.PathEscape(id)), patch.body(), &f)
	return f, err
}

// DeleteFolder deletes a folder, and with recursive everything in it too.
func (c *Client) DeleteFolder(ctx context.Context, s Scope, id string, recursive bool) error {
	path := s.path("/folders/" + url.PathEscape(id))
	if recursive {
		path += "?recursive=true"
	}
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}
