package api

import (
	"time"
)

// Group is a group of users and identities, instance-level or owned by the
// organization Organization names. InstanceRole, when set, is held by
// everyone in the group (an owned group has none); CanCreateProjects is
// the resolved answer, as on a user.
type Group struct {
	ID                string           `json:"id"`
	Name              string           `json:"name"`
	Slug              string           `json:"slug"`
	Description       string           `json:"description"`
	InstanceRole      *InstanceRole    `json:"instanceRole"`
	Organization      *OrganizationRef `json:"organization"`
	CanCreateProjects bool             `json:"canCreateProjects"`
	Source            string           `json:"source"`
	MemberCount       int              `json:"memberCount"`
	CreatedAt         time.Time        `json:"createdAt"`
	UpdatedAt         time.Time        `json:"updatedAt"`
}

// GroupProject is one project a group reaches, with the roles it holds
// there; RoleAssignment is the members area's. A direct row is the group's
// own project membership; an Inherited one is a project of the
// organization Organization names, reached through the group's membership
// of that organization, and its Roles are that membership's project roles
// only. A project reached both ways is listed twice.
type GroupProject struct {
	ID           string           `json:"id"`
	Slug         string           `json:"slug"`
	Name         string           `json:"name"`
	Roles        []RoleAssignment `json:"roles"`
	Inherited    bool             `json:"inherited"`
	Organization *OrganizationRef `json:"organization"`
}

// GroupDetail is a group together with the projects it reaches, as
// GET /groups/{id} returns.
type GroupDetail struct {
	Group
	Projects []GroupProject `json:"projects"`
}

// GroupMember is one row of a group's membership: exactly one of User and
// Identity is set.
type GroupMember struct {
	ID        string       `json:"id"`
	Subject   Principal    `json:"subject"`
	User      *UserRef     `json:"user"`
	Identity  *IdentityRef `json:"identity"`
	CreatedAt time.Time    `json:"createdAt"`
}

// CreateGroupRequest creates a group. Slug, Description and InstanceRole are
// sent only when set, so a slug is derived from the name and a group starts
// with no instance role.
type CreateGroupRequest struct {
	Name         string       `json:"name"`
	Slug         string       `json:"slug,omitempty"`
	Description  string       `json:"description,omitempty"`
	InstanceRole InstanceRole `json:"instanceRole,omitempty"`
}

// UpdateGroupRequest patches a group: a nil field leaves it alone.
// InstanceRole points at the new role, or at a nil one to take the role
// away, which is sent as JSON null.
type UpdateGroupRequest struct {
	Name         *string        `json:"name,omitempty"`
	Slug         *string        `json:"slug,omitempty"`
	Description  *string        `json:"description,omitempty"`
	InstanceRole **InstanceRole `json:"instanceRole,omitempty"`
}

// GroupMemberRequest adds a user or identity to a group.
type GroupMemberRequest struct {
	Subject Principal `json:"subject"`
}
