// Package api is the HTTP client for the Hearthkey server.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
	"github.com/hearthkey/hearthkey-cli/internal/version"
)

// Client talks to one Hearthkey server.
type Client struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

// New returns a client for baseURL. token may be empty.
func New(baseURL, token string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Token:   token,
		HTTP:    &http.Client{Timeout: 30 * time.Second},
	}
}

// Error is a non-2xx response from the server.
type Error struct {
	Status  int
	Code    string
	Message string
	// Params are the envelope's params, when the code carries any.
	Params map[string]any
}

// Warnings returns the findings a key_acknowledgement_required error asks
// the caller to acknowledge, or nil for any other error.
func (e *Error) Warnings() []Warning {
	raw, _ := e.Params["warnings"].([]any)
	var out []Warning
	for _, r := range raw {
		m, _ := r.(map[string]any)
		w := Warning{}
		w.Code, _ = m["code"].(string)
		w.Message, _ = m["message"].(string)
		w.Params, _ = m["params"].(map[string]any)
		if w.Code != "" {
			out = append(out, w)
		}
	}
	return out
}

// Error renders the response for the terminal, with the server's code and
// message cleaned of control characters.
func (e *Error) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("server returned %d (%s): %s", e.Status, ui.Clean(e.Code), ui.Clean(e.Message))
	}
	return fmt.Sprintf("server returned %d: %s", e.Status, ui.Clean(e.Message))
}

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
}

// Status fetches the server status.
func (c *Client) Status(ctx context.Context) (Status, error) {
	var s Status
	err := c.do(ctx, http.MethodGet, "/api/v1/status", nil, &s)
	return s, err
}

// User is a user account as the server returns it. DisplayName is derived
// from the two names by the server.
type User struct {
	ID          string    `json:"id"`
	Email       string    `json:"email"`
	FirstName   string    `json:"firstName"`
	LastName    string    `json:"lastName"`
	DisplayName string    `json:"displayName"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// Session is what setup and login return: a bearer token and who it is for.
type Session struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
	User      User      `json:"user"`
}

// Me describes the principal behind the client's token.
type Me struct {
	Type        string `json:"type"`
	ID          string `json:"id"`
	Name        string `json:"name"`
	Email       string `json:"email,omitempty"`
	DisplayName string `json:"displayName,omitempty"`
	ClientID    string `json:"clientId,omitempty"`
	// InstanceRole is "admin" or "member"; identities have none.
	InstanceRole string `json:"instanceRole,omitempty"`
	// AuthMethods is how this session proved who it is, in the order it did.
	AuthMethods       []string  `json:"authMethods,omitempty"`
	PhotoURL          string    `json:"photoUrl,omitempty"`
	Locale            string    `json:"locale,omitempty"`
	CanCreateProjects bool      `json:"canCreateProjects"`
	TokenExpiresAt    time.Time `json:"tokenExpiresAt"`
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

// Setup creates the first user and returns a logged-in session.
func (c *Client) Setup(ctx context.Context, req SetupRequest) (Session, error) {
	var s Session
	err := c.do(ctx, http.MethodPost, "/api/v1/setup", req, &s)
	return s, err
}

// LoginResult is what a login answers with (P2 §6): a session, or the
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

// Login exchanges an email and password for a session, or for the second
// step the account still owes.
func (c *Client) Login(ctx context.Context, email, password string) (LoginResult, error) {
	var r LoginResult
	err := c.do(ctx, http.MethodPost, "/api/v1/auth/login", map[string]string{"email": email, "password": password}, &r)
	return r, err
}

// Logout revokes the client's token.
func (c *Client) Logout(ctx context.Context) error {
	return c.do(ctx, http.MethodPost, "/api/v1/auth/logout", nil, nil)
}

// Me returns the principal behind the client's token.
func (c *Client) Me(ctx context.Context) (Me, error) {
	var m Me
	err := c.do(ctx, http.MethodGet, "/api/v1/auth/me", nil, &m)
	return m, err
}

// ChangePassword replaces the caller's password, revoking every other
// session; the route predates this design (D05) and is unchanged by it.
func (c *Client) ChangePassword(ctx context.Context, currentPassword, newPassword string) error {
	return c.do(ctx, http.MethodPut, "/api/v1/auth/password", map[string]string{
		"currentPassword": currentPassword, "newPassword": newPassword,
	}, nil)
}

// ErrStepUpRequired is the code a sensitive route answers with when the
// session must reconfirm who it is before continuing.
const ErrStepUpRequired = "step_up_required"

// StepUpRequest answers a step_up_required challenge: a password, and a
// code from an authenticator app when the challenge's params ask for one.
type StepUpRequest struct {
	Password string
	Code     string
}

// StepUp satisfies a step-up challenge; the caller that hit 403
// step_up_required retries its own request once afterward.
func (c *Client) StepUp(ctx context.Context, req StepUpRequest) error {
	body := map[string]string{"password": req.Password}
	if req.Code != "" {
		body["code"] = req.Code
	}
	return c.do(ctx, http.MethodPost, "/api/v1/auth/step-up", body, nil)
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

// StartCLILogin opens a browser login the user approves in the web UI.
func (c *Client) StartCLILogin(ctx context.Context, label string) (CLILoginStart, error) {
	var s CLILoginStart
	err := c.do(ctx, http.MethodPost, "/api/v1/auth/cli", map[string]string{"label": label}, &s)
	return s, err
}

// PollCLILogin asks whether the login has been decided. An approved login
// returns its token exactly once.
func (c *Client) PollCLILogin(ctx context.Context, id, secret string) (CLILoginPoll, error) {
	var p CLILoginPoll
	err := c.do(ctx, http.MethodPost, "/api/v1/auth/cli/"+url.PathEscape(id)+"/poll", map[string]string{"secret": secret}, &p)
	return p, err
}

// do sends one JSON request. in is encoded as the body when non-nil; out is
// decoded from a 2xx body when non-nil.
func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	_, err := c.doStatus(ctx, method, path, in, out)
	return err
}

// doStatus is do, also returning the HTTP status of a successful response.
func (c *Client) doStatus(ctx context.Context, method, path string, in, out any) (int, error) {
	var body io.Reader
	contentType := ""
	if in != nil {
		buf, err := json.Marshal(in)
		if err != nil {
			return 0, err
		}
		body = bytes.NewReader(buf)
		contentType = "application/json"
	}
	return c.send(ctx, method, path, contentType, body, out)
}

// doBytes sends a request whose body is already-encoded bytes, such as an
// image upload, rather than JSON built from a Go value.
func (c *Client) doBytes(ctx context.Context, method, path, contentType string, body io.Reader, out any) (int, error) {
	return c.send(ctx, method, path, contentType, body, out)
}

// send is the one place a request leaves this client, shared by the JSON
// path (doStatus) and the raw-body path (doBytes).
func (c *Client) send(ctx context.Context, method, path, contentType string, body io.Reader, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
	if err != nil {
		return 0, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "hearthkey-cli/"+version.Version)
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return 0, fmt.Errorf("connect to %s: %w", c.BaseURL, err)
	}
	defer func() { _ = res.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return 0, err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		apiErr := &Error{Status: res.StatusCode, Message: http.StatusText(res.StatusCode)}
		var envelope struct {
			Error struct {
				Code    string         `json:"code"`
				Message string         `json:"message"`
				Params  map[string]any `json:"params"`
			} `json:"error"`
		}
		if json.Unmarshal(raw, &envelope) == nil && envelope.Error.Message != "" {
			apiErr.Code, apiErr.Message, apiErr.Params = envelope.Error.Code, envelope.Error.Message, envelope.Error.Params
		}
		return res.StatusCode, apiErr
	}
	if out == nil || len(raw) == 0 {
		return res.StatusCode, nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return res.StatusCode, fmt.Errorf("decode response from %s: %w", path, err)
	}
	return res.StatusCode, nil
}

// Identity is a machine identity without its secret. It starts with no
// access; what it can reach comes from its memberships (hk members), the
// same as a user.
type Identity struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	ClientID    string     `json:"clientId"`
	LastLoginAt *time.Time `json:"lastLoginAt"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// IdentityCredentials is an identity together with a freshly issued client
// secret, as create and rotate return it. The secret is never shown again.
type IdentityCredentials struct {
	Identity
	ClientSecret string `json:"clientSecret"`
}

// IdentityToken is the server's response to an identity login, shaped like
// Infisical's universal auth.
type IdentityToken struct {
	AccessToken       string `json:"accessToken"`
	ExpiresIn         int    `json:"expiresIn"`
	AccessTokenMaxTTL int    `json:"accessTokenMaxTTL"`
	TokenType         string `json:"tokenType"`
}

// IdentityLogin exchanges a client id and secret for a one-hour token.
func (c *Client) IdentityLogin(ctx context.Context, clientID, clientSecret string) (IdentityToken, error) {
	var t IdentityToken
	err := c.do(ctx, http.MethodPost, "/api/v1/auth/identity/login", map[string]string{"clientId": clientID, "clientSecret": clientSecret}, &t)
	return t, err
}

// ListIdentities returns the part of the identities whose name contains
// search that p selects, in name order.
func (c *Client) ListIdentities(ctx context.Context, search string, p Page) (List[Identity], error) {
	return pages(p, func(q url.Values) ([]Identity, string, *int, error) {
		if search != "" {
			q.Set("search", search)
		}
		var page struct {
			Identities []Identity `json:"identities"`
			listPage
		}
		err := c.do(ctx, http.MethodGet, "/api/v1/identities?"+q.Encode(), nil, &page)
		return page.Identities, page.NextCursor, page.TotalCount, err
	})
}

// CreateIdentity creates an identity with no access and returns its
// one-time client secret.
func (c *Client) CreateIdentity(ctx context.Context, name string) (IdentityCredentials, error) {
	var res IdentityCredentials
	err := c.do(ctx, http.MethodPost, "/api/v1/identities", map[string]any{"name": name}, &res)
	return res, err
}

// UpdateIdentity renames an identity; its client id and secret stay the same.
func (c *Client) UpdateIdentity(ctx context.Context, id, name string) (Identity, error) {
	var res Identity
	err := c.do(ctx, http.MethodPatch, "/api/v1/identities/"+url.PathEscape(id), map[string]any{"name": name}, &res)
	return res, err
}

// RotateIdentity issues a new client secret; the old one stops working.
func (c *Client) RotateIdentity(ctx context.Context, id string) (IdentityCredentials, error) {
	var res IdentityCredentials
	err := c.do(ctx, http.MethodPost, "/api/v1/identities/"+url.PathEscape(id)+"/rotate", nil, &res)
	return res, err
}

// DeleteIdentity removes an identity and revokes its tokens.
func (c *Client) DeleteIdentity(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/api/v1/identities/"+url.PathEscape(id), nil, nil)
}
