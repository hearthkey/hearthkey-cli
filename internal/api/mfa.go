package api

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

// ErrMFARequired is the code this CLI fails a scripted login with when the
// account needs a second step and none was given. The server does not send
// it: a login that needs a second step answers 200 with the mfaRequired
// shape (P2 §6), and it is the CLI that has nowhere to ask.
const ErrMFARequired = "mfa_required"

// FinishLoginTOTP finishes a login that needs a second step with a code
// from the account's authenticator app.
func (c *Client) FinishLoginTOTP(ctx context.Context, mfaToken, code string) (Session, error) {
	var s Session
	err := c.do(ctx, http.MethodPost, "/api/v1/auth/mfa/totp",
		map[string]string{"mfaToken": mfaToken, "code": code}, &s)
	return s, err
}

// RecoverySession is a session finished with a recovery code, which says
// how many of the account's codes are left afterwards.
type RecoverySession struct {
	Session
	RecoveryCodesRemaining int `json:"recoveryCodesRemaining"`
}

// FinishLoginRecovery finishes a login that needs a second step with one of
// the account's recovery codes, which is spent in the process.
func (c *Client) FinishLoginRecovery(ctx context.Context, mfaToken, code string) (RecoverySession, error) {
	var s RecoverySession
	err := c.do(ctx, http.MethodPost, "/api/v1/auth/mfa/recovery",
		map[string]string{"mfaToken": mfaToken, "code": code}, &s)
	return s, err
}

// TOTPDetails is when the account's authenticator app was confirmed and
// last used; a nil TOTPDetails means there is no app.
type TOTPDetails struct {
	ConfirmedAt time.Time  `json:"confirmedAt"`
	LastUsedAt  *time.Time `json:"lastUsedAt"`
}

// Passkey is one registered credential of the account.
type Passkey struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Synced is true for a credential the platform keeps in a keychain
	// across devices, false for one bound to this device alone.
	Synced     bool       `json:"synced"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
}

// MFAStatus is GET /account/mfa: what second steps the account has, and
// what the instance asks of it. It is the long form of AccountMFA, the
// two-field summary a user record carries.
type MFAStatus struct {
	Enabled           bool         `json:"enabled"`
	RequiredByPolicy  bool         `json:"requiredByPolicy"`
	PasskeysAvailable bool         `json:"passkeysAvailable"`
	TOTP              *TOTPDetails `json:"totp"`
	Passkeys          []Passkey    `json:"passkeys"`
	// RecoveryCodesRemaining is how many single-use codes are left.
	RecoveryCodesRemaining int `json:"recoveryCodesRemaining"`
}

// MFA returns the account's two-step verification.
func (c *Client) MFA(ctx context.Context) (MFAStatus, error) {
	var s MFAStatus
	err := c.do(ctx, http.MethodGet, "/api/v1/account/mfa", nil, &s)
	return s, err
}

// TOTPSetup is a new authenticator secret, waiting to be confirmed with a
// code from the app it is put into. The URI is what a QR code carries.
type TOTPSetup struct {
	Secret     string `json:"secret"`
	OTPAuthURI string `json:"otpauthUri"`
}

// StartTOTP issues a new authenticator secret. Nothing changes on the
// account until ConfirmTOTP succeeds with a code from the app.
func (c *Client) StartTOTP(ctx context.Context) (TOTPSetup, error) {
	var s TOTPSetup
	err := c.do(ctx, http.MethodPost, "/api/v1/account/mfa/totp", nil, &s)
	return s, err
}

// ConfirmTOTP turns the authenticator app on with a code from it. The
// recovery codes come back only when they are new: when the app is the
// account's first second step. They are never shown again.
func (c *Client) ConfirmTOTP(ctx context.Context, code string) ([]string, error) {
	var res struct {
		RecoveryCodes []string `json:"recoveryCodes"`
	}
	err := c.do(ctx, http.MethodPost, "/api/v1/account/mfa/totp:confirm", map[string]string{"code": code}, &res)
	return res.RecoveryCodes, err
}

// ErrMFARequiredByPolicy is the code that refuses to remove the account's
// last second step where the instance requires one.
const ErrMFARequiredByPolicy = "mfa_required_by_policy"

// DisableTOTP removes the authenticator app.
func (c *Client) DisableTOTP(ctx context.Context) error {
	return c.do(ctx, http.MethodDelete, "/api/v1/account/mfa/totp", nil, nil)
}

// RegenerateRecoveryCodes issues a fresh set of recovery codes; whatever
// was left of the old ones stops working.
func (c *Client) RegenerateRecoveryCodes(ctx context.Context) ([]string, error) {
	var res struct {
		RecoveryCodes []string `json:"recoveryCodes"`
	}
	err := c.do(ctx, http.MethodPost, "/api/v1/account/mfa/recovery-codes:regenerate", nil, &res)
	return res.RecoveryCodes, err
}

// ListPasskeys returns the account's registered passkeys.
func (c *Client) ListPasskeys(ctx context.Context) ([]Passkey, error) {
	var res struct {
		Passkeys []Passkey `json:"passkeys"`
	}
	err := c.do(ctx, http.MethodGet, "/api/v1/account/passkeys", nil, &res)
	return res.Passkeys, err
}

// RenamePasskey changes what a passkey is called.
func (c *Client) RenamePasskey(ctx context.Context, id, name string) (Passkey, error) {
	var p Passkey
	err := c.do(ctx, http.MethodPatch, "/api/v1/account/passkeys/"+url.PathEscape(id), map[string]string{"name": name}, &p)
	return p, err
}

// DeletePasskey removes a passkey; whatever it was registered on can no
// longer sign in with it.
func (c *Client) DeletePasskey(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/api/v1/account/passkeys/"+url.PathEscape(id), nil, nil)
}
