package api

import (
	"time"
)

// Group is an instance-level group of users and identities. InstanceRole,
// when set, is held by everyone in the group; CanCreateProjects is the
// resolved answer, as on a user.
type Group struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	Slug              string    `json:"slug"`
	Description       string    `json:"description"`
	InstanceRole      *string   `json:"instanceRole"`
	CanCreateProjects bool      `json:"canCreateProjects"`
	Source            string    `json:"source"`
	MemberCount       int       `json:"memberCount"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

// GroupProject is one project a group reaches, with the roles it holds
// there; RoleAssignment is the members area's.
type GroupProject struct {
	ID    string           `json:"id"`
	Slug  string           `json:"slug"`
	Name  string           `json:"name"`
	Roles []RoleAssignment `json:"roles"`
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
	User      *PersonRef   `json:"user"`
	Identity  *IdentityRef `json:"identity"`
	CreatedAt time.Time    `json:"createdAt"`
}
