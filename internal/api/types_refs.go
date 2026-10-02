package api

import "time"

// The small shapes the other areas' types are built from: who a row is
// about, how long a grant lasts, where a page of a list sits, and what an
// error or a warning says.

// UserRef is how a user appears beside something else (who holds a
// grant, who made it, a match from /directory) to a caller who has no
// business with their whole record: a name, an address and a photo.
type UserRef struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
	// PhotoURL is null when the person has no photo.
	PhotoURL *string    `json:"photoUrl"`
	Status   UserStatus `json:"status"`
}

// DisplayName is what a table shows for the person: their name, or, before
// they have set one (an invitation not yet accepted, so Name is empty), a
// note that says so instead of a blank cell. The email is not the fallback:
// a table that wants it shows it in a column of its own.
func (r UserRef) DisplayName() string {
	if r.Name != "" {
		return r.Name
	}
	if r.Status == UserInvited {
		return "invited"
	}
	return r.ID
}

// IdentityRef names a machine identity in a member list.
type IdentityRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// GroupRef names a group: in a user's or an account's group list, and in
// the groups listing when all a command wants is to resolve a slug someone
// typed to the id a request needs.
type GroupRef struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// OrganizationRef names the organization something belongs to: a project,
// a user, an identity, a group, a role or a membership.
type OrganizationRef struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// GroupSubject is a group named as the subject of something else, a project
// membership or an instance grant, with how many principals it holds.
type GroupSubject struct {
	GroupRef
	MemberCount int `json:"memberCount"`
}

// Principal names who a row is about or who did something: a user, an
// identity, or, as a subject only, a group.
type Principal struct {
	Type PrincipalType `json:"type"`
	ID   string        `json:"id"`
}

// TemporaryWindow is the five temporary fields a role assignment, an
// additional privilege and an instance grant share, as Infisical shapes
// them, and whether the window has closed. They are empty on a grant that
// does not expire; an expired one is kept and listed, marked.
type TemporaryWindow struct {
	IsTemporary              bool       `json:"isTemporary"`
	TemporaryMode            string     `json:"temporaryMode"`
	TemporaryRange           string     `json:"temporaryRange"`
	TemporaryAccessStartTime *time.Time `json:"temporaryAccessStartTime"`
	TemporaryAccessEndTime   *time.Time `json:"temporaryAccessEndTime"`
	Expired                  bool       `json:"expired"`
}

// PageInfo is the paging half of every list response, beside its rows:
// the cursors of the pages after and before this one (null when there is
// none), how many rows the listing holds across every page, and how many
// come before this page's first.
type PageInfo struct {
	NextCursor *string `json:"nextCursor"`
	PrevCursor *string `json:"prevCursor"`
	TotalCount int     `json:"totalCount"`
	Offset     int     `json:"offset"`
}

// ErrorResponse is the envelope of every non-2xx JSON response.
type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

// ErrorBody is a stable code, a fixed English message and the params behind
// it. It is also the shape of a warning: a check the server applied and
// reported rather than refused.
type ErrorBody struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Params  map[string]any `json:"params,omitempty"`
}
