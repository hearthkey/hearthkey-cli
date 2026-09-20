package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// projectRoute builds a route under one project, with the project escaped so
// a slug or id can never reach another route.
func projectRoute(project, suffix string) string {
	return "/api/v1/projects/" + url.PathEscape(project) + suffix
}

// Rule is one rule of a permissions document: on Subject these Actions are
// allowed, or forbidden when Inverted, wherever Conditions hold. A condition
// value is either a bare value or an operator object ($eq, $neq, $in,
// $glob), so it stays as decoded JSON.
type Rule struct {
	Subject    string         `json:"subject"`
	Action     []string       `json:"action"`
	Inverted   bool           `json:"inverted,omitempty"`
	Conditions map[string]any `json:"conditions,omitempty"`
}

// Role is a project role, built-in or custom. Permissions stays as the raw
// document, so a rule the CLI does not understand round-trips unchanged
// through show, --from and --file.
type Role struct {
	// ID is null for a built-in role.
	ID            string          `json:"id"`
	Slug          string          `json:"slug"`
	Name          string          `json:"name"`
	Description   string          `json:"description"`
	BuiltIn       bool            `json:"builtIn"`
	Permissions   json.RawMessage `json:"permissions"`
	AssignedCount int             `json:"assignedCount"`
	Hidden        bool            `json:"hidden"`
	// HiddenBy is "instance", "project" or empty; built-in roles only.
	HiddenBy  string    `json:"hiddenBy"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Rules decodes the permissions document for display.
func (r Role) Rules() ([]Rule, error) { return DecodeRules(r.Permissions) }

// DecodeRules reads a permissions document as a rule list.
func DecodeRules(doc json.RawMessage) ([]Rule, error) {
	if len(doc) == 0 {
		return nil, nil
	}
	var rules []Rule
	if err := json.Unmarshal(doc, &rules); err != nil {
		return nil, fmt.Errorf("the permissions document is not a list of rules: %w", err)
	}
	return rules, nil
}

// Error codes the role and membership commands know a next step for.
const (
	ErrPermissionsInvalid = "permissions_invalid"
	ErrRoleHidden         = "role_hidden"
	ErrRoleInUse          = "role_in_use"
)

// RoleRequest creates or updates a role. A nil field is left alone by an
// update and left to the server's default by a create.
type RoleRequest struct {
	Slug        string
	Name        *string
	Description *string
	Permissions json.RawMessage
}

func (r RoleRequest) body() map[string]any {
	body := map[string]any{}
	if r.Slug != "" {
		body["slug"] = r.Slug
	}
	if r.Name != nil {
		body["name"] = *r.Name
	}
	if r.Description != nil {
		body["description"] = *r.Description
	}
	if r.Permissions != nil {
		body["permissions"] = r.Permissions
	}
	return body
}

// ListRoles returns a project's roles, the built-ins first, following the
// cursor until the server has no more pages.
func (c *Client) ListRoles(ctx context.Context, project string) ([]Role, error) {
	return pages(func(cursor string) ([]Role, string, error) {
		var page struct {
			Roles      []Role `json:"roles"`
			NextCursor string `json:"nextCursor"`
		}
		err := c.do(ctx, http.MethodGet, projectRoute(project, "/roles?"+listQuery(cursor).Encode()), nil, &page)
		return page.Roles, page.NextCursor, err
	})
}

// CreateRole creates a custom role.
func (c *Client) CreateRole(ctx context.Context, project string, req RoleRequest) (Role, error) {
	var role Role
	err := c.do(ctx, http.MethodPost, projectRoute(project, "/roles"), req.body(), &role)
	return role, err
}

// UpdateRole changes a custom role's name, slug, description or rules.
func (c *Client) UpdateRole(ctx context.Context, project, slug string, req RoleRequest) (Role, error) {
	var role Role
	err := c.do(ctx, http.MethodPatch, projectRoute(project, "/roles/"+url.PathEscape(slug)), req.body(), &role)
	return role, err
}

// SetRoleHidden hides or shows a built-in role in one project.
func (c *Client) SetRoleHidden(ctx context.Context, project, slug string, hidden bool) (Role, error) {
	var role Role
	err := c.do(ctx, http.MethodPatch, projectRoute(project, "/roles/"+url.PathEscape(slug)), map[string]any{"hidden": hidden}, &role)
	return role, err
}

// DeleteRole removes a custom role that nothing holds.
func (c *Client) DeleteRole(ctx context.Context, project, slug string) error {
	return c.do(ctx, http.MethodDelete, projectRoute(project, "/roles/"+url.PathEscape(slug)), nil, nil)
}
