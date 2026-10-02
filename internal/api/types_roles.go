package api

import (
	"encoding/json"
	"fmt"
	"time"
)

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

// Role is a project or organization role, built-in or custom. Permissions
// stays as the raw document, so a rule the CLI does not understand
// round-trips unchanged through show, --from and --file. On a project's
// list, a custom role its organization defines has Scope "organization"
// and is read-only there; on an organization's list, the built-in
// organization roles have Scope "organization" and its custom roles, which
// are project roles every owned project can use, "project".
type Role struct {
	// ID is null for a built-in role.
	ID            *string         `json:"id"`
	Slug          string          `json:"slug"`
	Name          string          `json:"name"`
	Description   string          `json:"description"`
	BuiltIn       bool            `json:"builtIn"`
	Permissions   json.RawMessage `json:"permissions"`
	AssignedCount int             `json:"assignedCount"`
	Hidden        bool            `json:"hidden"`
	// HiddenBy is "instance", "organization", "project" or null; built-in
	// roles only. The two times are null for a built-in role too.
	HiddenBy     *string          `json:"hiddenBy"`
	Scope        MembershipScope  `json:"scope"`
	Organization *OrganizationRef `json:"organization"`
	CreatedAt    *time.Time       `json:"createdAt"`
	UpdatedAt    *time.Time       `json:"updatedAt"`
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

// RoleRequest creates or updates a role. A nil field is left alone by an
// update and left to the server's default by a create. Hidden is the one
// field a built-in role accepts, and the one a custom role does not.
type RoleRequest struct {
	Slug        string          `json:"slug,omitempty"`
	Name        *string         `json:"name,omitempty"`
	Description *string         `json:"description,omitempty"`
	Permissions json.RawMessage `json:"permissions,omitempty"`
	Hidden      *bool           `json:"hidden,omitempty"`
}
