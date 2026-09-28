package cmd

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/hearthkey/hearthkey-cli/internal/api"
)

// The condition keys a rule can carry, in the order they are shown.
const (
	condEnvironment = "environment"
	condPath        = "secretPath"
	condName        = "secretName"
)

// conditionDimensions are the conditions each subject understands (D09).
// They decide whether an empty cell means "anything" or "not a question you
// can ask of this subject". A folder is the project's, in no environment,
// so a secret-folders rule takes a path alone.
var conditionDimensions = map[string][]string{
	"secrets":        {condEnvironment, condPath, condName},
	"secret-folders": {condPath},
}

// ruleHeaders are the columns a rule fills, after whatever names it.
var ruleHeaders = []string{"EFFECT", "SUBJECT", "ACTIONS", "ENVIRONMENT", "PATH", "NAME"}

// ruleCells renders one rule as the cells under ruleHeaders.
func ruleCells(r api.Rule) []string {
	return []string{
		ruleEffect(r), r.Subject, strings.Join(r.Action, " "),
		conditionCell(r, condEnvironment), conditionCell(r, condPath), conditionCell(r, condName),
	}
}

// ruleEffect is what the rule does when it matches.
func ruleEffect(r api.Rule) string {
	if r.Inverted {
		return "forbid"
	}
	return "allow"
}

// conditionCell is one condition of a rule: its value, "*" where the subject
// understands the condition and the rule does not narrow it, and nothing
// where the subject has no such condition.
func conditionCell(r api.Rule, key string) string {
	if v, ok := r.Conditions[key]; ok {
		return conditionValue(v)
	}
	if slices.Contains(conditionDimensions[r.Subject], key) {
		return "*"
	}
	return ""
}

// conditionValue renders a condition: a bare value is itself, an operator
// object is its operand, and anything unknown is shown as the JSON it is,
// so a document the CLI does not understand is still readable.
func conditionValue(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []any:
		parts := make([]string, 0, len(t))
		for _, item := range t {
			parts = append(parts, conditionValue(item))
		}
		return strings.Join(parts, ", ")
	case map[string]any:
		for _, op := range []string{"$eq", "$glob", "$in"} {
			if operand, ok := t[op]; ok {
				return conditionValue(operand)
			}
		}
		if operand, ok := t["$neq"]; ok {
			return "not " + conditionValue(operand)
		}
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(raw)
}

// ruleLine renders a rule on one line, the way "hk members grant" echoes
// what it granted. Conditions the table has no column for are kept, so
// nothing a rule says is dropped.
func ruleLine(r api.Rule) string {
	parts := []string{ruleEffect(r), r.Subject, strings.Join(r.Action, " ")}
	for _, c := range conditionsInOrder(r) {
		parts = append(parts, conditionLabel(c.key)+" "+conditionValue(c.value))
	}
	return strings.Join(parts, "  ")
}

// rulePermission renders a rule without its effect, as a sentence: what it
// covers and where.
func rulePermission(r api.Rule) string {
	out := r.Subject + ": " + strings.Join(r.Action, " ")
	var where []string
	for _, c := range conditionsInOrder(r) {
		where = append(where, conditionPhrase(c.key, c.value))
	}
	if len(where) > 0 {
		out += " where " + strings.Join(where, " and ")
	}
	return out
}

// condition is one condition of a rule, with its key kept for the label.
type condition struct {
	key   string
	value any
}

// conditionsInOrder lists a rule's conditions, the three the tables know
// first and anything else after, in a stable order.
func conditionsInOrder(r api.Rule) []condition {
	var out []condition
	known := []string{condEnvironment, condPath, condName}
	for _, key := range known {
		if v, ok := r.Conditions[key]; ok {
			out = append(out, condition{key, v})
		}
	}
	rest := make([]string, 0, len(r.Conditions))
	for key := range r.Conditions {
		if !slices.Contains(known, key) {
			rest = append(rest, key)
		}
	}
	slices.Sort(rest)
	for _, key := range rest {
		out = append(out, condition{key, r.Conditions[key]})
	}
	return out
}

// conditionLabel is the short word a line uses for a condition.
func conditionLabel(key string) string {
	switch key {
	case condEnvironment:
		return "env"
	case condPath:
		return "path"
	case condName:
		return "name"
	}
	return key
}

// conditionPhrase reads a condition as words: "name matches *_ROOT_*".
func conditionPhrase(key string, v any) string {
	label := conditionLabel(key)
	if key == condEnvironment {
		label = condEnvironment
	}
	if m, ok := v.(map[string]any); ok {
		switch {
		case m["$glob"] != nil:
			return label + " matches " + conditionValue(m["$glob"])
		case m["$in"] != nil:
			return label + " in " + conditionValue(m["$in"])
		case m["$neq"] != nil:
			return label + " is not " + conditionValue(m["$neq"])
		}
	}
	if s, ok := v.(string); ok && strings.Contains(s, "*") {
		return label + " matches " + s
	}
	return label + " " + conditionValue(v)
}
