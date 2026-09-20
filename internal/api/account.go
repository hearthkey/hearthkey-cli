package api

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"time"
)

// AccountUser is the "user" field of GET /account: the full record shape
// (P2 §3), including fields only an admin or the account's owner sees.
// It is distinct from User, the smaller shape a login or setup returns.
type AccountUser struct {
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
	MFA               AccountMFA     `json:"mfa"`
	Groups            []AccountGroup `json:"groups"`
	InviteExpiresAt   *time.Time     `json:"inviteExpiresAt"`
	LastLoginAt       *time.Time     `json:"lastLoginAt"`
	CreatedAt         time.Time      `json:"createdAt"`
	UpdatedAt         time.Time      `json:"updatedAt"`
}

// AccountMFA summarises two-step verification on a user.
type AccountMFA struct {
	TOTP     bool `json:"totp"`
	Passkeys int  `json:"passkeys"`
}

// AccountGroup is one group a user or a project lists, by slug.
type AccountGroup struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// PendingEmail is an email change awaiting confirmation at the new address.
type PendingEmail struct {
	Email     string    `json:"email"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// AccountProjectRole is one role assignment on a project the account can
// see in its own access, with its expiry when the grant is temporary.
type AccountProjectRole struct {
	Role                   string     `json:"role"`
	TemporaryAccessEndTime *time.Time `json:"temporaryAccessEndTime"`
}

// AccountProject is one project the account has access to, from its own
// point of view.
type AccountProject struct {
	ID        string               `json:"id"`
	Slug      string               `json:"slug"`
	Name      string               `json:"name"`
	ViaGroups []string             `json:"viaGroups"`
	Roles     []AccountProjectRole `json:"roles"`
}

// Account is GET /account: the caller's own record.
type Account struct {
	User              AccountUser      `json:"user"`
	Locale            string           `json:"locale"`
	PendingEmail      *PendingEmail    `json:"pendingEmail"`
	PasswordChangedAt time.Time        `json:"passwordChangedAt"`
	Groups            []AccountGroup   `json:"groups"`
	Projects          []AccountProject `json:"projects"`
}

// GetAccount returns the caller's own account.
func (c *Client) GetAccount(ctx context.Context) (Account, error) {
	var a Account
	err := c.do(ctx, http.MethodGet, "/api/v1/account", nil, &a)
	return a, err
}

// AccountUpdate is a PATCH /account request. A nil field leaves the
// existing value alone; DisplayName's pointer is what lets an explicit
// empty string clear it rather than being read as "not given".
type AccountUpdate struct {
	FirstName   *string
	LastName    *string
	DisplayName *string
	Locale      *string
}

func (u AccountUpdate) body() map[string]any {
	body := map[string]any{}
	if u.FirstName != nil {
		body["firstName"] = *u.FirstName
	}
	if u.LastName != nil {
		body["lastName"] = *u.LastName
	}
	if u.DisplayName != nil {
		body["displayName"] = *u.DisplayName
	}
	if u.Locale != nil {
		body["locale"] = *u.Locale
	}
	return body
}

// UpdateAccount changes whichever fields u sets and returns the updated
// account.
func (c *Client) UpdateAccount(ctx context.Context, u AccountUpdate) (Account, error) {
	var a Account
	err := c.do(ctx, http.MethodPatch, "/api/v1/account", u.body(), &a)
	return a, err
}

// PhotoResponse is what setting a photo returns.
type PhotoResponse struct {
	PhotoURL string `json:"photoUrl"`
}

// SetAccountPhoto uploads a new profile photo: the raw image bytes, with
// the content type sniffed locally rather than guessed from a file name.
// The server crops it square from the centre and scales it.
func (c *Client) SetAccountPhoto(ctx context.Context, contentType string, data []byte) (PhotoResponse, error) {
	var res PhotoResponse
	_, err := c.doBytes(ctx, http.MethodPut, "/api/v1/account/photo", contentType, bytes.NewReader(data), &res)
	return res, err
}

// DeleteAccountPhoto removes the caller's photo.
func (c *Client) DeleteAccountPhoto(ctx context.Context) error {
	return c.do(ctx, http.MethodDelete, "/api/v1/account/photo", nil, nil)
}

// ErrMailNotConfigured is the code an email change answers with when the
// server has no way to prove the new address, having no SMTP host set.
const ErrMailNotConfigured = "mail_not_configured"

// RequestEmailChange starts a change of the account's email. The new
// address must confirm it (by opening the mailed link) before it takes
// effect; until then the current email keeps working.
func (c *Client) RequestEmailChange(ctx context.Context, newEmail, currentPassword string) (PendingEmail, error) {
	var res struct {
		PendingEmail PendingEmail `json:"pendingEmail"`
	}
	err := c.do(ctx, http.MethodPost, "/api/v1/account/email",
		map[string]string{"newEmail": newEmail, "currentPassword": currentPassword}, &res)
	return res.PendingEmail, err
}

// CancelEmailChange withdraws a pending email change.
func (c *Client) CancelEmailChange(ctx context.Context) error {
	return c.do(ctx, http.MethodDelete, "/api/v1/account/email", nil, nil)
}

// AccountSession is one live token of the account (GET /account/sessions).
// Named apart from Session, which is what a login or setup returns.
type AccountSession struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"` // "browser" or "cli"
	Label       string    `json:"label"`
	UserAgent   string    `json:"userAgent"`
	CreatedFrom string    `json:"createdFrom"`
	AuthMethods []string  `json:"authMethods"`
	Current     bool      `json:"current"`
	CreatedAt   time.Time `json:"createdAt"`
	LastUsedAt  time.Time `json:"lastUsedAt"`
	ExpiresAt   time.Time `json:"expiresAt"`
}

// ListSessions returns every live session of the account.
func (c *Client) ListSessions(ctx context.Context) ([]AccountSession, error) {
	var res struct {
		Sessions []AccountSession `json:"sessions"`
	}
	err := c.do(ctx, http.MethodGet, "/api/v1/account/sessions", nil, &res)
	return res.Sessions, err
}

// RevokeSession signs one session out.
func (c *Client) RevokeSession(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/api/v1/account/sessions/"+url.PathEscape(id), nil, nil)
}

// RevokeOtherSessions signs out every session but the one making the call,
// returning how many were revoked.
func (c *Client) RevokeOtherSessions(ctx context.Context) (int, error) {
	var res struct {
		Revoked int `json:"revoked"`
	}
	err := c.do(ctx, http.MethodPost, "/api/v1/account/sessions:revoke-others", nil, &res)
	return res.Revoked, err
}
