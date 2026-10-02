package api

// PermissionCheckRequest asks whether one principal may do one thing.
// Environment, SecretPath and SecretName are the resource, for a subject
// that has one.
type PermissionCheckRequest struct {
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
	// Source is "role", "privilege" or "guardrail"; Slug names that role,
	// privilege or guardrail.
	Source string `json:"source"`
	Slug   string `json:"slug"`
	// Via is "direct", "group:<slug>", "organization:<slug>",
	// "organization:<slug> group:<slug>" or, for a guardrail,
	// "guardrail:<organization>/<slug>".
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
