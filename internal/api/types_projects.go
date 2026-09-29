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
// the caller's own access to it.
type Project struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Slug         string        `json:"slug"`
	Description  string        `json:"description"`
	EnforceMfa   bool          `json:"enforceMfa"`
	Environments []Environment `json:"environments"`
	Roles        []string      `json:"roles"`
	ViaGroups    []string      `json:"viaGroups"`
	IsMember     bool          `json:"isMember"`
	DeletedAt    *time.Time    `json:"deletedAt"`
	CreatedAt    time.Time     `json:"createdAt"`
	UpdatedAt    time.Time     `json:"updatedAt"`
}

// ProjectsFilter narrows GET /projects. All widens it to every project on
// the instance, deleted ones included, where a project the caller does not
// belong to comes back with no roles; Search matches a name or slug.
type ProjectsFilter struct {
	All    bool
	Search string
}

// EnvironmentPatch is an environment update: a nil field leaves it alone.
// RewriteRules only has an effect alongside Slug.
type EnvironmentPatch struct {
	Name         *string
	Slug         *string
	Position     *int
	RewriteRules bool
}

func (p EnvironmentPatch) body() map[string]any {
	body := map[string]any{}
	if p.Name != nil {
		body["name"] = *p.Name
	}
	if p.Slug != nil {
		body["slug"] = *p.Slug
		if p.RewriteRules {
			body["rewriteRules"] = true
		}
	}
	if p.Position != nil {
		body["position"] = *p.Position
	}
	return body
}

// ProjectCreate is what POST /projects accepts. Slug is optional: the server
// derives it from Name when it is empty. Environments and EnvironmentsFrom
// are mutually exclusive; with neither, the server's own defaults apply.
type ProjectCreate struct {
	Name             string
	Slug             string
	Description      string
	Environments     []EnvironmentCreate
	EnvironmentsFrom string
}

// EnvironmentCreate is one environment named in a ProjectCreate.
type EnvironmentCreate struct {
	Name string
	Slug string
}

func (r ProjectCreate) body() map[string]any {
	body := map[string]any{"name": r.Name}
	if r.Slug != "" {
		body["slug"] = r.Slug
	}
	if r.Description != "" {
		body["description"] = r.Description
	}
	switch {
	case r.EnvironmentsFrom != "":
		body["environmentsFrom"] = r.EnvironmentsFrom
	case r.Environments != nil:
		envs := make([]map[string]string, 0, len(r.Environments))
		for _, e := range r.Environments {
			envs = append(envs, map[string]string{"name": e.Name, "slug": e.Slug})
		}
		body["environments"] = envs
	}
	return body
}

// ProjectPatch is a project update: a nil field leaves it alone.
type ProjectPatch struct {
	Name        *string
	Slug        *string
	Description *string
	EnforceMfa  *bool
}

func (p ProjectPatch) body() map[string]any {
	body := map[string]any{}
	if p.Name != nil {
		body["name"] = *p.Name
	}
	if p.Slug != nil {
		body["slug"] = *p.Slug
	}
	if p.Description != nil {
		body["description"] = *p.Description
	}
	if p.EnforceMfa != nil {
		body["enforceMfa"] = *p.EnforceMfa
	}
	return body
}
