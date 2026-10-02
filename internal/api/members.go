package api

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
)

// Error codes the membership commands know a next step for.
const (
	ErrMembershipInherited       = "membership_inherited"
	ErrExternalMembersNotAllowed = "external_members_not_allowed"
	ErrPrincipalOutOfScope       = "principal_out_of_scope"
	ErrPrincipalHasOutsideAccess = "principal_has_outside_access"
)

// ListMemberships returns the part of a project's or an organization's
// members that f and p select. A project's listing ends with the
// memberships it inherits from its organization.
func (c *Client) ListMemberships(ctx context.Context, in Container, f MembershipFilter, p Page) (List[Membership], error) {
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
		if f.External != nil {
			q.Set("external", strconv.FormatBool(*f.External))
		}
		var page struct {
			Memberships []Membership `json:"memberships"`
			PageInfo
		}
		err := c.do(ctx, http.MethodGet, in.route("/memberships?"+q.Encode()), nil, &page)
		return page.Memberships, page.PageInfo, err
	})
}

// CreateMembership adds a user, identity or group to a project or an
// organization.
func (c *Client) CreateMembership(ctx context.Context, in Container, req CreateMembershipRequest) (Membership, error) {
	req.Roles = orNone(req.Roles)
	var m Membership
	err := c.do(ctx, http.MethodPost, in.route("/memberships"), req, &m)
	return m, err
}

// UpdateMembership replaces a membership's roles, its project roles, or
// both.
func (c *Client) UpdateMembership(ctx context.Context, in Container, id string, req UpdateMembershipRequest) (Membership, error) {
	if req.Roles != nil {
		roles := orNone(*req.Roles)
		req.Roles = &roles
	}
	if req.ProjectRoles != nil {
		roles := orNone(*req.ProjectRoles)
		req.ProjectRoles = &roles
	}
	var m Membership
	err := c.do(ctx, http.MethodPatch, in.route("/memberships/"+url.PathEscape(id)), req, &m)
	return m, err
}

// DeleteMembership removes a member from a project or an organization.
func (c *Client) DeleteMembership(ctx context.Context, in Container, id string) error {
	return c.do(ctx, http.MethodDelete, in.route("/memberships/"+url.PathEscape(id)), nil, nil)
}

// ListPrivileges returns the part of one membership's additional
// privileges that p selects.
func (c *Client) ListPrivileges(ctx context.Context, in Container, membership string, p Page) (List[Privilege], error) {
	return pages(p, func(q url.Values) ([]Privilege, PageInfo, error) {
		var page struct {
			Privileges []Privilege `json:"privileges"`
			PageInfo
		}
		path := in.route("/memberships/" + url.PathEscape(membership) + "/privileges?" + q.Encode())
		err := c.do(ctx, http.MethodGet, path, nil, &page)
		return page.Privileges, page.PageInfo, err
	})
}

// CreatePrivilege adds an additional privilege to one membership.
func (c *Client) CreatePrivilege(ctx context.Context, in Container, membership string, req PrivilegeRequest) (Privilege, error) {
	var p Privilege
	path := in.route("/memberships/" + url.PathEscape(membership) + "/privileges")
	err := c.do(ctx, http.MethodPost, path, req, &p)
	return p, err
}

// DeletePrivilege removes one additional privilege by its slug.
func (c *Client) DeletePrivilege(ctx context.Context, in Container, membership, slug string) error {
	path := in.route("/memberships/" + url.PathEscape(membership) + "/privileges/" + url.PathEscape(slug))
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
