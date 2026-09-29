package api

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
)

// GetAccount returns the caller's own account.
func (c *Client) GetAccount(ctx context.Context) (Account, error) {
	var a Account
	err := c.do(ctx, http.MethodGet, "/api/v1/account", nil, &a)
	return a, err
}

// UpdateAccount changes whichever fields u sets and returns the updated
// account.
func (c *Client) UpdateAccount(ctx context.Context, u AccountUpdate) (Account, error) {
	var a Account
	err := c.do(ctx, http.MethodPatch, "/api/v1/account", u.body(), &a)
	return a, err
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
