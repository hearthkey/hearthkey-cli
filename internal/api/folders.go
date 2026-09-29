package api

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
)

// ErrFolderNotEmpty is folder deletion's refusal to touch what a folder
// holds unless the caller says so with recursive.
const ErrFolderNotEmpty = "folder_not_empty"

// ListFolders lists the part of project's folders that f and p select. The
// folder calls take a project rather than a Scope: the tree is the
// project's, and none of its routes names an environment.
func (c *Client) ListFolders(ctx context.Context, project string, f FolderFilter, p Page) (List[Folder], error) {
	return pages(p, func(q url.Values) ([]Folder, PageInfo, error) {
		q.Set("path", f.Path)
		q.Set("recursive", strconv.FormatBool(f.Recursive))
		if f.Search != "" {
			q.Set("search", f.Search)
		}
		var page struct {
			Folders []Folder `json:"folders"`
			PageInfo
		}
		err := c.do(ctx, http.MethodGet, projectRoute(project, "/folders?"+q.Encode()), nil, &page)
		return page.Folders, page.PageInfo, err
	})
}

// CreateFolder creates one folder directly inside parentPath, which must
// already exist. A caller wanting mkdir -p behaviour creates each missing
// level itself, from the root down.
func (c *Client) CreateFolder(ctx context.Context, project, parentPath, name, description string) (Folder, error) {
	body := map[string]any{"path": parentPath, "name": name, "description": description}
	var f Folder
	err := c.do(ctx, http.MethodPost, projectRoute(project, "/folders"), body, &f)
	return f, err
}

// UpdateFolder renames and/or moves a folder, addressed by id.
func (c *Client) UpdateFolder(ctx context.Context, project, id string, patch UpdateFolderRequest) (Folder, error) {
	var f Folder
	err := c.do(ctx, http.MethodPatch, projectRoute(project, "/folders/"+url.PathEscape(id)), patch.body(), &f)
	return f, err
}

// DeleteFolder deletes a folder, and with recursive everything in it too.
func (c *Client) DeleteFolder(ctx context.Context, project, id string, recursive bool) error {
	path := projectRoute(project, "/folders/"+url.PathEscape(id))
	if recursive {
		path += "?recursive=true"
	}
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}
