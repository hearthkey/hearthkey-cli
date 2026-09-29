package api

import (
	"encoding/json"
	"time"
)

// RoleAssignment is one role a membership holds. Role is a built-in slug or
// "custom", and a custom role names itself in CustomRoleID and
// CustomRoleSlug, both null for a built-in one.
type RoleAssignment struct {
	ID             string  `json:"id"`
	Role           string  `json:"role"`
	CustomRoleID   *string `json:"customRoleId"`
	CustomRoleSlug *string `json:"customRoleSlug"`
	TemporaryWindow
}

// Slug names the role a person would type: the built-in slug, or the custom
// role's own.
func (r RoleAssignment) Slug() string {
	if r.Role == RoleCustom && r.CustomRoleSlug != nil && *r.CustomRoleSlug != "" {
		return *r.CustomRoleSlug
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
	User           *UserRef         `json:"user"`
	Identity       *IdentityRef     `json:"identity"`
	Group          *GroupSubject    `json:"group"`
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
	ID          string          `json:"id"`
	Slug        string          `json:"slug"`
	Permissions json.RawMessage `json:"permissions"`
	TemporaryWindow
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Rules decodes the privilege's permissions document.
func (p Privilege) Rules() ([]Rule, error) { return DecodeRules(p.Permissions) }

// RoleAssignmentRequest asks for one role, optionally for a while. A custom
// role is Role "custom" with the role's id, as Infisical shapes it.
type RoleAssignmentRequest struct {
	Role           string `json:"role"`
	CustomRoleID   string `json:"customRoleId,omitempty"`
	TemporaryRange string `json:"temporaryRange,omitempty"`
}

// CreateMembershipRequest adds a user, identity or group to a project with
// at least one role.
type CreateMembershipRequest struct {
	Subject Principal               `json:"subject"`
	Roles   []RoleAssignmentRequest `json:"roles"`
}

// UpdateMembershipRequest replaces the whole set of roles a membership
// holds.
type UpdateMembershipRequest struct {
	Roles []RoleAssignmentRequest `json:"roles"`
}

// PrivilegeRequest creates an additional privilege.
type PrivilegeRequest struct {
	Slug           string          `json:"slug"`
	Permissions    json.RawMessage `json:"permissions"`
	TemporaryRange string          `json:"temporaryRange,omitempty"`
}

// MembershipFilter narrows a project's member list. Type is "user",
// "identity", "group" or empty for all of them; Search matches a user's name
// or email, an identity's name or a group's name or slug; Role is a role slug
// the member holds directly or through a group.
type MembershipFilter struct {
	Type   PrincipalType
	Search string
	Role   string
}
