package api

import (
	"time"
)

// DirectoryUser is one match from the user directory: a person plus the
// email, which is how a caller who administers no user turns the email
// someone typed into an id.
type DirectoryUser struct {
	PersonRef
	Email string `json:"email"`
}

// UserGroupRef is one entry of the admin User shape's group list.
type UserGroupRef struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// UserMFA is a user's second-factor summary.
type UserMFA struct {
	Totp     bool `json:"totp"`
	Passkeys int  `json:"passkeys"`
}

// HasFactor reports whether at least one second factor is set up.
func (m UserMFA) HasFactor() bool { return m.Totp || m.Passkeys > 0 }

// AdminUser is a user account as an instance admin sees it (GET /users,
// GET /users/{id}).
type AdminUser struct {
	ID                string         `json:"id"`
	Email             string         `json:"email"`
	FirstName         string         `json:"firstName"`
	LastName          string         `json:"lastName"`
	DisplayName       string         `json:"displayName"`
	Name              string         `json:"name"`
	PhotoURL          string         `json:"photoUrl"`
	Status            string         `json:"status"`
	InstanceRole      string         `json:"instanceRole"`
	CanCreateProjects bool           `json:"canCreateProjects"`
	MFA               UserMFA        `json:"mfa"`
	Groups            []UserGroupRef `json:"groups"`
	InviteExpiresAt   *time.Time     `json:"inviteExpiresAt"`
	LastLoginAt       *time.Time     `json:"lastLoginAt"`
	CreatedAt         time.Time      `json:"createdAt"`
	UpdatedAt         time.Time      `json:"updatedAt"`
}

// ProjectGrant is one project and the roles to grant on invite.
type ProjectGrant struct {
	Project string   `json:"project"`
	Roles   []string `json:"roles"`
}

// InviteUserRequest creates a user.
type InviteUserRequest struct {
	Email        string         `json:"email"`
	InstanceRole string         `json:"instanceRole"`
	Groups       []string       `json:"groups"`
	Projects     []ProjectGrant `json:"projects"`
	SendMail     bool           `json:"sendMail"`
}

// InviteResult is what creating a user returns: the record, the one-time
// link, and whether mail actually went out.
type InviteResult struct {
	User          AdminUser `json:"user"`
	Link          string    `json:"link"`
	LinkExpiresAt time.Time `json:"linkExpiresAt"`
	MailSent      bool      `json:"mailSent"`
}

// LinkResult is resend-invite and reset-password: the same one-time link
// shape without the user record.
type LinkResult struct {
	Link          string    `json:"link"`
	LinkExpiresAt time.Time `json:"linkExpiresAt"`
	MailSent      bool      `json:"mailSent"`
}

// UpdateUserRequest is a PATCH /users/{id}; a nil field is left alone.
type UpdateUserRequest struct {
	InstanceRole *string `json:"instanceRole,omitempty"`
	Status       *string `json:"status,omitempty"`
	FirstName    *string `json:"firstName,omitempty"`
	LastName     *string `json:"lastName,omitempty"`
	Email        *string `json:"email,omitempty"`
}

// ListUsersFilter narrows GET /users; an empty field means unfiltered.
type ListUsersFilter struct {
	Status string
	Role   string
	Search string
}
