package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Environment is one environment of a project.
type Environment struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	Position  int       `json:"position"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Project is a project as the server returns it. Roles and ViaGroups are
// the caller's own access to it.
type Project struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Slug         string        `json:"slug"`
	Description  string        `json:"description"`
	EnforceMfa   bool          `json:"enforceMfa"`
	Environments []Environment `json:"environments"`
	Roles        []string      `json:"roles"`
	ViaGroups    []string      `json:"viaGroups"`
	IsMember     bool          `json:"isMember"`
	DeletedAt    *time.Time    `json:"deletedAt"`
	CreatedAt    time.Time     `json:"createdAt"`
	UpdatedAt    time.Time     `json:"updatedAt"`
}

// ListProjects returns the projects the caller is a member of, following
// the cursor until the server has no more pages.
func (c *Client) ListProjects(ctx context.Context) ([]Project, error) {
	return pages(func(cursor string) ([]Project, string, error) {
		var page struct {
			Projects   []Project `json:"projects"`
			NextCursor string    `json:"nextCursor"`
		}
		err := c.do(ctx, http.MethodGet, "/api/v1/projects?"+listQuery(cursor).Encode(), nil, &page)
		return page.Projects, page.NextCursor, err
	})
}

// ListEnvironments returns one project's environments in position order.
func (c *Client) ListEnvironments(ctx context.Context, project string) ([]Environment, error) {
	var res struct {
		Environments []Environment `json:"environments"`
	}
	err := c.do(ctx, http.MethodGet, "/api/v1/projects/"+url.PathEscape(project)+"/environments", nil, &res)
	return res.Environments, err
}

// pageLimit is the largest page the API allows, asked for so a listing
// takes as few round trips as it can.
const pageLimit = 1000

// maxPages bounds a listing that follows nextCursor, so a server that keeps
// handing out cursors cannot spin the CLI forever.
const maxPages = 100

// listQuery is the paging half of a list request.
func listQuery(cursor string) url.Values {
	q := url.Values{"limit": {strconv.Itoa(pageLimit)}}
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	return q
}

// pages collects every page of a list, so no caller is silently handed the
// first hundred rows of what it asked for.
func pages[T any](fetch func(cursor string) ([]T, string, error)) ([]T, error) {
	var out []T
	cursor := ""
	for i := 0; i < maxPages; i++ {
		items, next, err := fetch(cursor)
		if err != nil {
			return nil, err
		}
		out = append(out, items...)
		if next == "" || next == cursor {
			return out, nil
		}
		cursor = next
	}
	return nil, fmt.Errorf("the server is still paging after %d requests", maxPages)
}
