package cmd

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

// resolvedRule is one rule a member has, with where it comes from.
type resolvedRule struct {
	// Source is "role", "privilege" or "guardrail"; Slug names that role,
	// privilege or guardrail.
	Source string `json:"source"`
	Slug   string `json:"slug"`
	// Via is "direct", "group:<slug>", "organization:<slug>",
	// "organization:<slug> group:<slug>" or "guardrail:<org>/<slug>", as the
	// server's explainer spells it.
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
from the roles a group gives them, from the additional privileges granted
to them or to their groups, from what the project's organization gives
them or their groups in every project it owns, and the organization's
guardrails, which forbid whatever their rules allow. A grant that has run
out is left out, because it grants nothing; "hk members privileges" still
shows it.

With --org, the rules the member has on the organization itself: its
organization roles and its organization permissions.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			client, p, err := g.projectFor(ctx, c)
			if err != nil {
				return err
			}
			resolved, err := who.resolve(ctx, client, p.in())
			if err != nil {
				return err
			}
			a := accessResolver{client: client, in: p.in(), who: resolved}
			rules, err := a.resolve(ctx)
			if err != nil {
				return err
			}
			for _, w := range a.unread {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), ui.Fail.Render("Warning:")+" "+ui.Clean(w)+"; `hk access check` asks the server, which applies them")
			}
			if g.json() {
				// The same envelope as every list, though these rules are
				// composed here rather than paged by the server: nothing is
				// ever left over, so there is never a cursor.
				return ui.JSON(cmd.OutOrStdout(), wholeList("rules", len(rules)).envelope(rules))
			}
			rows := make([][]string, 0, len(rules))
			for _, r := range rules {
				rows = append(rows, append([]string{ruleSource(r, p.org), viaLabel(r.Via)}, ruleCells(r.Rule)...))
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
func ruleSource(r resolvedRule, org bool) string {
	out := sourceLabel(r.Source, r.Slug, org)
	if r.Until != nil {
		out += " (until " + untilTime(*r.Until) + ")"
	}
	return out
}

// accessResolver collects every rule one principal has in a project or an
// organization. A grant that has expired is left out; the server's own
// resolution filters those the same way, so this shows what the member can
// do now.
type accessResolver struct {
	client *api.Client
	in     api.Container
	who    principal
	// documents are the role documents by slug: the container's own roles,
	// which on a project include its organization's custom roles.
	documents map[string][]api.Rule
	out       []resolvedRule
	// unread says what the caller may not read at the organization (its
	// privileges or guardrails), so the list is incomplete.
	unread []string
}

func (a *accessResolver) resolve(ctx context.Context) ([]resolvedRule, error) {
	roles, err := a.client.ListRoles(ctx, a.in, "", api.Page{})
	if err != nil {
		return nil, err
	}
	a.documents = map[string][]api.Rule{}
	for _, role := range roles.Items {
		rules, err := role.Rules()
		if err != nil {
			return nil, err
		}
		a.documents[role.Slug] = rules
	}

	list, err := a.client.ListMemberships(ctx, a.in, api.MembershipFilter{Type: a.who.Type}, api.Page{})
	if err != nil {
		return nil, err
	}
	var own []api.Membership
	for _, m := range list.Items {
		if m.Subject.ID == a.who.ID {
			own = append(own, m)
		}
	}
	if len(own) == 0 {
		// findMembership words the refusal, inherited rows and all.
		_, err := findMembership(ctx, a.client, a.in, a.who)
		return nil, err
	}

	var groups []api.Membership
	// A member's direct and inherited rows can both name one group; its
	// rules are listed once.
	seen := map[string]bool{}
	for _, m := range own {
		via := "direct"
		if m.Inherited && m.Organization != nil {
			via = "organization:" + m.Organization.Slug
		}
		for _, assignment := range m.Roles {
			if !assignment.Expired {
				a.addRole(assignment.Slug(), via, assignment.TemporaryAccessEndTime)
			}
		}
		if err := a.addPrivileges(ctx, m, via); err != nil {
			return nil, err
		}
		for _, vg := range m.ViaGroups {
			via := "group:" + vg.Slug
			if vg.Organization != nil {
				via = "organization:" + vg.Organization.Slug + " " + via
			}
			if seen[via] {
				continue
			}
			seen[via] = true
			for _, slug := range vg.Roles {
				a.addRole(slug, via, nil)
			}
			if groups == nil {
				res, err := a.client.ListMemberships(ctx, a.in, api.MembershipFilter{Type: api.PrincipalGroup}, api.Page{})
				if err != nil {
					return nil, err
				}
				groups = res.Items
			}
			for _, gm := range groups {
				if gm.Group != nil && gm.Group.Slug == vg.Slug && gm.Inherited == (vg.Organization != nil) {
					if err := a.addPrivileges(ctx, gm, via); err != nil {
						return nil, err
					}
				}
			}
		}
	}
	if !a.in.IsOrganization() && a.who.Type != api.PrincipalGroup {
		if err := a.addGuardrails(ctx); err != nil {
			return nil, err
		}
	}
	if a.out == nil {
		a.out = []resolvedRule{}
	}
	return a.out, nil
}

func (a *accessResolver) addRole(slug, via string, until *time.Time) {
	for _, rule := range a.documents[slug] {
		a.out = append(a.out, resolvedRule{Source: "role", Slug: slug, Via: via, Until: until, Rule: rule})
	}
}

// addPrivileges adds one membership's live additional privileges. An
// inherited row is the organization's membership, so its privileges are
// read there, keeping the ones that apply in its projects; on an
// organization, only the ones that apply to it.
func (a *accessResolver) addPrivileges(ctx context.Context, m api.Membership, via string) error {
	in, want := a.in, api.TargetScope
	if m.Inherited && m.Organization != nil {
		in, want = api.InOrganization(m.Organization.Slug), api.TargetProjects
	}
	privileges, err := a.client.ListPrivileges(ctx, in, m.ID, api.Page{})
	if in != a.in && unreadable(err) {
		a.unread = append(a.unread, "cannot read the privileges "+m.Organization.Slug+" grants in its projects")
		return nil
	}
	if err != nil {
		return err
	}
	for _, privilege := range privileges.Items {
		target := privilege.Target
		if target == "" {
			target = api.TargetScope
		}
		if privilege.Expired || target != want {
			continue
		}
		rules, err := privilege.Rules()
		if err != nil {
			return err
		}
		for _, rule := range rules {
			a.out = append(a.out, resolvedRule{
				Source: "privilege", Slug: privilege.Slug, Via: via,
				Until: privilege.TemporaryAccessEndTime, Rule: rule,
			})
		}
	}
	return nil
}

// addGuardrails adds the project's organization's guardrails that bind
// this kind of principal. They are forbid rules, so they only ever take
// away what the rest allow.
func (a *accessResolver) addGuardrails(ctx context.Context) error {
	project, err := a.client.GetProject(ctx, a.in.Ref())
	if err != nil {
		return err
	}
	if project.Organization == nil {
		return nil
	}
	org := project.Organization.Slug
	guardrails, err := a.client.ListGuardrails(ctx, org, "", api.Page{})
	if unreadable(err) {
		a.unread = append(a.unread, "cannot read "+org+"'s guardrails, which forbid on top of these rules")
		return nil
	}
	if err != nil {
		return err
	}
	for _, gr := range guardrails.Items {
		switch gr.AppliesTo {
		case api.GuardrailAll:
		case api.GuardrailUsers:
			if a.who.Type != api.PrincipalUser {
				continue
			}
		case api.GuardrailIdentities:
			if a.who.Type != api.PrincipalIdentity {
				continue
			}
		default:
			continue
		}
		rules, err := gr.Rules()
		if err != nil {
			return err
		}
		for _, rule := range rules {
			a.out = append(a.out, resolvedRule{Source: "guardrail", Slug: gr.Slug, Via: "guardrail:" + org + "/" + gr.Slug, Rule: rule})
		}
	}
	return nil
}

// unreadable is a refusal to read something at an organization: the
// caller may see the project without holding the organization's read.
func unreadable(err error) bool {
	var apiErr *api.Error
	return errors.As(err, &apiErr) && (apiErr.Status == http.StatusForbidden || apiErr.Status == http.StatusNotFound)
}
