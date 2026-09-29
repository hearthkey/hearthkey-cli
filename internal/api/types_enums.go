package api

// Principal types a membership subject can have. A user and an identity are
// also the principals of a request; a group is only ever a subject.
const (
	PrincipalUser     = "user"
	PrincipalIdentity = "identity"
	PrincipalGroup    = "group"
)
