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
	"strconv"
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
	WebURL         string `json:"webUrl,omitempty"`
	SetupRequired  bool   `json:"setupRequired"`
	DataKeyVersion int    `json:"dataKeyVersion"`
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
	Type           string    `json:"type"`
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Email          string    `json:"email,omitempty"`
	DisplayName    string    `json:"displayName,omitempty"`
	ClientID       string    `json:"clientId,omitempty"`
	AllowPatterns  []string  `json:"allowPatterns,omitempty"`
	TokenExpiresAt time.Time `json:"tokenExpiresAt"`
}

// SetupRequest creates the admin user.
type SetupRequest struct {
	Email     string `json:"email"`
	Password  string `json:"password"`
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
}

// Setup creates the first user and returns a logged-in session.
func (c *Client) Setup(ctx context.Context, req SetupRequest) (Session, error) {
	var s Session
	err := c.do(ctx, http.MethodPost, "/api/v1/setup", req, &s)
	return s, err
}

// Login exchanges an email and password for a session.
func (c *Client) Login(ctx context.Context, email, password string) (Session, error) {
	var s Session
	err := c.do(ctx, http.MethodPost, "/api/v1/auth/login", map[string]string{"email": email, "password": password}, &s)
	return s, err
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

// Secret is a secret without its value.
type Secret struct {
	Key       string    `json:"key"`
	Comment   string    `json:"comment"`
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	// Warnings are the key checks that fired at warn level under the
	// server's key policy when the secret was written; only a PUT returns them.
	Warnings []Warning `json:"warnings,omitempty"`
}

// Warning is a check the server applied and reported rather than refused,
// in the shape of an error body.
type Warning struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Params  map[string]any `json:"params,omitempty"`
}

// SecretList is the server's GET /secrets response.
type SecretList struct {
	Secrets   []Secret `json:"secrets"`
	Limit     int      `json:"limit"`
	Truncated bool     `json:"truncated"`
}

// Principal names who did something.
type Principal struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// SecretValue is a secret with the value of one version.
type SecretValue struct {
	Key            string    `json:"key"`
	Value          string    `json:"value"`
	Comment        string    `json:"comment"`
	Version        int       `json:"version"`
	CurrentVersion int       `json:"currentVersion"`
	CreatedBy      Principal `json:"createdBy"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
	VersionAt      time.Time `json:"versionAt"`
}

// SecretVersion is one history entry.
type SecretVersion struct {
	Version       int       `json:"version"`
	CreatedBy     Principal `json:"createdBy"`
	CreatedByName string    `json:"createdByName"`
	CreatedAt     time.Time `json:"createdAt"`
}

// SecretVersions is the server's GET /secrets/{key}/versions response.
type SecretVersions struct {
	Key            string          `json:"key"`
	CurrentVersion int             `json:"currentVersion"`
	Versions       []SecretVersion `json:"versions"`
}

// Export is the server's POST /secrets:export response.
type Export struct {
	Secrets   []SecretValue `json:"secrets"`
	Limit     int           `json:"limit"`
	Truncated bool          `json:"truncated"`
}

// secretPath builds /api/v1/secrets/{key} with the key percent-encoded, so
// a key whose last segment is "versions" is never mistaken for the history
// sub-resource.
func secretPath(key string) string {
	return "/api/v1/secrets/" + url.PathEscape(key)
}

// ListSecrets lists readable secrets under prefix, without values.
func (c *Client) ListSecrets(ctx context.Context, prefix string) (SecretList, error) {
	var list SecretList
	path := "/api/v1/secrets"
	if prefix != "" {
		path += "?prefix=" + url.QueryEscape(prefix)
	}
	err := c.do(ctx, http.MethodGet, path, nil, &list)
	return list, err
}

// GetSecret reads one secret; version 0 is the current one.
func (c *Client) GetSecret(ctx context.Context, key string, version int) (SecretValue, error) {
	var v SecretValue
	path := secretPath(key)
	if version > 0 {
		path += "?version=" + strconv.Itoa(version)
	}
	err := c.do(ctx, http.MethodGet, path, nil, &v)
	return v, err
}

// ErrAcknowledgementRequired is the code the server answers with when the
// key fired checks set to warn and acknowledge was false.
const ErrAcknowledgementRequired = "key_acknowledgement_required"

// PutSecret creates or updates a secret. acknowledge accepts the warn-level
// key checks a previous attempt reported.
func (c *Client) PutSecret(ctx context.Context, key, value string, comment *string, acknowledge bool) (secret Secret, created bool, err error) {
	body := map[string]any{"value": value}
	if comment != nil {
		body["comment"] = *comment
	}
	if acknowledge {
		body["acknowledgeWarnings"] = true
	}
	status, err := c.doStatus(ctx, http.MethodPut, secretPath(key), body, &secret)
	return secret, status == http.StatusCreated, err
}

// DeleteSecret soft-deletes a secret.
func (c *Client) DeleteSecret(ctx context.Context, key string) error {
	return c.do(ctx, http.MethodDelete, secretPath(key), nil, nil)
}

// SecretVersions lists a secret's history, newest first.
func (c *Client) SecretVersions(ctx context.Context, key string) (SecretVersions, error) {
	var v SecretVersions
	err := c.do(ctx, http.MethodGet, secretPath(key)+"/versions", nil, &v)
	return v, err
}

// ExportSecrets fetches current values under the prefixes in one call; no
// prefixes means everything the caller may read.
func (c *Client) ExportSecrets(ctx context.Context, prefixes []string) (Export, error) {
	var e Export
	if prefixes == nil {
		prefixes = []string{}
	}
	err := c.do(ctx, http.MethodPost, "/api/v1/secrets:export", map[string][]string{"prefixes": prefixes}, &e)
	return e, err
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
	if in != nil {
		buf, err := json.Marshal(in)
		if err != nil {
			return 0, err
		}
		body = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
	if err != nil {
		return 0, err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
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

// Identity is a machine identity without its secret.
type Identity struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	ClientID      string     `json:"clientId"`
	AllowPatterns []string   `json:"allowPatterns"`
	LastLoginAt   *time.Time `json:"lastLoginAt"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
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

// ListIdentities returns every identity in name order.
func (c *Client) ListIdentities(ctx context.Context) ([]Identity, error) {
	var res struct {
		Identities []Identity `json:"identities"`
	}
	err := c.do(ctx, http.MethodGet, "/api/v1/identities", nil, &res)
	return res.Identities, err
}

// CreateIdentity creates an identity and returns its one-time client secret.
func (c *Client) CreateIdentity(ctx context.Context, name string, allow []string) (IdentityCredentials, error) {
	if allow == nil {
		allow = []string{}
	}
	var res IdentityCredentials
	err := c.do(ctx, http.MethodPost, "/api/v1/identities", map[string]any{"name": name, "allowPatterns": allow}, &res)
	return res, err
}

// UpdateIdentity renames an identity and/or replaces its allow patterns; a
// nil argument leaves that field alone.
func (c *Client) UpdateIdentity(ctx context.Context, id string, name *string, allow *[]string) (Identity, error) {
	body := map[string]any{}
	if name != nil {
		body["name"] = *name
	}
	if allow != nil {
		pats := *allow
		if pats == nil {
			pats = []string{}
		}
		body["allowPatterns"] = pats
	}
	var res Identity
	err := c.do(ctx, http.MethodPatch, "/api/v1/identities/"+url.PathEscape(id), body, &res)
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
