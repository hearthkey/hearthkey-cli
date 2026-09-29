package api

import (
	"time"
)

// InstanceSettings is GET /instance/settings. ID is the instance's own id,
// stable for the life of the server (D02): the only per-server identifier,
// shown by "hk instance show".
type InstanceSettings struct {
	ID                    string         `json:"id"`
	RequireMfa            string         `json:"requireMfa"`
	HiddenBuiltInRoles    []string       `json:"hiddenBuiltInRoles"`
	UsersWithoutMfa       int            `json:"usersWithoutMfa"`
	HiddenRoleAssignments map[string]int `json:"hiddenRoleAssignments"`
}

// UpdateInstanceSettingsRequest is a PATCH /instance/settings; a nil field
// is left alone.
type UpdateInstanceSettingsRequest struct {
	RequireMfa         *string   `json:"requireMfa,omitempty"`
	HiddenBuiltInRoles *[]string `json:"hiddenBuiltInRoles,omitempty"`
}

// InstancePrivilege is one grant of an instance permission to a user or
// group, besides what instance admins always have.
type InstancePrivilege struct {
	ID                       string     `json:"id"`
	Subject                  Principal  `json:"subject"`
	User                     *PersonRef `json:"user"`
	Group                    *GroupRef  `json:"group"`
	Permissions              []Rule     `json:"permissions"`
	IsTemporary              bool       `json:"isTemporary"`
	TemporaryMode            string     `json:"temporaryMode"`
	TemporaryRange           string     `json:"temporaryRange"`
	TemporaryAccessStartTime *time.Time `json:"temporaryAccessStartTime"`
	TemporaryAccessEndTime   *time.Time `json:"temporaryAccessEndTime"`
	Expired                  bool       `json:"expired"`
	CreatedBy                PersonRef  `json:"createdBy"`
	CreatedAt                time.Time  `json:"createdAt"`
}

// GrantInstancePrivilegeRequest creates one grant.
type GrantInstancePrivilegeRequest struct {
	Subject        Principal `json:"subject"`
	Permissions    []Rule    `json:"permissions"`
	TemporaryRange string    `json:"temporaryRange,omitempty"`
}
