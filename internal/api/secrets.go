package api

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Scope is the project and environment a secret call acts in.
// Project is an id or a slug; Environment is an environment slug.
type Scope struct {
	Project     string
	Environment string
}

// path builds a route under the scope, with both names escaped so neither
// can reach another project or environment.
func (s Scope) path(suffix string) string {
	return projectRoute(s.Project, "/environments/"+url.PathEscape(s.Environment)+suffix)
}

// Address is where a secret lives: the folder path, always with a leading
// slash, and the key inside it.
type Address struct {
	Path string
	Key  string
}

// String renders an address the way a person types it.
func (a Address) String() string {
	if a.Path == "" || a.Path == "/" {
		return "/" + a.Key
	}
	return a.Path + "/" + a.Key
}

// urlPath is the address as request path segments, each escaped on its own
// so a folder or key containing a slash stays one segment.
//
// A key that is exactly "versions" is the one exception: left as its own
// segment, the request would be indistinguishable from the history of the
// secret one level up (the "/versions" rule, P2 §2), since both end in the
// literal suffix "/versions". So when there is a folder level to merge with,
// the slash before the key is escaped instead of literal, joining the two
// into one segment; at the root there is no such level and none of the
// server's other addresses can collide with it, so it stays plain.
func (a Address) urlPath() string {
	var segments []string
	for seg := range strings.SplitSeq(strings.Trim(a.Path, "/"), "/") {
		if seg != "" {
			segments = append(segments, seg)
		}
	}
	var b strings.Builder
	if a.Key == "versions" && len(segments) > 0 {
		last := len(segments) - 1
		for _, seg := range segments[:last] {
			b.WriteString("/" + url.PathEscape(seg))
		}
		b.WriteString("/" + url.PathEscape(segments[last]) + "%2F" + url.PathEscape(a.Key))
		return b.String()
	}
	for _, seg := range segments {
		b.WriteString("/" + url.PathEscape(seg))
	}
	b.WriteString("/" + url.PathEscape(a.Key))
	return b.String()
}

// Error codes the CLI knows a next step for.
const (
	ErrAcknowledgementRequired = "key_acknowledgement_required"
	ErrFolderNotFound          = "folder_not_found"
	ErrSecretExists            = "secret_exists"
)

// ListSecrets lists the part of one environment's secrets that f and p
// select, without values.
func (c *Client) ListSecrets(ctx context.Context, s Scope, f SecretsQuery, p Page) (List[Secret], error) {
	return pages(p, func(q url.Values) ([]Secret, listPage, error) {
		q.Set("path", f.Path)
		q.Set("recursive", strconv.FormatBool(f.Recursive))
		if f.Search != "" {
			q.Set("search", f.Search)
		}
		var page struct {
			Secrets []Secret `json:"secrets"`
			listPage
		}
		err := c.do(ctx, http.MethodGet, s.path("/secrets?"+q.Encode()), nil, &page)
		return page.Secrets, page.listPage, err
	})
}

// GetSecret reads one secret; version 0 is the current one.
func (c *Client) GetSecret(ctx context.Context, s Scope, a Address, version int) (SecretValue, error) {
	var v SecretValue
	path := s.path("/secrets" + a.urlPath())
	if version > 0 {
		path += "?version=" + strconv.Itoa(version)
	}
	err := c.do(ctx, http.MethodGet, path, nil, &v)
	return v, err
}

// PutSecret creates or updates a secret, reporting whether it was created.
func (c *Client) PutSecret(ctx context.Context, s Scope, a Address, req PutSecretRequest) (write SecretWrite, created bool, err error) {
	status, err := c.doStatus(ctx, http.MethodPut, s.path("/secrets"+a.urlPath()), req.body(), &write)
	return write, status == http.StatusCreated, err
}

// DeleteSecret deletes a secret.
func (c *Client) DeleteSecret(ctx context.Context, s Scope, a Address) error {
	return c.do(ctx, http.MethodDelete, s.path("/secrets"+a.urlPath()), nil, nil)
}

// SecretVersions lists a secret's history, newest first.
func (c *Client) SecretVersions(ctx context.Context, s Scope, a Address) (SecretVersions, error) {
	var v SecretVersions
	err := c.do(ctx, http.MethodGet, s.path("/secrets"+a.urlPath()+"/versions"), nil, &v)
	return v, err
}

// ExportSecrets fetches the current values under paths in one pass, with
// recursive everything beneath each of them. It follows the cursor until
// the server has no more pages, so a caller is never handed part of what it
// asked for.
func (c *Client) ExportSecrets(ctx context.Context, s Scope, paths []string, recursive bool) ([]ExportedSecret, error) {
	if paths == nil {
		paths = []string{}
	}
	list, err := pages(Page{}, func(q url.Values) ([]ExportedSecret, listPage, error) {
		var page struct {
			Secrets []ExportedSecret `json:"secrets"`
			listPage
		}
		body := map[string]any{"paths": paths, "recursive": recursive}
		err := c.do(ctx, http.MethodPost, s.path("/secrets:export?"+q.Encode()), body, &page)
		return page.Secrets, page.listPage, err
	})
	return list.Items, err
}

// MoveSecrets moves the named keys from one folder to another, within the
// scope's environment, keeping their names; it never creates the
// destination folder.
func (c *Client) MoveSecrets(ctx context.Context, s Scope, from, to string, keys []string) (moved int, err error) {
	var res struct {
		Moved int `json:"moved"`
	}
	body := map[string]any{"from": from, "to": to, "keys": keys}
	err = c.do(ctx, http.MethodPost, s.path("/secrets:move"), body, &res)
	return res.Moved, err
}

// overviewRow is one row of an overview page: a folder or a key.
type overviewRow struct {
	folder *OverviewFolder
	key    *OverviewKey
}

// SecretsOverview lists the part of path's keys and immediate subfolders
// that p selects, across every environment of project, without fetching a
// value. It pages like any list, the folders first, and the pages are
// merged back into one Overview. Unlike the other secret calls it spans the
// whole project, not one environment, so it takes a project rather than a
// Scope, as the folder calls do.
func (c *Client) SecretsOverview(ctx context.Context, project, path string, p Page) (Overview, error) {
	var ov Overview
	list, err := pages(p, func(q url.Values) ([]overviewRow, listPage, error) {
		if path != "" {
			q.Set("path", path)
		}
		var page Overview
		if err := c.do(ctx, http.MethodGet, projectRoute(project, "/secrets:overview?"+q.Encode()), nil, &page); err != nil {
			return nil, listPage{}, err
		}
		ov.Path, ov.Environments = page.Path, page.Environments
		if page.FolderCount != nil {
			ov.FolderCount = page.FolderCount
		}
		if page.KeyCount != nil {
			ov.KeyCount = page.KeyCount
		}
		rows := make([]overviewRow, 0, len(page.Folders)+len(page.Keys))
		for i := range page.Folders {
			rows = append(rows, overviewRow{folder: &page.Folders[i]})
		}
		for i := range page.Keys {
			rows = append(rows, overviewRow{key: &page.Keys[i]})
		}
		return rows, listPage{NextCursor: page.NextCursor, TotalCount: page.TotalCount, Offset: page.Offset, PrevCursor: &page.PrevCursor}, nil
	})
	if err != nil {
		return Overview{}, err
	}
	ov.Folders, ov.Keys = []OverviewFolder{}, []OverviewKey{}
	for _, row := range list.Items {
		if row.folder != nil {
			ov.Folders = append(ov.Folders, *row.folder)
		} else {
			ov.Keys = append(ov.Keys, *row.key)
		}
	}
	ov.TotalCount, ov.NextCursor = list.TotalCount, list.NextCursor
	ov.Offset, ov.PrevCursor = list.Offset, list.PrevCursor
	return ov, nil
}
