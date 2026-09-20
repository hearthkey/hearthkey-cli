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

// PersonRef is how a user appears to anyone but an instance admin: never an
// email except in the directory.
type PersonRef struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	PhotoURL string `json:"photoUrl"`
	Status   string `json:"status"`
}

// DirectoryUser is one match from the user directory, which is how an email
// becomes the id a membership names.
type DirectoryUser struct {
	PersonRef
	Email string `json:"email"`
}

// IdentityRef is an identity as a membership carries it.
type IdentityRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// GroupRef is a group as a membership carries it.
type GroupRef struct {
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	MemberCount int    `json:"memberCount"`
}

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

// ListMemberships returns a project's members. kind is "user", "identity",
// "group" or empty for all of them; it follows the cursor to the last page.
func (c *Client) ListMemberships(ctx context.Context, project, kind string) ([]Membership, error) {
	return pages(func(cursor string) ([]Membership, string, error) {
		q := listQuery(cursor)
		if kind != "" {
			q.Set("type", kind)
		}
		var page struct {
			Memberships []Membership `json:"memberships"`
			NextCursor  string       `json:"nextCursor"`
		}
		err := c.do(ctx, http.MethodGet, projectRoute(project, "/memberships?"+q.Encode()), nil, &page)
		return page.Memberships, page.NextCursor, err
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

// ListPrivileges returns one membership's additional privileges.
func (c *Client) ListPrivileges(ctx context.Context, project, membership string) ([]Privilege, error) {
	return pages(func(cursor string) ([]Privilege, string, error) {
		var page struct {
			Privileges []Privilege `json:"privileges"`
			NextCursor string      `json:"nextCursor"`
		}
		path := projectRoute(project, "/memberships/"+url.PathEscape(membership)+"/privileges?"+listQuery(cursor).Encode())
		err := c.do(ctx, http.MethodGet, path, nil, &page)
		return page.Privileges, page.NextCursor, err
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

// SearchDirectory finds users by name or email, at most ten. It is how the
// CLI turns the email a person types into the id a membership names.
func (c *Client) SearchDirectory(ctx context.Context, query string) ([]DirectoryUser, error) {
	var res struct {
		Users []DirectoryUser `json:"users"`
	}
	q := url.Values{"query": {query}}
	err := c.do(ctx, http.MethodGet, "/api/v1/directory/users?"+q.Encode(), nil, &res)
	return res.Users, err
}

// ListGroupRefs returns the instance's groups, for turning a group slug into
// the id a membership names.
func (c *Client) ListGroupRefs(ctx context.Context) ([]GroupRef, error) {
	return pages(func(cursor string) ([]GroupRef, string, error) {
		var page struct {
			Groups     []GroupRef `json:"groups"`
			NextCursor string     `json:"nextCursor"`
		}
		err := c.do(ctx, http.MethodGet, "/api/v1/groups?"+listQuery(cursor).Encode(), nil, &page)
		return page.Groups, page.NextCursor, err
	})
}
