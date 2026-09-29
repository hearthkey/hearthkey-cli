package api

import (
	"context"
	"net/http"
	"net/url"
)

// Error codes the role and membership commands know a next step for.
const (
	ErrPermissionsInvalid = "permissions_invalid"
	ErrRoleHidden         = "role_hidden"
	ErrRoleInUse          = "role_in_use"
)

// ListRoles returns the part of a project's roles whose name or slug
// contains search that p selects: the built-ins first, in their fixed order,
// then the custom roles by slug.
func (c *Client) ListRoles(ctx context.Context, project, search string, p Page) (List[Role], error) {
	return pages(p, func(q url.Values) ([]Role, listPage, error) {
		if search != "" {
			q.Set("search", search)
		}
		var page struct {
			Roles []Role `json:"roles"`
			listPage
		}
		err := c.do(ctx, http.MethodGet, projectRoute(project, "/roles?"+q.Encode()), nil, &page)
		return page.Roles, page.listPage, err
	})
}

// CreateRole creates a custom role.
func (c *Client) CreateRole(ctx context.Context, project string, req RoleRequest) (Role, error) {
	var role Role
	err := c.do(ctx, http.MethodPost, projectRoute(project, "/roles"), req.body(), &role)
	return role, err
}

// UpdateRole changes a custom role's name, slug, description or rules.
func (c *Client) UpdateRole(ctx context.Context, project, slug string, req RoleRequest) (Role, error) {
	var role Role
	err := c.do(ctx, http.MethodPatch, projectRoute(project, "/roles/"+url.PathEscape(slug)), req.body(), &role)
	return role, err
}

// SetRoleHidden hides or shows a built-in role in one project.
func (c *Client) SetRoleHidden(ctx context.Context, project, slug string, hidden bool) (Role, error) {
	var role Role
	err := c.do(ctx, http.MethodPatch, projectRoute(project, "/roles/"+url.PathEscape(slug)), map[string]any{"hidden": hidden}, &role)
	return role, err
}

// DeleteRole removes a custom role that nothing holds.
func (c *Client) DeleteRole(ctx context.Context, project, slug string) error {
	return c.do(ctx, http.MethodDelete, projectRoute(project, "/roles/"+url.PathEscape(slug)), nil, nil)
}
