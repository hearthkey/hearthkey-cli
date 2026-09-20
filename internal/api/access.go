package api

import (
	"context"
	"net/http"
)

// PermissionCheck asks whether one principal may do one thing. Environment,
// SecretPath and SecretName are the resource, for a subject that has one.
type PermissionCheck struct {
	Subject     Principal `json:"subject"`
	On          string    `json:"on"`
	Action      string    `json:"action"`
	Environment string    `json:"environment,omitempty"`
	SecretPath  string    `json:"secretPath,omitempty"`
	SecretName  string    `json:"secretName,omitempty"`
}

// MatchedRule is one rule that decided a check, and where it came from.
type MatchedRule struct {
	// Effect is "allow" or "forbid".
	Effect string `json:"effect"`
	// Source is "role" or "privilege"; Slug names that role or privilege.
	Source string `json:"source"`
	Slug   string `json:"slug"`
	// Via is "direct" or "group:<slug>".
	Via       string `json:"via"`
	RuleIndex int    `json:"ruleIndex"`
	Rule      Rule   `json:"rule"`
}

// PermissionCheckResult is the answer: allowed or not, why, and the rules
// that decided it.
type PermissionCheckResult struct {
	Allowed bool `json:"allowed"`
	// Reason is "allowed", "forbidden" or "no_rule".
	Reason  string        `json:"reason"`
	Matched []MatchedRule `json:"matched"`
}

// CheckPermission asks the server whether a principal may act on a resource.
func (c *Client) CheckPermission(ctx context.Context, project string, req PermissionCheck) (PermissionCheckResult, error) {
	var res PermissionCheckResult
	err := c.do(ctx, http.MethodPost, projectRoute(project, "/permissions:check"), req, &res)
	return res, err
}
