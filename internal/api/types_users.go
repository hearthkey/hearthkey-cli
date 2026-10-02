package api

import (
	"time"
)

// MFASummary is what a user has set up for two-step verification: whether
// there is an authenticator app and how many passkeys. MFAStatus is the
// long form, for the account's own owner.
type MFASummary struct {
	TOTP     bool `json:"totp"`
	Passkeys int  `json:"passkeys"`
}

// HasFactor reports whether at least one second factor is set up.
func (m MFASummary) HasFactor() bool { return m.TOTP || m.Passkeys > 0 }

// AdminUser is a user's whole record, as an instance admin sees it
// (GET /users, GET /users/{id}) and as the account's owner sees their own
// (GET /account). It is distinct from User, the smaller shape a login or
// setup returns. InstanceRole is null for a user an organization owns,
// which Organization then names.
type AdminUser struct {
	ID                  string           `json:"id"`
	Email               string           `json:"email"`
	FirstName           string           `json:"firstName"`
	LastName            string           `json:"lastName"`
	DisplayName         string           `json:"displayName"`
	Name                string           `json:"name"`
	PhotoURL            *string          `json:"photoUrl"`
	Status              UserStatus       `json:"status"`
	InstanceRole        *InstanceRole    `json:"instanceRole"`
	Organization        *OrganizationRef `json:"organization"`
	CanCreateProjects   bool             `json:"canCreateProjects"`
	CanCreateIdentities bool             `json:"canCreateIdentities"`
	MFA                 MFASummary       `json:"mfa"`
	Groups              []GroupRef       `json:"groups"`
	InviteExpiresAt     *time.Time       `json:"inviteExpiresAt"`
	LastLoginAt         *time.Time       `json:"lastLoginAt"`
	CreatedAt           time.Time        `json:"createdAt"`
	UpdatedAt           time.Time        `json:"updatedAt"`
}

// ProjectGrantRequest is one project and the roles to grant on invite.
type ProjectGrantRequest struct {
	Project string   `json:"project"`
	Roles   []string `json:"roles"`
}

// InviteUserRequest creates a user.
type InviteUserRequest struct {
	Email        string                `json:"email"`
	InstanceRole string                `json:"instanceRole"`
	Groups       []string              `json:"groups"`
	Projects     []ProjectGrantRequest `json:"projects"`
	SendMail     bool                  `json:"sendMail"`
}

// LinkResult is resend-invite and reset-password: a one-time link, when it
// expires, and whether mail actually went out.
type LinkResult struct {
	Link          string    `json:"link"`
	LinkExpiresAt time.Time `json:"linkExpiresAt"`
	MailSent      bool      `json:"mailSent"`
}

// InviteResult is what creating a user returns: the record beside the same
// one-time link shape.
type InviteResult struct {
	User AdminUser `json:"user"`
	LinkResult
}

// SendMailRequest reissues a one-time link, and says whether to mail it
// as well as return it.
type SendMailRequest struct {
	SendMail bool `json:"sendMail"`
}

// UpdateUserRequest is a PATCH /users/{id}; a nil field is left alone.
type UpdateUserRequest struct {
	InstanceRole *InstanceRole `json:"instanceRole,omitempty"`
	Status       *UserStatus   `json:"status,omitempty"`
	FirstName    *string       `json:"firstName,omitempty"`
	LastName     *string       `json:"lastName,omitempty"`
	Email        *string       `json:"email,omitempty"`
}

// UserFilter narrows GET /users; an empty field means unfiltered.
type UserFilter struct {
	Status UserStatus
	Role   InstanceRole
	Search string
}
