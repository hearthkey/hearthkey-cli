package api

import (
	"time"
)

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
	ID           string               `json:"id"`
	Slug         string               `json:"slug"`
	Name         string               `json:"name"`
	Organization *OrganizationRef     `json:"organization"`
	ViaGroups    []string             `json:"viaGroups"`
	Roles        []AccountProjectRole `json:"roles"`
}

// Account is GET /account: the caller's own record. Organization owns the
// account, null for an instance-level one; Organizations are those it holds
// a membership in.
type Account struct {
	User              AdminUser              `json:"user"`
	Organization      *OrganizationRef       `json:"organization"`
	Organizations     []OrganizationStanding `json:"organizations"`
	Locale            *string                `json:"locale"`
	PendingEmail      *PendingEmail          `json:"pendingEmail"`
	PasswordChangedAt *time.Time             `json:"passwordChangedAt"`
	Groups            []GroupRef             `json:"groups"`
	Projects          []AccountProject       `json:"projects"`
}

// UpdateAccountRequest is a PATCH /account request. A nil field leaves the
// existing value alone; DisplayName's pointer is what lets an explicit
// empty string clear it rather than being read as "not given".
type UpdateAccountRequest struct {
	FirstName   *string `json:"firstName,omitempty"`
	LastName    *string `json:"lastName,omitempty"`
	DisplayName *string `json:"displayName,omitempty"`
	Locale      *string `json:"locale,omitempty"`
}

// EmailChangeRequest starts a change of the account's email, proven with
// the current password.
type EmailChangeRequest struct {
	NewEmail        string `json:"newEmail"`
	CurrentPassword string `json:"currentPassword"`
}

// Photo is what setting a photo returns.
type Photo struct {
	PhotoURL string `json:"photoUrl"`
}

// AccountSession is one live token of the account (GET /account/sessions).
// Named apart from Session, which is what a login or setup returns.
type AccountSession struct {
	ID          string     `json:"id"`
	Kind        string     `json:"kind"` // "browser" or "cli"
	Label       string     `json:"label"`
	UserAgent   string     `json:"userAgent"`
	CreatedFrom string     `json:"createdFrom"`
	AuthMethods []string   `json:"authMethods"`
	Current     bool       `json:"current"`
	CreatedAt   time.Time  `json:"createdAt"`
	LastUsedAt  *time.Time `json:"lastUsedAt"`
	ExpiresAt   time.Time  `json:"expiresAt"`
}
