package api

// The enum-like strings the wire types carry. Each is a closed set the
// server decides; a value this CLI does not know still decodes, and is shown
// as the server spelled it.

// PrincipalType is the kind of principal a Principal names. A user and an
// identity are also the principals of a request; a group is only ever a
// subject.
type PrincipalType string

// The principal types.
const (
	PrincipalUser     PrincipalType = "user"
	PrincipalIdentity PrincipalType = "identity"
	PrincipalGroup    PrincipalType = "group"
)

// UserStatus is where a user stands in the account lifecycle.
type UserStatus string

// The user statuses: invited until the invitation is accepted, then active
// or disabled.
const (
	UserInvited  UserStatus = "invited"
	UserActive   UserStatus = "active"
	UserDisabled UserStatus = "disabled"
)

// InstanceRole is the role a user holds on the instance, or a group gives
// the people in it.
type InstanceRole string

// The instance roles.
const (
	InstanceAdmin  InstanceRole = "admin"
	InstanceMember InstanceRole = "member"
)

// MFAPolicy is the instance's requireMfa level: who must sign in with a
// second step.
type MFAPolicy string

// The MFA policy levels.
const (
	MFAOff      MFAPolicy = "off"
	MFAAdmins   MFAPolicy = "admins"
	MFAEveryone MFAPolicy = "everyone"
)
