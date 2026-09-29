package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// projectRoute builds a route under one project, with the project escaped
// so a slug or id can never reach another route. Everything scoped to a
// project goes through it, the environment-scoped Scope.path included.
func projectRoute(project, suffix string) string {
	return "/api/v1/projects/" + url.PathEscape(project) + suffix
}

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

// ProjectsFilter narrows GET /projects. All widens it to every project on
// the instance, deleted ones included, where a project the caller does not
// belong to comes back with no roles; Search matches a name or slug.
type ProjectsFilter struct {
	All    bool
	Search string
}

// ListProjects returns the part of the caller's projects that p selects.
func (c *Client) ListProjects(ctx context.Context, f ProjectsFilter, p Page) (List[Project], error) {
	return pages(p, func(q url.Values) ([]Project, listPage, error) {
		if f.All {
			q.Set("all", "true")
		}
		if f.Search != "" {
			q.Set("search", f.Search)
		}
		var page struct {
			Projects []Project `json:"projects"`
			listPage
		}
		err := c.do(ctx, http.MethodGet, "/api/v1/projects?"+q.Encode(), nil, &page)
		return page.Projects, page.listPage, err
	})
}

// CreateEnvironment adds an environment to project; position is nil to
// append it.
func (c *Client) CreateEnvironment(ctx context.Context, project, slug, name string, position *int) (Environment, error) {
	body := map[string]any{"slug": slug}
	if name != "" {
		body["name"] = name
	}
	if position != nil {
		body["position"] = *position
	}
	var e Environment
	err := c.do(ctx, http.MethodPost, projectRoute(project, "/environments"), body, &e)
	return e, err
}

// EnvironmentPatch is an environment update: a nil field leaves it alone.
// RewriteRules only has an effect alongside Slug.
type EnvironmentPatch struct {
	Name         *string
	Slug         *string
	Position     *int
	RewriteRules bool
}

func (p EnvironmentPatch) body() map[string]any {
	body := map[string]any{}
	if p.Name != nil {
		body["name"] = *p.Name
	}
	if p.Slug != nil {
		body["slug"] = *p.Slug
		if p.RewriteRules {
			body["rewriteRules"] = true
		}
	}
	if p.Position != nil {
		body["position"] = *p.Position
	}
	return body
}

// UpdateEnvironment changes any of an environment's name, slug or position.
func (c *Client) UpdateEnvironment(ctx context.Context, project, env string, patch EnvironmentPatch) (Environment, error) {
	var e Environment
	err := c.do(ctx, http.MethodPatch, projectRoute(project, "/environments/"+url.PathEscape(env)), patch.body(), &e)
	return e, err
}

// DeleteEnvironment soft-deletes an environment; confirm must equal its slug.
func (c *Client) DeleteEnvironment(ctx context.Context, project, env, confirm string) error {
	path := projectRoute(project, "/environments/"+url.PathEscape(env)+"?confirm="+url.QueryEscape(confirm))
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}

// ProjectCreate is what POST /projects accepts. Slug is optional: the server
// derives it from Name when it is empty. Environments and EnvironmentsFrom
// are mutually exclusive; with neither, the server's own defaults apply.
type ProjectCreate struct {
	Name             string
	Slug             string
	Description      string
	Environments     []EnvironmentCreate
	EnvironmentsFrom string
}

// EnvironmentCreate is one environment named in a ProjectCreate.
type EnvironmentCreate struct {
	Name string
	Slug string
}

func (r ProjectCreate) body() map[string]any {
	body := map[string]any{"name": r.Name}
	if r.Slug != "" {
		body["slug"] = r.Slug
	}
	if r.Description != "" {
		body["description"] = r.Description
	}
	switch {
	case r.EnvironmentsFrom != "":
		body["environmentsFrom"] = r.EnvironmentsFrom
	case r.Environments != nil:
		envs := make([]map[string]string, 0, len(r.Environments))
		for _, e := range r.Environments {
			envs = append(envs, map[string]string{"name": e.Name, "slug": e.Slug})
		}
		body["environments"] = envs
	}
	return body
}

// CreateProject creates a project, needing the instance permission to do so.
func (c *Client) CreateProject(ctx context.Context, req ProjectCreate) (Project, error) {
	var p Project
	err := c.do(ctx, http.MethodPost, "/api/v1/projects", req.body(), &p)
	return p, err
}

// GetProject returns one project, by id or slug.
func (c *Client) GetProject(ctx context.Context, project string) (Project, error) {
	var p Project
	err := c.do(ctx, http.MethodGet, projectRoute(project, ""), nil, &p)
	return p, err
}

// ErrMFARequiredForProject is turning on enforceMfa's refusal when the
// caller's own session has no second step, since that would lock them out.
const ErrMFARequiredForProject = "mfa_required_for_project"

// ProjectPatch is a project update: a nil field leaves it alone.
type ProjectPatch struct {
	Name        *string
	Slug        *string
	Description *string
	EnforceMfa  *bool
}

func (p ProjectPatch) body() map[string]any {
	body := map[string]any{}
	if p.Name != nil {
		body["name"] = *p.Name
	}
	if p.Slug != nil {
		body["slug"] = *p.Slug
	}
	if p.Description != nil {
		body["description"] = *p.Description
	}
	if p.EnforceMfa != nil {
		body["enforceMfa"] = *p.EnforceMfa
	}
	return body
}

// UpdateProject changes any of a project's name, slug, description or
// enforceMfa.
func (c *Client) UpdateProject(ctx context.Context, project string, patch ProjectPatch) (Project, error) {
	var p Project
	err := c.do(ctx, http.MethodPatch, projectRoute(project, ""), patch.body(), &p)
	return p, err
}

// DeleteProject soft-deletes a project; confirm must equal its slug.
func (c *Client) DeleteProject(ctx context.Context, project, confirm string) error {
	return c.do(ctx, http.MethodDelete, projectRoute(project, "?confirm="+url.QueryEscape(confirm)), nil, nil)
}

// PurgeProject destroys a deleted project's ciphertext; confirm must equal
// its slug.
func (c *Client) PurgeProject(ctx context.Context, project, confirm string) error {
	return c.do(ctx, http.MethodPost, projectRoute(project, ":purge?confirm="+url.QueryEscape(confirm)), nil, nil)
}

// JoinProject makes the caller, an instance admin, an admin of project.
func (c *Client) JoinProject(ctx context.Context, project string) error {
	return c.do(ctx, http.MethodPost, projectRoute(project, ":join"), nil, nil)
}

// LeaveProject removes the caller's own membership.
func (c *Client) LeaveProject(ctx context.Context, project string) error {
	return c.do(ctx, http.MethodPost, projectRoute(project, ":leave"), nil, nil)
}

// RestoreProject undeletes a project, optionally onto a new slug when the
// old one has been taken since.
func (c *Client) RestoreProject(ctx context.Context, project, newSlug string) (Project, error) {
	var in any
	if newSlug != "" {
		in = map[string]string{"slug": newSlug}
	}
	var p Project
	err := c.do(ctx, http.MethodPost, projectRoute(project, ":restore"), in, &p)
	return p, err
}

// ListEnvironments returns one project's environments in position order.
func (c *Client) ListEnvironments(ctx context.Context, project string) ([]Environment, error) {
	var res struct {
		Environments []Environment `json:"environments"`
	}
	err := c.do(ctx, http.MethodGet, projectRoute(project, "/environments"), nil, &res)
	return res.Environments, err
}

// pageLimit is the largest page the API allows, asked for so a listing
// takes as few round trips as it can.
const pageLimit = 1000

// maxPages bounds a listing that follows nextCursor, so a server that keeps
// handing out cursors cannot spin the CLI forever.
const maxPages = 100

// Page chooses part of a list: where it starts and how many rows it holds.
// The zero Page is the whole list.
type Page struct {
	// Cursor is a nextCursor an earlier listing returned; empty is the
	// first row.
	Cursor string
	// Limit is the most rows to return; 0 is every row.
	Limit int
}

// List is the rows a Page selected and where the list goes on from there.
type List[T any] struct {
	Items []T
	// NextCursor is where the rows left start, empty when there are none.
	NextCursor string
	// TotalCount is the server's count of the rows the same query returns
	// across every page, or nil when it did not say.
	TotalCount *int
	// Offset is how many rows come before the first of Items, as the first
	// page fetched said, or nil when the server did not say.
	Offset *int
	// PrevCursor, passed back as the Page's Cursor with the same Limit,
	// selects the Limit rows before Items. It is the first page's own
	// prevCursor, so it is only kept when that page was asked for the Page's
	// whole Limit (a Limit of 1 to 1000); it is empty on the first page,
	// when the server did not say, and for a Page with no Limit or a larger
	// one, which has no single page before it.
	PrevCursor string
}

// pages collects a list page by page from where p starts, following
// nextCursor until the list ends or p.Limit rows have arrived. It never asks
// for more rows than it still needs, so a limited listing ends on a cursor
// the server issued. fetch makes one request with q, which carries limit
// and cursor, and returns that page's rows and its paging fields; the
// position (offset, prevCursor) is the first page's. The query callers add
// to q is theirs; paging is only here.
func pages[T any](p Page, fetch func(q url.Values) ([]T, listPage, error)) (List[T], error) {
	out := List[T]{Items: []T{}}
	cursor := p.Cursor
	for i := 0; i < maxPages; i++ {
		limit := pageLimit
		if p.Limit > 0 && p.Limit-len(out.Items) < limit {
			limit = p.Limit - len(out.Items)
		}
		q := url.Values{"limit": {strconv.Itoa(limit)}}
		if cursor != "" {
			q.Set("cursor", cursor)
		}
		items, page, err := fetch(q)
		if err != nil {
			return List[T]{}, err
		}
		if i == 0 {
			out.Offset = page.Offset
			if p.Limit > 0 && p.Limit <= pageLimit && page.PrevCursor != nil {
				out.PrevCursor = *page.PrevCursor
			}
		}
		out.Items = append(out.Items, items...)
		if page.TotalCount != nil {
			out.TotalCount = page.TotalCount
		}
		next := page.NextCursor
		if next == "" || next == cursor {
			return out, nil
		}
		cursor = next
		if p.Limit > 0 && len(out.Items) >= p.Limit {
			out.NextCursor = next
			return out, nil
		}
	}
	return List[T]{}, fmt.Errorf("the server is still paging after %d requests", maxPages)
}

// listPage is the paging half of every list response.
type listPage struct {
	NextCursor string  `json:"nextCursor"`
	TotalCount *int    `json:"totalCount"`
	Offset     *int    `json:"offset"`
	PrevCursor *string `json:"prevCursor"`
}
