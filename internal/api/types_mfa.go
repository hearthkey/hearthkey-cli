package api

import (
	"time"
)

// TOTPDetails is when the account's authenticator app was confirmed and
// last used; a nil TOTPDetails means there is no app.
type TOTPDetails struct {
	ConfirmedAt *time.Time `json:"confirmedAt"`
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
// what the instance asks of it. It is the long form of MFASummary, the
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

// TOTPSetup is a new authenticator secret, waiting to be confirmed with a
// code from the app it is put into. The URI is what a QR code carries.
type TOTPSetup struct {
	Secret     string `json:"secret"`
	OTPAuthURI string `json:"otpauthUri"`
}

// ConfirmTOTPRequest turns a new authenticator app on with a code from it.
type ConfirmTOTPRequest struct {
	Code string `json:"code"`
}

// RenamePasskeyRequest changes what a passkey is called.
type RenamePasskeyRequest struct {
	Name string `json:"name"`
}
