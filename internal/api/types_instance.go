package api

import (
	"time"
)

// InstanceSettings is GET /instance/settings. ID is the instance's own id,
// stable for the life of the server: the only per-server identifier,
// shown by "hk instance show".
type InstanceSettings struct {
	ID                    string         `json:"id"`
	RequireMFA            MFAPolicy      `json:"requireMfa"`
	HiddenBuiltInRoles    []string       `json:"hiddenBuiltInRoles"`
	UsersWithoutMFA       int            `json:"usersWithoutMfa"`
	HiddenRoleAssignments map[string]int `json:"hiddenRoleAssignments"`
}

// UpdateInstanceSettingsRequest is a PATCH /instance/settings; a nil field
// is left alone.
type UpdateInstanceSettingsRequest struct {
	RequireMFA         *MFAPolicy `json:"requireMfa,omitempty"`
	HiddenBuiltInRoles *[]string  `json:"hiddenBuiltInRoles,omitempty"`
}

// InstancePrivilege is one grant of an instance permission to a user or
// group, besides what instance admins always have.
type InstancePrivilege struct {
	ID          string        `json:"id"`
	Subject     Principal     `json:"subject"`
	User        *UserRef      `json:"user"`
	Group       *GroupSubject `json:"group"`
	Permissions []Rule        `json:"permissions"`
	TemporaryWindow
	// CreatedBy is null when whoever made the grant is gone.
	CreatedBy *UserRef  `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
}

// GrantInstancePrivilegeRequest creates one grant.
type GrantInstancePrivilegeRequest struct {
	Subject        Principal `json:"subject"`
	Permissions    []Rule    `json:"permissions"`
	TemporaryRange string    `json:"temporaryRange,omitempty"`
}

// LicenseFeatures are the licensed features' named checks, true while a
// licence is in force.
type LicenseFeatures struct {
	Organizations bool `json:"organizations"`
}

// LicenseCounts are the three counts a check-in reports, exactly as sent.
type LicenseCounts struct {
	Organizations int `json:"organizations"`
	ActivePeople  int `json:"activePeople"`
	Identities    int `json:"identities"`
}

// LicenseCheckIn is the last attempt to reach the licence service. Outcome
// is ok, revoked, bound_elsewhere, invalid, unreachable or lease_refused.
type LicenseCheckIn struct {
	At      time.Time     `json:"at"`
	Outcome string        `json:"outcome"`
	Counts  LicenseCounts `json:"counts"`
}

// License is the instance's licence, as GET /instance/license returns it.
// The key itself is never returned. Licensed is the same answer as
// /status's; KeyFromEnvironment is a key set with HEARTHKEY_LICENSE_KEY on
// the server, which cannot be changed or removed through the API.
type License struct {
	State              LicenseState    `json:"state"`
	Licensed           bool            `json:"licensed"`
	Features           LicenseFeatures `json:"features"`
	KeyFromEnvironment bool            `json:"keyFromEnvironment"`
	LicenseID          *string         `json:"licenseId"`
	SubscriptionEndsAt *time.Time      `json:"subscriptionEndsAt"`
	LeaseIssuedAt      *time.Time      `json:"leaseIssuedAt"`
	LeaseValidUntil    *time.Time      `json:"leaseValidUntil"`
	RevokedAt          *time.Time      `json:"revokedAt"`
	GraceEndsAt        *time.Time      `json:"graceEndsAt"`
	LastCheckIn        *LicenseCheckIn `json:"lastCheckIn"`
}

// SetLicenseRequest installs a licence key.
type SetLicenseRequest struct {
	Key string `json:"key"`
}
