package cmd

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

// hideableRoles are the built-in project roles an organization can stop
// offering; admin is not one of them.
var hideableRoles = []string{roleMember, roleViewer, roleNoAccess}

func newOrgsPolicySetCmd(g *globals) *cobra.Command {
	var requireMfa, idle, maxAge, tokenTTL string
	var external bool
	var hide, unhide []string
	cmd := &cobra.Command{
		Use: "set ORG [--require-mfa off|admins|everyone] [--session-idle DURATION|default] [--session-max DURATION|default] " +
			"[--identity-token-ttl DURATION|default] [--external-members[=false]] [--hide-role SLUG]... [--unhide-role SLUG]...",
		Short: "Change an organization's policy",
		Long: `Changes only what is given. A DURATION is 30m, 8h, 7d, 2w or the like,
at most the instance's own limit ("hk orgs policy show" prints them);
default goes back to the instance's value. --hide-role and --unhide-role
change the set of built-in project roles its projects do not offer
(member, also given as developer, viewer and no-access; never admin).
Turning --require-mfa on is refused from a session it would lock out.`,
		Example: `  hk orgs policy set acme --require-mfa everyone --session-max 7d
  hk orgs policy set acme --external-members=false --hide-role viewer`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			fs := cmd.Flags()
			var req api.UpdatePolicyRequest
			if fs.Changed("require-mfa") {
				if err := oneOf("--require-mfa", requireMfa, []string{string(api.MFAOff), string(api.MFAAdmins), string(api.MFAEveryone)}); err != nil {
					return err
				}
				level := api.MFAPolicy(requireMfa)
				req.RequireMFA = &level
			}
			for _, d := range []struct {
				flag, raw string
				field     ***int
			}{
				{"--session-idle", idle, &req.SessionIdleTimeout},
				{"--session-max", maxAge, &req.SessionMaxLifetime},
				{"--identity-token-ttl", tokenTTL, &req.IdentityTokenTTL},
			} {
				if !fs.Changed(strings.TrimPrefix(d.flag, "--")) {
					continue
				}
				seconds, err := parseDuration(d.flag, d.raw)
				if err != nil {
					return err
				}
				if seconds != nil && *seconds < minPolicySeconds {
					return fmt.Errorf("%s %q: an organization's limits are at least %s", d.flag, d.raw, formatSeconds(minPolicySeconds))
				}
				// A pointer to nil is "default", sent as JSON null.
				*d.field = &seconds
			}
			if fs.Changed("external-members") {
				req.AllowExternalMembers = &external
			}
			hide, unhide, err := hiddenRoleChanges(hide, unhide)
			if err != nil {
				return err
			}
			if req == (api.UpdatePolicyRequest{}) && len(hide) == 0 && len(unhide) == 0 {
				return errors.New("nothing to change: pass --require-mfa, --session-idle, --session-max, --identity-token-ttl, --external-members, --hide-role or --unhide-role")
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			if len(hide) > 0 || len(unhide) > 0 {
				// The policy takes the whole set, so the change is made to
				// the one there now.
				current, err := client.GetPolicy(cmd.Context(), args[0])
				if err != nil {
					return err
				}
				set := slices.DeleteFunc(slices.Clone(current.HiddenRoles), func(r string) bool { return slices.Contains(unhide, r) })
				for _, r := range hide {
					if !slices.Contains(set, r) {
						set = append(set, r)
					}
				}
				if set == nil {
					set = []string{}
				}
				req.HiddenRoles = &set
			}
			p, err := client.UpdatePolicy(cmd.Context(), args[0], req)
			if err != nil {
				return policyHint(err, args[0], req.RequireMFA != nil)
			}
			if !g.json() {
				ui.Successf(cmd.OutOrStdout(), "updated the policy of %s", args[0])
			}
			return printPolicy(cmd, g, p)
		},
	}
	fs := cmd.Flags()
	fs.StringVar(&requireMfa, "require-mfa", "", "who must sign in with a second step to act here: off, admins or everyone")
	fs.StringVar(&idle, "session-idle", "", "idle timeout of its own users' sessions (DURATION, or default)")
	fs.StringVar(&maxAge, "session-max", "", "how old a session may be when acting here (DURATION, or default)")
	fs.StringVar(&tokenTTL, "identity-token-ttl", "", "how old an identity token may be when acting here (DURATION, or default)")
	fs.BoolVar(&external, "external-members", false, "allow principals from outside the organization to be added (--external-members=false to refuse new ones; nobody is removed)")
	fs.StringSliceVar(&hide, "hide-role", nil, "stop offering this built-in project role in its projects (repeatable)")
	fs.StringSliceVar(&unhide, "unhide-role", nil, "offer this built-in project role again (repeatable)")
	return cmd
}

// hiddenRoleChanges reads --hide-role and --unhide-role as role slugs,
// developer meaning member, and refuses what no policy can hide.
func hiddenRoleChanges(hide, unhide []string) (h, u []string, err error) {
	read := func(flag string, names []string) ([]string, error) {
		var out []string
		for _, name := range names {
			slug := roleSlug(strings.TrimSpace(name))
			if slug == roleAdmin {
				return nil, errors.New("admin cannot be hidden: every project needs it")
			}
			if !slices.Contains(hideableRoles, slug) {
				return nil, fmt.Errorf("%s %q: choose member (or developer), viewer or no-access", flag, name)
			}
			out = append(out, slug)
		}
		return out, nil
	}
	if h, err = read("--hide-role", hide); err != nil {
		return nil, nil, err
	}
	if u, err = read("--unhide-role", unhide); err != nil {
		return nil, nil, err
	}
	for _, r := range h {
		if slices.Contains(u, r) {
			return nil, nil, fmt.Errorf("%s is both hidden and unhidden; give one", roleLabel(r))
		}
	}
	return h, u, nil
}

// minPolicySeconds is the shortest session or token limit an organization
// may set; the server refuses anything shorter.
const minPolicySeconds = 300

// policyHint words the policy's refusals: a duration past the instance's
// limit says what the limit is, and turning on the two-step requirement
// from a session it would refuse says how to get a session it accepts.
func policyHint(err error, org string, settingMFA bool) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) {
		return err
	}
	switch {
	case apiErr.Code == api.ErrMFARequiredByOrganization && settingMFA:
		return withHint(err,
			"Turning that on from this session would lock you out of "+ui.Clean(org)+": it signed in without a second step.",
			"Set one up with `hk account mfa totp enable` if you have none, sign in again with it (`hk login`), then run this again")
	case apiErr.Code != api.ErrPolicyExceedsInst:
		return err
	}
	limit, ok := apiErr.Params["max"].(float64)
	if !ok {
		return err
	}
	setting, _ := apiErr.Params["setting"].(string)
	return withHint(err, fmt.Sprintf("The instance allows at most %s for %s; an organization can only shorten it", formatSeconds(int(limit)), ui.Clean(setting)))
}
