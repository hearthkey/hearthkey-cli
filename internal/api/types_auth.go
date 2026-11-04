package api

import (
	"time"
)

// Status mirrors the server's GET /api/v1/status response.
type Status struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	Commit   string `json:"commit"`
	Date     string `json:"date"`
	Uptime   string `json:"uptime"`
	Database string `json:"database"`
	UI       string `json:"ui"`
	// WebURL is where the web UI is served when it is not the API origin.
	WebURL        string `json:"webUrl,omitempty"`
	SetupRequired bool   `json:"setupRequired"`
	// SetupTokenRequired is whether POST /setup also asks for the token the
	// server derived from its root key. It never carries the token itself.
	SetupTokenRequired bool `json:"setupTokenRequired"`
	DataKeyVersion     int  `json:"dataKeyVersion"`
	// PublicURL is the base a bare link from the server resolves against; empty
	// until HEARTHKEY_PUBLIC_URL is set.
	PublicURL string `json:"publicUrl"`
	// MailConfigured is whether the server has an SMTP host to send through.
	MailConfigured bool `json:"mailConfigured"`
	// PasskeysAvailable is whether the server can register passkeys.
	PasskeysAvailable bool `json:"passkeysAvailable"`
	// Mail is how outbound mail leaves: "smtp", or "log" when there is no
	// relay and a message only reaches the server log.
	Mail string `json:"mail"`
	// Features is what the operator turned on.
	Features Features `json:"features"`
}

// Features is every optional feature the server answers by name.
type Features struct {
	// Organizations is HEARTHKEY_ORGANIZATIONS on the server. Off, the
	// organizations that exist keep working and can be removed, but none
	// can be created or grow.
	Organizations bool `json:"organizations"`
}

// User is a user account as the server returns it. DisplayName is derived
// from the two names by the server.
type User struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	FirstName   string `json:"firstName"`
	LastName    string `json:"lastName"`
	DisplayName string `json:"displayName"`
	// PhotoURL is null when the user has no photo.
	PhotoURL  *string   `json:"photoUrl"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Session is what setup and login return: a bearer token and who it is for.
// The token is absent only from a session issued as a browser cookie, which
// this CLI never asks for.
type Session struct {
	Token     string    `json:"token,omitempty"`
	ExpiresAt time.Time `json:"expiresAt"`
	User      User      `json:"user"`
}

// Me describes the principal behind the client's token.
type Me struct {
	Type PrincipalType `json:"type"`
	ID   string        `json:"id"`
	Name string        `json:"name"`
	// Email and the names are set for users.
	Email       string `json:"email,omitempty"`
	FirstName   string `json:"firstName,omitempty"`
	LastName    string `json:"lastName,omitempty"`
	DisplayName string `json:"displayName,omitempty"`
	// InstanceRole is "admin" or "member"; it is null for a user an
	// organization owns and absent for an identity.
	InstanceRole *InstanceRole `json:"instanceRole,omitempty"`
	// Organization owns the user or identity, null for an instance-level
	// one; Organizations are the ones the caller holds a membership in.
	Organization  *OrganizationRef       `json:"organization"`
	Organizations []OrganizationStanding `json:"organizations"`
	// Locale is the language a user chose, null when they chose none.
	Locale *string `json:"locale"`
	// PhotoURL is a user's photo, null when they have none and for an
	// identity, which has no profile.
	PhotoURL *string `json:"photoUrl"`
	// ClientID is set for identities.
	ClientID string `json:"clientId,omitempty"`
	// AuthMethods is how this session proved who it is, in the order it did.
	AuthMethods            []string  `json:"authMethods"`
	CanCreateProjects      bool      `json:"canCreateProjects"`
	CanCreateIdentities    bool      `json:"canCreateIdentities"`
	CanCreateOrganizations bool      `json:"canCreateOrganizations"`
	TokenExpiresAt         time.Time `json:"tokenExpiresAt"`
}

// SetupRequest creates the admin user.
type SetupRequest struct {
	Email     string `json:"email"`
	Password  string `json:"password"`
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	// SetupToken is what a server started with HEARTHKEY_REQUIRE_SETUP_TOKEN
	// asks for; omitted where the status says none is wanted.
	SetupToken string `json:"setupToken,omitempty"`
}

// LoginResult is what a login answers with: a session, or the
// second step the account has to take first, with the token that carries
// the half-finished login into it.
type LoginResult struct {
	Session
	// MFARequired means the account has a second step set up and must use
	// one of Methods now.
	MFARequired bool `json:"mfaRequired"`
	// MFAEnrollmentRequired means the instance requires a second step and
	// this account has none yet, so it must set one up to finish signing in.
	MFAEnrollmentRequired bool     `json:"mfaEnrollmentRequired"`
	MFAToken              string   `json:"mfaToken"`
	Methods               []string `json:"methods"`
	ExpiresIn             int      `json:"expiresIn"`
}

// Offers reports whether the half-finished login accepts a second step of
// this kind ("totp", "recovery", "passkey").
func (r LoginResult) Offers(method string) bool {
	for _, m := range r.Methods {
		if m == method {
			return true
		}
	}
	return false
}

// StepUpRequest answers a step_up_required challenge: a password, and a
// code from an authenticator app when the challenge's params ask for one.
type StepUpRequest struct {
	Password string `json:"password"`
	Code     string `json:"code,omitempty"`
}

// LoginRequest is the password step of a login.
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// SecondStepRequest finishes a login that needs a second step: the token
// the password step handed out, and a code from the authenticator app or a
// recovery code.
type SecondStepRequest struct {
	MFAToken string `json:"mfaToken"`
	Code     string `json:"code"`
}

// ChangePasswordRequest replaces the caller's password.
type ChangePasswordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

// CLILoginRequest starts a browser login; Label says what is asking, for the
// person approving it.
type CLILoginRequest struct {
	Label string `json:"label"`
}

// CLILoginPollRequest proves a poll comes from whoever started the login.
type CLILoginPollRequest struct {
	Secret string `json:"secret"`
}

// CLILoginStart is the server's response to starting a browser login. The
// secret proves ownership when polling; UserCode is printed for the person
// to type into the approval page and is never put in the link.
type CLILoginStart struct {
	ID           string    `json:"id"`
	Secret       string    `json:"secret"`
	UserCode     string    `json:"userCode"`
	ExpiresAt    time.Time `json:"expiresAt"`
	PollInterval int       `json:"pollInterval"`
}

// CLILoginPoll is one poll of a pending browser login. Token, ExpiresAt and
// User are set only when Status is "approved".
type CLILoginPoll struct {
	Status    string     `json:"status"`
	Token     string     `json:"token,omitempty"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	User      *User      `json:"user,omitempty"`
}

// RecoverySession is a session finished with a recovery code, which says
// how many of the account's codes are left afterwards. Only the recovery
// route sets RecoveryCodesRemaining, so it is nil from any other.
type RecoverySession struct {
	Session
	RecoveryCodesRemaining *int `json:"recoveryCodesRemaining,omitempty"`
}
