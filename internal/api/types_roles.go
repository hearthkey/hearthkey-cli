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
