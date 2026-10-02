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
	ErrRoleNotFound       = "role_not_found"
)

// ListRoles returns the part of a project's or an organization's roles
// whose name or slug contains search that p selects: the built-ins first,
// in their fixed order, then the custom roles by slug (on a project, its
// own and then its organization's).
func (c *Client) ListRoles(ctx context.Context, in Container, search string, p Page) (List[Role], error) {
	return pages(p, func(q url.Values) ([]Role, PageInfo, error) {
		if search != "" {
			q.Set("search", search)
		}
		var page struct {
			Roles []Role `json:"roles"`
			PageInfo
		}
		err := c.do(ctx, http.MethodGet, in.route("/roles?"+q.Encode()), nil, &page)
		return page.Roles, page.PageInfo, err
	})
}

// CreateRole creates a custom role.
func (c *Client) CreateRole(ctx context.Context, in Container, req RoleRequest) (Role, error) {
	var role Role
	err := c.do(ctx, http.MethodPost, in.route("/roles"), req, &role)
	return role, err
}

// UpdateRole changes a custom role's name, slug, description or rules.
func (c *Client) UpdateRole(ctx context.Context, in Container, slug string, req RoleRequest) (Role, error) {
	var role Role
	err := c.do(ctx, http.MethodPatch, in.route("/roles/"+url.PathEscape(slug)), req, &role)
	return role, err
}

// SetRoleHidden hides or shows a built-in role in one project.
func (c *Client) SetRoleHidden(ctx context.Context, in Container, slug string, hidden bool) (Role, error) {
	var role Role
	err := c.do(ctx, http.MethodPatch, in.route("/roles/"+url.PathEscape(slug)), RoleRequest{Hidden: &hidden}, &role)
	return role, err
}

// DeleteRole removes a custom role that nothing holds.
func (c *Client) DeleteRole(ctx context.Context, in Container, slug string) error {
	return c.do(ctx, http.MethodDelete, in.route("/roles/"+url.PathEscape(slug)), nil, nil)
}
