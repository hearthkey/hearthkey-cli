package cmd

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

// resolvedRule is one rule a member has, with where it comes from.
type resolvedRule struct {
	// Source is "role" or "privilege"; Slug names that role or privilege.
	Source string `json:"source"`
	Slug   string `json:"slug"`
	// Via is "direct" or "group:<slug>".
	Via   string     `json:"via"`
	Until *time.Time `json:"until,omitempty"`
	Rule  api.Rule   `json:"rule"`
}

func newAccessListCmd(g *globals, c *contextFlags) *cobra.Command {
	var who principalFlags
	cmd := &cobra.Command{
		Use:     "list (--user USER | --identity IDENTITY | --group GROUP)",
		Aliases: []string{"ls"},
		Short:   "List a member's rules and where each one comes from",
		Long: `Every rule the member has in this project: from the roles they hold,
from the roles a group gives them, and from the additional privileges
granted to them or to their groups. A grant that has run out is left out,
because it grants nothing; "hk members privileges" still shows it.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			client, p, err := g.projectFor(ctx, c)
			if err != nil {
				return err
			}
			resolved, err := who.resolve(ctx, client, p.ref)
			if err != nil {
				return err
			}
			member, err := findMembership(ctx, client, p.ref, resolved)
			if err != nil {
				return err
			}
			rules, err := resolveAccess(ctx, client, p.ref, member)
			if err != nil {
				return err
			}
			if g.json() {
				// The same envelope as every list, though these rules are
				// composed here rather than paged by the server: nothing is
				// ever left over, so there is never a cursor.
				n := len(rules)
				return ui.JSON(cmd.OutOrStdout(), listEnd{plural: "rules", shown: n, total: &n}.envelope(rules))
			}
			rows := make([][]string, 0, len(rules))
			for _, r := range rules {
				rows = append(rows, append([]string{ruleSource(r), viaLabel(r.Via)}, ruleCells(r.Rule)...))
			}
			headers := append([]string{"SOURCE", "VIA"}, ruleHeaders...)
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), ui.Table(headers, rows))
			return nil
		},
	}
	who.bind(cmd.Flags())
	return cmd
}

// ruleSource names what granted a rule, and when it runs out.
func ruleSource(r resolvedRule) string {
	out := sourceLabel(r.Source, r.Slug)
	if r.Until != nil {
		out += " (until " + untilTime(*r.Until) + ")"
	}
	return out
}

// resolveAccess collects every rule a membership resolves to: its own
// roles, the roles its groups give it, and the additional privileges of
// both. A grant that has expired is left out; the server's own resolution
// filters those the same way, so this shows what the member can do now.
func resolveAccess(ctx context.Context, client *api.Client, project string, member api.Membership) ([]resolvedRule, error) {
	roles, err := client.ListRoles(ctx, project, "", api.Page{})
	if err != nil {
		return nil, err
	}
	documents := map[string][]api.Rule{}
	for _, role := range roles.Items {
		rules, err := role.Rules()
		if err != nil {
			return nil, err
		}
		documents[role.Slug] = rules
	}

	var out []resolvedRule
	addRole := func(slug, via string, until *time.Time) {
		for _, rule := range documents[slug] {
			out = append(out, resolvedRule{Source: "role", Slug: slug, Via: via, Until: until, Rule: rule})
		}
	}
	for _, assignment := range member.Roles {
		if assignment.Expired {
			continue
		}
		addRole(assignment.Slug(), "direct", assignment.TemporaryAccessEndTime)
	}
	for _, via := range member.ViaGroups {
		for _, slug := range via.Roles {
			addRole(slug, "group:"+via.Slug, nil)
		}
	}

	sources := []struct {
		membership string
		via        string
	}{{member.ID, "direct"}}
	if len(member.ViaGroups) > 0 {
		groups, err := client.ListMemberships(ctx, project, api.MembershipsFilter{Type: api.PrincipalGroup}, api.Page{})
		if err != nil {
			return nil, err
		}
		for _, via := range member.ViaGroups {
			for _, g := range groups.Items {
				if g.Group != nil && g.Group.Slug == via.Slug {
					sources = append(sources, struct {
						membership string
						via        string
					}{g.ID, "group:" + via.Slug})
				}
			}
		}
	}
	for _, source := range sources {
		privileges, err := client.ListPrivileges(ctx, project, source.membership, api.Page{})
		if err != nil {
			return nil, err
		}
		for _, privilege := range privileges.Items {
			if privilege.Expired {
				continue
			}
			rules, err := privilege.Rules()
			if err != nil {
				return nil, err
			}
			for _, rule := range rules {
				out = append(out, resolvedRule{
					Source: "privilege", Slug: privilege.Slug, Via: source.via,
					Until: privilege.TemporaryAccessEndTime, Rule: rule,
				})
			}
		}
	}
	if out == nil {
		out = []resolvedRule{}
	}
	return out, nil
}
