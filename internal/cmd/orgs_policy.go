package cmd

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newOrgsPolicyCmd(g *globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "policy",
		Short: "An organization's policy, which binds everyone acting in it",
		Long: `The policy applies to everyone acting on the organization or its
projects, whether the organization owns them, they are external members, or
they arrive through a membership of one project:

  require-mfa         off, admins (holders of its admin role) or everyone:
                      a session without a second step is refused there
  session-idle        how long an idle session of a user it owns lasts
  session-max         how old any session may be when acting in it
  identity-token-ttl  how long an identity token may be, the same way
  external-members    whether principals from outside it may be added
  hidden roles        built-in project roles its projects do not offer

The three durations only ever shorten the instance's own limits, which
"show" prints; "default" goes back to them.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(newOrgsPolicyShowCmd(g), newOrgsPolicySetCmd(g))
	return cmd
}

func newOrgsPolicyShowCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "show ORG",
		Short: "Show an organization's policy and the instance's limits",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			p, err := client.GetPolicy(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			return printPolicy(cmd, g, p)
		},
	}
}

func printPolicy(cmd *cobra.Command, g *globals, p api.OrganizationPolicy) error {
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), p)
	}
	external := "allowed"
	if !p.AllowExternalMembers {
		external = "not allowed"
	}
	external += fmt.Sprintf(" (%d external memberships now)", p.ExternalMemberCount)
	hidden := ui.Dim("none")
	if len(p.HiddenRoles) > 0 {
		labels := make([]string, len(p.HiddenRoles))
		for i, r := range p.HiddenRoles {
			labels[i] = roleLabel(r)
		}
		hidden = strings.Join(labels, ", ")
	}
	limits := p.InstanceLimits
	_, _ = fmt.Fprint(cmd.OutOrStdout(), ui.KeyValues([][2]string{
		{"require-mfa", string(p.RequireMFA)},
		{"session-idle", policyDuration(p.SessionIdleTimeout, limits.SessionIdleTimeout)},
		{"session-max", policyDuration(p.SessionMaxLifetime, limits.SessionMaxLifetime)},
		{"identity-token-ttl", policyDuration(p.IdentityTokenTTL, limits.IdentityTokenTTL)},
		{"external-members", external},
		{"hidden roles", hidden},
		{"updated", p.UpdatedAt.Local().Format("2006-01-02 15:04")},
	}))
	return nil
}

// policyDuration is one of the policy's durations: its own value, or the
// instance's when it has none, said as such.
func policyDuration(seconds *int, instance int) string {
	if seconds == nil {
		return ui.Dim("default (the instance's " + formatSeconds(instance) + ")")
	}
	return formatSeconds(*seconds) + ui.Dim(" (the instance allows "+formatSeconds(instance)+")")
}

// formatSeconds writes a whole number of seconds in the largest unit that
// divides it, the same grammar parseDuration reads.
func formatSeconds(s int) string {
	for _, u := range []struct {
		unit string
		size int
	}{{"d", 86400}, {"h", 3600}, {"m", 60}} {
		if s >= u.size && s%u.size == 0 {
			return strconv.Itoa(s/u.size) + u.unit
		}
	}
	return strconv.Itoa(s) + "s"
}

// dayDuration is a count of days or weeks, which time.ParseDuration does
// not read.
var dayDuration = regexp.MustCompile(`^([0-9]+)([dw])$`)

// parseDuration reads a policy duration from the command line: "default"
// (nil, the instance's value) or a duration such as 30m, 8h, 7d, 2w or
// 1h30m, as whole seconds.
func parseDuration(flag, raw string) (*int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "default" {
		return nil, nil
	}
	var d time.Duration
	if m := dayDuration.FindStringSubmatch(raw); m != nil {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			return nil, fmt.Errorf("%s %q: too long", flag, raw)
		}
		d = time.Duration(n) * 24 * time.Hour
		if m[2] == "w" {
			d *= 7
		}
	} else {
		var err error
		if d, err = time.ParseDuration(raw); err != nil {
			return nil, fmt.Errorf("%s takes a duration such as 30m, 8h or 7d, or default for the instance's, not %q", flag, raw)
		}
	}
	if d <= 0 || d%time.Second != 0 {
		return nil, fmt.Errorf("%s %q: give a positive whole number of seconds or more", flag, raw)
	}
	seconds := int(d / time.Second)
	return &seconds, nil
}
