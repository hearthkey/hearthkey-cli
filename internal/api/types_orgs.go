package api

import (
	"encoding/json"
	"time"
)

// OrganizationCounts is what an organization owns, live rows only.
type OrganizationCounts struct {
	Projects   int `json:"projects"`
	Users      int `json:"users"`
	Identities int `json:"identities"`
	Groups     int `json:"groups"`
}

// Organization is one organization as the server returns it. Roles,
// Privileges, ProjectRoles, ViaGroups and IsMember are the caller's own
// standing in it, empty for an instance admin's row they hold nothing in.
type Organization struct {
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// Roles are organization role slugs (OrgRoles).
	Roles []string `json:"roles"`
	// Privileges is the organization-scope rules the caller holds beyond
	// their roles (project:create, identity:create).
	Privileges json.RawMessage `json:"privileges"`
	// ProjectRoles are the role slugs the caller holds in every project the
	// organization owns.
	ProjectRoles []string           `json:"projectRoles"`
	ViaGroups    []string           `json:"viaGroups"`
	IsMember     bool               `json:"isMember"`
	Counts       OrganizationCounts `json:"counts"`
	DeletedAt    *time.Time         `json:"deletedAt"`
	CreatedBy    *UserRef           `json:"createdBy"`
	CreatedAt    time.Time          `json:"createdAt"`
	UpdatedAt    time.Time          `json:"updatedAt"`
	// Admins is who holds the organization's admin role, set only on an
	// instance admin's listing of every organization.
	Admins *[]UserRef `json:"admins,omitempty"`
}

// Ref is the organization as other shapes name it.
func (o Organization) Ref() OrganizationRef {
	return OrganizationRef{ID: o.ID, Slug: o.Slug, Name: o.Name}
}

// LicenseBanner is the licence state an organizations listing carries, so
// a caller who cannot read the instance's licence still learns when it
// lapses. LapsesAt is set in grace.
type LicenseBanner struct {
	State    LicenseState `json:"state"`
	LapsesAt *time.Time   `json:"lapsesAt"`
}

// OrganizationFilter narrows GET /organizations. All is an instance
// admin's view of every organization, deleted ones included, with their
// admins; Search matches a name or slug.
type OrganizationFilter struct {
	All    bool
	Search string
}

// FirstAdmin is who becomes a new organization's first admin: the caller
// (Type "self"), an existing instance-level user by ID (Type "user"), or a
// new user the organization owns, invited by Email (Type "email").
type FirstAdmin struct {
	Type  string `json:"type"`
	ID    string `json:"id,omitempty"`
	Email string `json:"email,omitempty"`
}

// The FirstAdmin types.
const (
	FirstAdminSelf  = "self"
	FirstAdminUser  = "user"
	FirstAdminEmail = "email"
)

// CreateOrganizationRequest creates an organization. Slug is derived from
// the name when empty; a nil FirstAdmin is the caller. SendMail matters
// only for an emailed first admin, and defaults to true when absent.
type CreateOrganizationRequest struct {
	Name        string      `json:"name"`
	Slug        string      `json:"slug,omitempty"`
	Description string      `json:"description,omitempty"`
	FirstAdmin  *FirstAdmin `json:"firstAdmin,omitempty"`
	SendMail    *bool       `json:"sendMail,omitempty"`
}

// CreatedOrganization is what creating an organization returns: the
// organization, and the invitation of an emailed first admin (null
// otherwise), whose link is shown once.
type CreatedOrganization struct {
	Organization Organization  `json:"organization"`
	Invite       *InviteResult `json:"invite"`
}

// UpdateOrganizationRequest patches an organization; a nil field is left
// alone.
type UpdateOrganizationRequest struct {
	Name        *string `json:"name,omitempty"`
	Slug        *string `json:"slug,omitempty"`
	Description *string `json:"description,omitempty"`
}

// RestoreOrganizationRequest brings a deleted organization back onto a new
// slug, for when the old one has been taken since.
type RestoreOrganizationRequest struct {
	Slug string `json:"slug"`
}

// InstanceLimits are the instance's own ceilings on the policy's
// durations, in seconds, and the floor of the identity token's.
type InstanceLimits struct {
	SessionIdleTimeout  int `json:"sessionIdleTimeout"`
	SessionMaxLifetime  int `json:"sessionMaxLifetime"`
	IdentityTokenTTL    int `json:"identityTokenTtl"`
	IdentityTokenTTLMin int `json:"identityTokenTtlMin"`
}

// OrganizationPolicy binds every principal acting inside an organization.
// The three durations are seconds, null meaning the instance's own value.
type OrganizationPolicy struct {
	RequireMFA           MFAPolicy `json:"requireMfa"`
	SessionIdleTimeout   *int      `json:"sessionIdleTimeout"`
	SessionMaxLifetime   *int      `json:"sessionMaxLifetime"`
	IdentityTokenTTL     *int      `json:"identityTokenTtl"`
	AllowExternalMembers bool      `json:"allowExternalMembers"`
	// HiddenRoles are built-in project role slugs the organization's
	// projects do not offer.
	HiddenRoles []string `json:"hiddenRoles"`
	// ExternalMemberCount is how many memberships instance-level principals
	// hold in the organization or its projects.
	ExternalMemberCount int            `json:"externalMemberCount"`
	InstanceLimits      InstanceLimits `json:"instanceLimits"`
	UpdatedAt           time.Time      `json:"updatedAt"`
}

// UpdatePolicyRequest patches a policy: an absent field is left alone. A
// duration points at the seconds to set, or at nil to go back to the
// instance's value, which is sent as JSON null. HiddenRoles is the whole
// set.
type UpdatePolicyRequest struct {
	RequireMFA           *MFAPolicy `json:"requireMfa,omitempty"`
	SessionIdleTimeout   **int      `json:"sessionIdleTimeout,omitempty"`
	SessionMaxLifetime   **int      `json:"sessionMaxLifetime,omitempty"`
	IdentityTokenTTL     **int      `json:"identityTokenTtl,omitempty"`
	AllowExternalMembers *bool      `json:"allowExternalMembers,omitempty"`
	HiddenRoles          *[]string  `json:"hiddenRoles,omitempty"`
}

// Guardrail is a named list of forbid-only rules an organization applies
// to every principal of one kind in every project it owns.
type Guardrail struct {
	ID          string             `json:"id"`
	Slug        string             `json:"slug"`
	Name        string             `json:"name"`
	Description string             `json:"description"`
	AppliesTo   GuardrailAppliesTo `json:"appliesTo"`
	// Permissions is the project grammar, every rule inverted.
	Permissions json.RawMessage `json:"permissions"`
	CreatedBy   *UserRef        `json:"createdBy"`
	CreatedAt   time.Time       `json:"createdAt"`
	UpdatedAt   time.Time       `json:"updatedAt"`
}

// Rules decodes the guardrail's permissions document.
func (g Guardrail) Rules() ([]Rule, error) { return DecodeRules(g.Permissions) }

// GuardrailRequest creates a guardrail (Slug, AppliesTo and Permissions
// required) or patches one (every field optional). Name defaults to the
// slug.
type GuardrailRequest struct {
	Slug        string             `json:"slug,omitempty"`
	Name        *string            `json:"name,omitempty"`
	Description *string            `json:"description,omitempty"`
	AppliesTo   GuardrailAppliesTo `json:"appliesTo,omitempty"`
	Permissions json.RawMessage    `json:"permissions,omitempty"`
}

// OrganizationStanding is one organization the caller holds a membership
// in, as /auth/me and /account list them.
type OrganizationStanding struct {
	ID        string   `json:"id"`
	Slug      string   `json:"slug"`
	Name      string   `json:"name"`
	Roles     []string `json:"roles"`
	ViaGroups []string `json:"viaGroups"`
	// Owner is whether this organization owns the caller.
	Owner               bool `json:"owner"`
	CanCreateProjects   bool `json:"canCreateProjects"`
	CanCreateIdentities bool `json:"canCreateIdentities"`
}

// OrganizationUser is a user as an organization's people routes show them:
// one it owns, or an external member (an instance-level user holding a
// membership in it or one of its projects). InstanceRole is always null
// here, Groups are the organization's own, and the two "can create"
// answers are about this organization.
type OrganizationUser struct {
	AdminUser
	External bool `json:"external"`
}

// OrganizationUserFilter narrows an organization's people. External, when
// set, keeps only external members (true) or only owned users (false).
type OrganizationUserFilter struct {
	Status   UserStatus
	Search   string
	External *bool
}

// InviteOrganizationUserRequest invites a user the organization will own.
// OrgRole defaults to member; Groups are the organization's group ids and
// Projects its own projects.
type InviteOrganizationUserRequest struct {
	Email    string                `json:"email"`
	OrgRole  string                `json:"orgRole,omitempty"`
	Groups   []string              `json:"groups"`
	Projects []ProjectGrantRequest `json:"projects"`
	SendMail bool                  `json:"sendMail"`
}

// OrganizationInviteResult is what inviting an organization's user
// returns: the user as the organization sees them, and the one-time link.
type OrganizationInviteResult struct {
	User OrganizationUser `json:"user"`
	LinkResult
}

// TransferRequest moves a user, identity or group into an organization, or
// out to the instance with a nil OrganizationID, which is sent as JSON null.
type TransferRequest struct {
	OrganizationID *string `json:"organizationId"`
}
