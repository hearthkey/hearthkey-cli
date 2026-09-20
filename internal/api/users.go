package api

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

// PersonRef is how a user appears to a caller who is not an instance admin:
// name and photo, never an email except through /directory.
type PersonRef struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	PhotoURL string `json:"photoUrl"`
	Status   string `json:"status"`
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

// InviteUser creates a user and returns the invite link.
func (c *Client) InviteUser(ctx context.Context, req InviteUserRequest) (InviteResult, error) {
	if req.Groups == nil {
		req.Groups = []string{}
	}
	if req.Projects == nil {
		req.Projects = []ProjectGrant{}
	}
	var res InviteResult
	err := c.do(ctx, http.MethodPost, "/api/v1/users", req, &res)
	return res, err
}

// ResendInvite issues a new invite link for a still-invited user.
func (c *Client) ResendInvite(ctx context.Context, id string, sendMail bool) (LinkResult, error) {
	var res LinkResult
	err := c.do(ctx, http.MethodPost, "/api/v1/users/"+url.PathEscape(id)+":resend-invite", map[string]any{"sendMail": sendMail}, &res)
	return res, err
}

// ResetPassword issues a password reset link for a user.
func (c *Client) ResetPassword(ctx context.Context, id string, sendMail bool) (LinkResult, error) {
	var res LinkResult
	err := c.do(ctx, http.MethodPost, "/api/v1/users/"+url.PathEscape(id)+":reset-password", map[string]any{"sendMail": sendMail}, &res)
	return res, err
}

// UpdateUserRequest is a PATCH /users/{id}; a nil field is left alone.
type UpdateUserRequest struct {
	InstanceRole *string `json:"instanceRole,omitempty"`
	Status       *string `json:"status,omitempty"`
	FirstName    *string `json:"firstName,omitempty"`
	LastName     *string `json:"lastName,omitempty"`
	Email        *string `json:"email,omitempty"`
}

// UpdateUser changes one or more fields of a user.
func (c *Client) UpdateUser(ctx context.Context, id string, req UpdateUserRequest) (AdminUser, error) {
	var res AdminUser
	err := c.do(ctx, http.MethodPatch, "/api/v1/users/"+url.PathEscape(id), req, &res)
	return res, err
}

// DeleteUser anonymises a user; confirmEmail must equal their email.
func (c *Client) DeleteUser(ctx context.Context, id, confirmEmail string) error {
	return c.do(ctx, http.MethodDelete, "/api/v1/users/"+url.PathEscape(id)+"?confirm="+url.QueryEscape(confirmEmail), nil, nil)
}

// ListUsersFilter narrows GET /users; an empty field means unfiltered.
type ListUsersFilter struct {
	Status string
	Role   string
	Search string
}

// ListUsers lists users, following the cursor until the server has no more
// pages.
func (c *Client) ListUsers(ctx context.Context, f ListUsersFilter) ([]AdminUser, error) {
	return pages(func(cursor string) ([]AdminUser, string, error) {
		q := listQuery(cursor)
		if f.Status != "" {
			q.Set("status", f.Status)
		}
		if f.Role != "" {
			q.Set("role", f.Role)
		}
		if f.Search != "" {
			q.Set("search", f.Search)
		}
		var page struct {
			Users      []AdminUser `json:"users"`
			NextCursor string      `json:"nextCursor"`
		}
		err := c.do(ctx, http.MethodGet, "/api/v1/users?"+q.Encode(), nil, &page)
		return page.Users, page.NextCursor, err
	})
}

// GetUser fetches one user by id.
func (c *Client) GetUser(ctx context.Context, id string) (AdminUser, error) {
	var u AdminUser
	err := c.do(ctx, http.MethodGet, "/api/v1/users/"+url.PathEscape(id), nil, &u)
	return u, err
}

// ResetMFA clears a user's authenticator, passkeys and recovery codes and
// signs them out everywhere.
func (c *Client) ResetMFA(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodPost, "/api/v1/users/"+url.PathEscape(id)+":reset-mfa", nil, nil)
}

// RemoveUserPhoto deletes another user's profile photo.
func (c *Client) RemoveUserPhoto(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/api/v1/users/"+url.PathEscape(id)+"/photo", nil, nil)
}
