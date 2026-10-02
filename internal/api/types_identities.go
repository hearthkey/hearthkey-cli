package api

import (
	"time"
)

// Identity is a machine identity without its secret. It starts with no
// access; what it can reach comes from its memberships (hk members), the
// same as a user. Organization is its owner, null for an instance-level
// identity; CreatedBy is null when the creator is gone or unrecorded.
type Identity struct {
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	ClientID     string           `json:"clientId"`
	Organization *OrganizationRef `json:"organization"`
	CreatedBy    *UserRef         `json:"createdBy"`
	LastLoginAt  *time.Time       `json:"lastLoginAt"`
	CreatedAt    time.Time        `json:"createdAt"`
	UpdatedAt    time.Time        `json:"updatedAt"`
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

// IdentityLoginRequest is an identity's client id and secret, exchanged for
// a token.
type IdentityLoginRequest struct {
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
}

// IdentityRequest creates or renames an identity; the name is all either
// takes.
type IdentityRequest struct {
	Name string `json:"name"`
}
