package api

import (
	"context"
	"net/http"
	"net/url"
)

// projectRoute builds a route under one project, with the project escaped
// so a slug or id can never reach another route. Everything scoped to a
// project goes through it, the environment-scoped Scope.path included.
func projectRoute(project, suffix string) string {
	return "/api/v1/projects/" + url.PathEscape(project) + suffix
}

// Container is where memberships, roles and permission checks live: a
// project, or an organization. The zero Container is not a valid one.
type Container struct {
	ref string
	org bool
}

// InProject is the project ref (an id or a slug) as a Container.
func InProject(ref string) Container { return Container{ref: ref} }

// InOrganization is the organization ref (an id or a slug) as a Container.
func InOrganization(ref string) Container { return Container{ref: ref, org: true} }

// IsOrganization reports whether the container is an organization.
func (c Container) IsOrganization() bool { return c.org }

// Ref is the id or slug the container was named by.
func (c Container) Ref() string { return c.ref }

// route builds a route under the container, escaped the way projectRoute
// and orgRoute escape theirs.
func (c Container) route(suffix string) string {
	if c.org {
		return orgRoute(c.ref, suffix)
	}
	return projectRoute(c.ref, suffix)
}

// ListProjects returns the part of the caller's projects that p selects.
func (c *Client) ListProjects(ctx context.Context, f ProjectFilter, p Page) (List[Project], error) {
	return pages(p, func(q url.Values) ([]Project, PageInfo, error) {
		if f.All {
			q.Set("all", "true")
		}
		if f.Search != "" {
			q.Set("search", f.Search)
		}
		var page struct {
			Projects []Project `json:"projects"`
			PageInfo
		}
		err := c.do(ctx, http.MethodGet, "/api/v1/projects?"+q.Encode(), nil, &page)
		return page.Projects, page.PageInfo, err
	})
}

// CreateEnvironment adds an environment to project; position is nil to
// append it.
func (c *Client) CreateEnvironment(ctx context.Context, project, slug, name string, position *int) (Environment, error) {
	req := CreateEnvironmentRequest{Slug: slug, Name: name, Position: position}
	var e Environment
	err := c.do(ctx, http.MethodPost, projectRoute(project, "/environments"), req, &e)
	return e, err
}

// UpdateEnvironment changes any of an environment's name, slug or position.
func (c *Client) UpdateEnvironment(ctx context.Context, project, env string, req UpdateEnvironmentRequest) (Environment, error) {
	if req.Slug == nil {
		req.RewriteRules = false
	}
	var e Environment
	err := c.do(ctx, http.MethodPatch, projectRoute(project, "/environments/"+url.PathEscape(env)), req, &e)
	return e, err
}

// DeleteEnvironment soft-deletes an environment; confirm must equal its slug.
func (c *Client) DeleteEnvironment(ctx context.Context, project, env, confirm string) error {
	path := projectRoute(project, "/environments/"+url.PathEscape(env)+"?confirm="+url.QueryEscape(confirm))
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}

// CreateProject creates a project, needing the instance permission to do so.
func (c *Client) CreateProject(ctx context.Context, req CreateProjectRequest) (Project, error) {
	if req.EnvironmentsFrom != "" {
		req.Environments = nil
	}
	var p Project
	err := c.do(ctx, http.MethodPost, "/api/v1/projects", req, &p)
	return p, err
}

// GetProject returns one project, by id or slug.
func (c *Client) GetProject(ctx context.Context, project string) (Project, error) {
	var p Project
	err := c.do(ctx, http.MethodGet, projectRoute(project, ""), nil, &p)
	return p, err
}

// UpdateProject changes any of a project's settings, or moves it into or
// out of an organization.
func (c *Client) UpdateProject(ctx context.Context, project string, req UpdateProjectRequest) (Project, error) {
	var p Project
	err := c.do(ctx, http.MethodPatch, projectRoute(project, ""), req, &p)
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
// old one has been taken since; without one the request has no body.
func (c *Client) RestoreProject(ctx context.Context, project, newSlug string) (Project, error) {
	var in any
	if newSlug != "" {
		in = RestoreProjectRequest{Slug: newSlug}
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
