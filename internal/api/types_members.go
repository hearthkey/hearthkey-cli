package api

import (
	"encoding/json"
	"time"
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
