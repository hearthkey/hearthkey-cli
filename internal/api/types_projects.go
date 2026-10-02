package api

import (
	"time"
)

// Environment is one environment of a project.
type Environment struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	Position  int       `json:"position"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ProjectColors are the colours a project can be shown in, in the server's
// order; it refuses any other with setting_invalid.
var ProjectColors = []string{"red", "orange", "amber", "lime", "green", "teal", "sky", "blue", "violet", "pink"}

// SecretOverwrites are what a write that adds a key can do when the key is
// already there: refuse it, warn until acknowledged, or write a new version.
var SecretOverwrites = []string{"error", "warn", "overwrite"}

// Project is a project as the server returns it. Roles and ViaGroups are
// the caller's own access to it, access inherited through its organization
// included. MFARequiredBy is the level whose two-step requirement applies
// to the caller here, null when none does; MFARequired is whether the
// organization would refuse the caller's own session for want of a second
// step.
type Project struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	// Color is one of ProjectColors.
	Color string `json:"color"`
	// Organization is the organization that owns the project, null for an
	// instance-level one.
	Organization  *OrganizationRef `json:"organization"`
	MFARequired   bool             `json:"mfaRequired"`
	MFARequiredBy *MFARequiredBy   `json:"mfaRequiredBy"`
	// SecretOverwrite is one of SecretOverwrites: what a write with Add does
	// when the key is already there.
	SecretOverwrite string `json:"secretOverwrite"`
	// DefaultEnvironments are the slugs a new secret is offered in, in the
	// project's order; empty leaves it to the client.
	DefaultEnvironments []string      `json:"defaultEnvironments"`
	Environments        []Environment `json:"environments"`
	Roles               []string      `json:"roles"`
	ViaGroups           []string      `json:"viaGroups"`
	IsMember            bool          `json:"isMember"`
	DeletedAt           *time.Time    `json:"deletedAt"`
	// Admins is who holds the admin role, set only on an instance admin's
	// listing of every project and absent everywhere else.
	Admins    *[]UserRef `json:"admins,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

// ProjectFilter narrows GET /projects. All widens it to every project on
// the instance, deleted ones included, where a project the caller does not
// belong to comes back with no roles; Search matches a name or slug.
type ProjectFilter struct {
	All    bool
	Search string
}

// CreateEnvironmentRequest adds an environment to a project. Name is sent
// only when it is set, so the server names the environment after its slug;
// a nil Position appends it.
type CreateEnvironmentRequest struct {
	Slug     string `json:"slug"`
	Name     string `json:"name,omitempty"`
	Position *int   `json:"position,omitempty"`
}

// UpdateEnvironmentRequest is an environment update: a nil field leaves it
// alone. RewriteRules only has an effect alongside Slug, and is only sent
// with it.
type UpdateEnvironmentRequest struct {
	Name         *string `json:"name,omitempty"`
	Slug         *string `json:"slug,omitempty"`
	Position     *int    `json:"position,omitempty"`
	RewriteRules bool    `json:"rewriteRules,omitempty"`
}

// CreateProjectRequest is what POST /projects accepts. Slug is optional:
// the server derives it from Name when it is empty. Environments and
// EnvironmentsFrom are mutually exclusive, and only EnvironmentsFrom is sent
// when both are set; with neither, the server's own defaults apply.
type CreateProjectRequest struct {
	Name        string `json:"name"`
	Slug        string `json:"slug,omitempty"`
	Description string `json:"description,omitempty"`
	// Color is chosen at random by the server when it is empty.
	Color            string                  `json:"color,omitempty"`
	Environments     []NewEnvironmentRequest `json:"environments,omitempty"`
	EnvironmentsFrom string                  `json:"environmentsFrom,omitempty"`
	// OrganizationID puts the project in an organization. Absent, the
	// server places it in the caller's own organization, or on the instance
	// for an instance-level caller.
	OrganizationID string `json:"organizationId,omitempty"`
}

// NewEnvironmentRequest is one environment named in a CreateProjectRequest.
type NewEnvironmentRequest struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

// UpdateProjectRequest is a project update: a nil field leaves it alone.
type UpdateProjectRequest struct {
	Name        *string `json:"name,omitempty"`
	Slug        *string `json:"slug,omitempty"`
	Description *string `json:"description,omitempty"`
	Color       *string `json:"color,omitempty"`
	// SecretOverwrite is one of SecretOverwrites.
	SecretOverwrite *string `json:"secretOverwrite,omitempty"`
	// DefaultEnvironments replaces the whole set; a pointer to an empty
	// slice is sent as [] and clears it, since omitempty drops only nil.
	DefaultEnvironments *[]string `json:"defaultEnvironments,omitempty"`
	// OrganizationID moves the project into the organization it points at,
	// or, pointing at nil (sent as JSON null), out to the instance.
	OrganizationID **string `json:"organizationId,omitempty"`
}

// RestoreProjectRequest brings a deleted project back onto a new slug, for
// when the old one has been taken since.
type RestoreProjectRequest struct {
	Slug string `json:"slug"`
}
