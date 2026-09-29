package api

// PersonRef is how a user appears to a caller who is not an instance admin:
// name and photo, never an email except through /directory.
type PersonRef struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	PhotoURL string `json:"photoUrl"`
	Status   string `json:"status"`
}

// DisplayName is what a table shows for the person: their name, or, before
// they have set one (an invitation not yet accepted, so Name is empty and
// there is no email to fall back to outside /directory), a note that says
// so instead of a blank cell.
func (r PersonRef) DisplayName() string {
	if r.Name != "" {
		return r.Name
	}
	if r.Status == "invited" {
		return "invited"
	}
	return r.ID
}

// IdentityRef names a machine identity in a member list.
type IdentityRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// GroupRef is enough of a group to carry it in a membership or an instance
// privilege, and to resolve a slug someone typed to the id a request needs,
// for the areas that address a group without owning the groups area.
type GroupRef struct {
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	MemberCount int    `json:"memberCount"`
}

// listPage is the paging half of every list response.
type listPage struct {
	NextCursor string  `json:"nextCursor"`
	TotalCount int     `json:"totalCount"`
	Offset     int     `json:"offset"`
	PrevCursor *string `json:"prevCursor"`
}

// Warning is a check the server applied and reported rather than refused,
// in the shape of an error body.
type Warning struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Params  map[string]any `json:"params,omitempty"`
}

// Principal names who did something.
type Principal struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}
