package api

import (
	"context"
	"net/http"
	"net/url"
)

// ListMemberships returns the part of a project's members that f and p
// select.
func (c *Client) ListMemberships(ctx context.Context, project string, f MembershipFilter, p Page) (List[Membership], error) {
	return pages(p, func(q url.Values) ([]Membership, PageInfo, error) {
		if f.Type != "" {
			q.Set("type", string(f.Type))
		}
		if f.Search != "" {
			q.Set("search", f.Search)
		}
		if f.Role != "" {
			q.Set("role", f.Role)
		}
		var page struct {
			Memberships []Membership `json:"memberships"`
			PageInfo
		}
		err := c.do(ctx, http.MethodGet, projectRoute(project, "/memberships?"+q.Encode()), nil, &page)
		return page.Memberships, page.PageInfo, err
	})
}

// CreateMembership adds a user, identity or group to a project.
func (c *Client) CreateMembership(ctx context.Context, project string, subject Principal, roles []RoleAssignmentRequest) (Membership, error) {
	req := CreateMembershipRequest{Subject: subject, Roles: orNone(roles)}
	var m Membership
	err := c.do(ctx, http.MethodPost, projectRoute(project, "/memberships"), req, &m)
	return m, err
}

// SetMembershipRoles replaces the whole set of roles a membership holds.
func (c *Client) SetMembershipRoles(ctx context.Context, project, id string, roles []RoleAssignmentRequest) (Membership, error) {
	req := UpdateMembershipRequest{Roles: orNone(roles)}
	var m Membership
	err := c.do(ctx, http.MethodPatch, projectRoute(project, "/memberships/"+url.PathEscape(id)), req, &m)
	return m, err
}

// DeleteMembership removes a member from a project.
func (c *Client) DeleteMembership(ctx context.Context, project, id string) error {
	return c.do(ctx, http.MethodDelete, projectRoute(project, "/memberships/"+url.PathEscape(id)), nil, nil)
}

// ListPrivileges returns the part of one membership's additional
// privileges that p selects.
func (c *Client) ListPrivileges(ctx context.Context, project, membership string, p Page) (List[Privilege], error) {
	return pages(p, func(q url.Values) ([]Privilege, PageInfo, error) {
		var page struct {
			Privileges []Privilege `json:"privileges"`
			PageInfo
		}
		path := projectRoute(project, "/memberships/"+url.PathEscape(membership)+"/privileges?"+q.Encode())
		err := c.do(ctx, http.MethodGet, path, nil, &page)
		return page.Privileges, page.PageInfo, err
	})
}

// CreatePrivilege adds an additional privilege to one membership.
func (c *Client) CreatePrivilege(ctx context.Context, project, membership string, req PrivilegeRequest) (Privilege, error) {
	var p Privilege
	path := projectRoute(project, "/memberships/"+url.PathEscape(membership)+"/privileges")
	err := c.do(ctx, http.MethodPost, path, req, &p)
	return p, err
}

// DeletePrivilege removes one additional privilege by its slug.
func (c *Client) DeletePrivilege(ctx context.Context, project, membership, slug string) error {
	path := projectRoute(project, "/memberships/"+url.PathEscape(membership)+"/privileges/"+url.PathEscape(slug))
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}

// orNone sends no roles as an empty list rather than null, so the server's
// refusal is about the roles, not the body.
func orNone(roles []RoleAssignmentRequest) []RoleAssignmentRequest {
	if roles == nil {
		return []RoleAssignmentRequest{}
	}
	return roles
}
