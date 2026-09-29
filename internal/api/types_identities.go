package api

import (
	"time"
)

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
