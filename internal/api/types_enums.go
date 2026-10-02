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
// the people in it. A user an organization owns holds none, which the wire
// carries as null.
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

// OrgRole is a built-in organization role: the only roles an organization
// membership holds itself (its project roles are separate).
type OrgRole string

// The organization roles.
const (
	OrgRoleAdmin    OrgRole = "admin"
	OrgRoleMember   OrgRole = "member"
	OrgRoleNoAccess OrgRole = "no-access"
)

// OrgRoles are the organization roles in the server's order.
var OrgRoles = []string{string(OrgRoleAdmin), string(OrgRoleMember), string(OrgRoleNoAccess)}

// LicenseState is where the instance's licence stands: none held
// (community), in force (licensed, or grace once a renewal is overdue), or
// run out (lapsed), when organizations keep working but stop growing.
type LicenseState string

// The licence states.
const (
	LicenseCommunity LicenseState = "community"
	LicenseLicensed  LicenseState = "licensed"
	LicenseGrace     LicenseState = "grace"
	LicenseLapsed    LicenseState = "lapsed"
)

// GuardrailAppliesTo is which principals an organization guardrail binds.
type GuardrailAppliesTo string

// The guardrail populations.
const (
	GuardrailUsers      GuardrailAppliesTo = "users"
	GuardrailIdentities GuardrailAppliesTo = "identities"
	GuardrailAll        GuardrailAppliesTo = "all"
)

// GuardrailAppliesTos are the populations in the server's order.
var GuardrailAppliesTos = []string{string(GuardrailUsers), string(GuardrailIdentities), string(GuardrailAll)}

// MFARequiredBy is the level whose two-step requirement applies to the
// caller in a project.
type MFARequiredBy string

// The levels a two-step requirement comes from.
const (
	MFARequiredByInstance     MFARequiredBy = "instance"
	MFARequiredByOrganization MFARequiredBy = "organization"
)

// MembershipScope is where a membership attaches.
type MembershipScope string

// The membership scopes.
const (
	ScopeProject      MembershipScope = "project"
	ScopeOrganization MembershipScope = "organization"
)

// PrivilegeTarget is what an organization membership's additional
// privilege applies to: the organization itself (scope) or every project
// it owns (projects). A project membership's privileges are all scope.
type PrivilegeTarget string

// The privilege targets.
const (
	TargetScope    PrivilegeTarget = "scope"
	TargetProjects PrivilegeTarget = "projects"
)
