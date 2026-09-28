package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"time"
)

// Principal types a membership subject can have. A user and an identity are
// also the principals of a request; a group is only ever a subject.
const (
	PrincipalUser     = "user"
	PrincipalIdentity = "identity"
	PrincipalGroup    = "group"
)

// RoleAssignment is one role a membership holds. Role is a built-in slug or
// "custom", and a custom role names itself in CustomRoleSlug.
type RoleAssignment struct {
	ID                       string     `json:"id"`
	Role                     string     `json:"role"`
	CustomRoleID             string     `json:"customRoleId"`
	CustomRoleSlug           string     `json:"customRoleSlug"`
	IsTemporary              bool       `json:"isTemporary"`
	TemporaryMode            string     `json:"temporaryMode"`
	TemporaryRange           string     `json:"temporaryRange"`
	TemporaryAccessStartTime *time.Time `json:"temporaryAccessStartTime"`
	TemporaryAccessEndTime   *time.Time `json:"temporaryAccessEndTime"`
	Expired                  bool       `json:"expired"`
}

// Slug names the role a person would type: the built-in slug, or the custom
// role's own.
func (r RoleAssignment) Slug() string {
	if r.Role == RoleCustom && r.CustomRoleSlug != "" {
		return r.CustomRoleSlug
	}
	return r.Role
}

// RoleCustom is the role value a membership uses for a custom role, which
// then names the role itself by id.
const RoleCustom = "custom"

// ViaGroup is what a member also holds through one group.
type ViaGroup struct {
	Slug  string   `json:"slug"`
	Roles []string `json:"roles"`
}

// Membership is one user, identity or group in a project.
type Membership struct {
	ID      string    `json:"id"`
	Subject Principal `json:"subject"`
	// Exactly one of these three describes the subject.
	User           *PersonRef       `json:"user"`
	Identity       *IdentityRef     `json:"identity"`
	Group          *GroupRef        `json:"group"`
	Roles          []RoleAssignment `json:"roles"`
	PrivilegeCount int              `json:"privilegeCount"`
	ViaGroups      []ViaGroup       `json:"viaGroups"`
	CreatedAt      time.Time        `json:"createdAt"`
}

// Name is the member as a table shows it: a person's name, an identity's
// name, or a group's slug.
func (m Membership) Name() string {
	switch {
	case m.User != nil:
		return m.User.Name
	case m.Identity != nil:
		return m.Identity.Name
	case m.Group != nil:
		return m.Group.Slug
	}
	return m.Subject.ID
}

// Privilege is an additional privilege on one membership: rules that belong
// to this member rather than to a role.
type Privilege struct {
	ID                       string          `json:"id"`
	Slug                     string          `json:"slug"`
	Permissions              json.RawMessage `json:"permissions"`
	IsTemporary              bool            `json:"isTemporary"`
	TemporaryMode            string          `json:"temporaryMode"`
	TemporaryRange           string          `json:"temporaryRange"`
	TemporaryAccessStartTime *time.Time      `json:"temporaryAccessStartTime"`
	TemporaryAccessEndTime   *time.Time      `json:"temporaryAccessEndTime"`
	Expired                  bool            `json:"expired"`
}

// Rules decodes the privilege's permissions document.
func (p Privilege) Rules() ([]Rule, error) { return DecodeRules(p.Permissions) }

// RoleAssignmentRequest asks for one role, optionally for a while. A custom
// role is Role "custom" with the role's id, as Infisical shapes it.
type RoleAssignmentRequest struct {
	Role           string
	CustomRoleID   string
	TemporaryRange string
}

func (r RoleAssignmentRequest) body() map[string]any {
	body := map[string]any{"role": r.Role}
	if r.CustomRoleID != "" {
		body["customRoleId"] = r.CustomRoleID
	}
	if r.TemporaryRange != "" {
		body["temporaryRange"] = r.TemporaryRange
	}
	return body
}

func roleBodies(roles []RoleAssignmentRequest) []map[string]any {
	out := make([]map[string]any, 0, len(roles))
	for _, r := range roles {
		out = append(out, r.body())
	}
	return out
}

// PrivilegeRequest creates an additional privilege.
type PrivilegeRequest struct {
	Slug           string
	Permissions    json.RawMessage
	TemporaryRange string
}

func (r PrivilegeRequest) body() map[string]any {
	body := map[string]any{"slug": r.Slug, "permissions": r.Permissions}
	if r.TemporaryRange != "" {
		body["temporaryRange"] = r.TemporaryRange
	}
	return body
}

// MembershipsFilter narrows a project's member list. Type is "user",
// "identity", "group" or empty for all of them; Search matches a user's name
// or email, an identity's name or a group's name or slug; Role is a role slug
// the member holds directly or through a group.
type MembershipsFilter struct {
	Type   string
	Search string
	Role   string
}

// ListMemberships returns the part of a project's members that f and p
// select.
func (c *Client) ListMemberships(ctx context.Context, project string, f MembershipsFilter, p Page) (List[Membership], error) {
	return pages(p, func(q url.Values) ([]Membership, string, *int, error) {
		if f.Type != "" {
			q.Set("type", f.Type)
		}
		if f.Search != "" {
			q.Set("search", f.Search)
		}
		if f.Role != "" {
			q.Set("role", f.Role)
		}
		var page struct {
			Memberships []Membership `json:"memberships"`
			listPage
		}
		err := c.do(ctx, http.MethodGet, projectRoute(project, "/memberships?"+q.Encode()), nil, &page)
		return page.Memberships, page.NextCursor, page.TotalCount, err
	})
}

// CreateMembership adds a user, identity or group to a project.
func (c *Client) CreateMembership(ctx context.Context, project string, subject Principal, roles []RoleAssignmentRequest) (Membership, error) {
	body := map[string]any{"subject": subject, "roles": roleBodies(roles)}
	var m Membership
	err := c.do(ctx, http.MethodPost, projectRoute(project, "/memberships"), body, &m)
	return m, err
}

// SetMembershipRoles replaces the whole set of roles a membership holds.
func (c *Client) SetMembershipRoles(ctx context.Context, project, id string, roles []RoleAssignmentRequest) (Membership, error) {
	body := map[string]any{"roles": roleBodies(roles)}
	var m Membership
	err := c.do(ctx, http.MethodPatch, projectRoute(project, "/memberships/"+url.PathEscape(id)), body, &m)
	return m, err
}

// DeleteMembership removes a member from a project.
func (c *Client) DeleteMembership(ctx context.Context, project, id string) error {
	return c.do(ctx, http.MethodDelete, projectRoute(project, "/memberships/"+url.PathEscape(id)), nil, nil)
}

// ListPrivileges returns the part of one membership's additional
// privileges that p selects.
func (c *Client) ListPrivileges(ctx context.Context, project, membership string, p Page) (List[Privilege], error) {
	return pages(p, func(q url.Values) ([]Privilege, string, *int, error) {
		var page struct {
			Privileges []Privilege `json:"privileges"`
			listPage
		}
		path := projectRoute(project, "/memberships/"+url.PathEscape(membership)+"/privileges?"+q.Encode())
		err := c.do(ctx, http.MethodGet, path, nil, &page)
		return page.Privileges, page.NextCursor, page.TotalCount, err
	})
}

// CreatePrivilege adds an additional privilege to one membership.
func (c *Client) CreatePrivilege(ctx context.Context, project, membership string, req PrivilegeRequest) (Privilege, error) {
	var p Privilege
	path := projectRoute(project, "/memberships/"+url.PathEscape(membership)+"/privileges")
	err := c.do(ctx, http.MethodPost, path, req.body(), &p)
	return p, err
}

// DeletePrivilege removes one additional privilege by its slug.
func (c *Client) DeletePrivilege(ctx context.Context, project, membership, slug string) error {
	path := projectRoute(project, "/memberships/"+url.PathEscape(membership)+"/privileges/"+url.PathEscape(slug))
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}
