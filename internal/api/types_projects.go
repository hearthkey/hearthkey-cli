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

// Project is a project as the server returns it. Roles and ViaGroups are
// the caller's own access to it; MFARequired is whether EnforceMFA refuses
// the caller's own session.
type Project struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Slug         string        `json:"slug"`
	Description  string        `json:"description"`
	EnforceMFA   bool          `json:"enforceMfa"`
	MFARequired  bool          `json:"mfaRequired"`
	Environments []Environment `json:"environments"`
	Roles        []string      `json:"roles"`
	ViaGroups    []string      `json:"viaGroups"`
	IsMember     bool          `json:"isMember"`
	DeletedAt    *time.Time    `json:"deletedAt"`
	// Admins is who holds the admin role, set only on an instance admin's
	// listing of every project and absent everywhere else.
	Admins    *[]PersonRef `json:"admins,omitempty"`
	CreatedAt time.Time    `json:"createdAt"`
	UpdatedAt time.Time    `json:"updatedAt"`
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
	Name             string                  `json:"name"`
	Slug             string                  `json:"slug,omitempty"`
	Description      string                  `json:"description,omitempty"`
	Environments     []NewEnvironmentRequest `json:"environments,omitempty"`
	EnvironmentsFrom string                  `json:"environmentsFrom,omitempty"`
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
	EnforceMFA  *bool   `json:"enforceMfa,omitempty"`
}

// RestoreProjectRequest brings a deleted project back onto a new slug, for
// when the old one has been taken since.
type RestoreProjectRequest struct {
	Slug string `json:"slug"`
}
