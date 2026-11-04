package cmd

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newOrgsCmd(g *globals) *cobra.Command {
	var flags listOrgsFlags
	cmd := &cobra.Command{
		Use:     "orgs",
		Aliases: []string{"org", "organizations", "organization"},
		Short:   "Manage organizations (lists yours when run on its own)",
		Long: `An organization owns projects, users, machine identities and groups, and
its admins manage them without being instance admins. Its policy (two-step
verification, session and token lifetimes, external members, hidden
roles) and its guardrails bind everyone acting in it, and an organization
membership can carry project roles that apply in every project it owns.

Organizations are off unless the server runs with
HEARTHKEY_ORGANIZATIONS=true ("hk instance show" says which). While they
are off, those that exist keep working and can be dismantled, but none can
be created or grow.

ORG is a slug or an id everywhere below. Elsewhere, "hk users", "hk
identities", "hk groups", "hk members", "hk roles" and "hk access" take
--org ORG to act on an organization; a user an organization owns acts on
theirs by default.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return flags.run(cmd, g) },
	}
	flags.bind(cmd.Flags())
	cmd.AddCommand(
		newOrgsListCmd(g),
		newOrgsCreateCmd(g),
		newOrgsShowCmd(g),
		newOrgsUpdateCmd(g),
		newOrgsProjectsCmd(g),
		newOrgsLeaveCmd(g),
		newOrgsRmCmd(g),
		newOrgsJoinCmd(g),
		newOrgsRestoreCmd(g),
		newOrgsPurgeCmd(g),
		newOrgsPolicyCmd(g),
		newOrgsGuardrailsCmd(g),
	)
	return cmd
}

func newOrgsListCmd(g *globals) *cobra.Command {
	var flags listOrgsFlags
	cmd := &cobra.Command{
		Use:     "list [--all] [--search TEXT] [--limit N] [--cursor CURSOR]",
		Aliases: []string{"ls"},
		Short:   "List your organizations",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return flags.run(cmd, g) },
	}
	flags.bind(cmd.Flags())
	return cmd
}

// listOrgsFlags are shared by "hk orgs" and "hk orgs list".
type listOrgsFlags struct {
	all    bool
	search searchPageFlags
}

func (f *listOrgsFlags) bind(fs *pflag.FlagSet) {
	fs.BoolVar(&f.all, "all", false, "every organization on the instance, deleted ones included, with its admins (instance admins only)")
	f.search.bind(fs, "only organizations whose name or slug contains TEXT")
}

func (f *listOrgsFlags) run(cmd *cobra.Command, g *globals) error {
	page, err := f.search.page.page()
	if err != nil {
		return err
	}
	client, err := g.client(cmd.Context())
	if err != nil {
		return err
	}
	res, err := client.ListOrganizations(cmd.Context(), api.OrganizationFilter{All: f.all, Search: f.search.search}, page)
	if err != nil {
		return err
	}
	list, end := res.Items, endOf("organizations", res)
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), end.envelope(list))
	}
	st, err := client.Status(cmd.Context())
	if err != nil {
		return err
	}
	headers := []string{"SLUG", "NAME", "YOUR ROLES", "PROJECTS", "USERS", "IDENTITIES", "GROUPS"}
	if f.all {
		headers = append(headers, "ADMINS", "DELETED")
	}
	rows := make([][]string, 0, len(list))
	for _, o := range list {
		row := []string{o.Slug, o.Name, orgRolesCell(o), strconv.Itoa(o.Counts.Projects), strconv.Itoa(o.Counts.Users),
			strconv.Itoa(o.Counts.Identities), strconv.Itoa(o.Counts.Groups)}
		if f.all {
			row = append(row, orgAdmins(o), dateOrDash(o.DeletedAt))
		}
		rows = append(rows, row)
	}
	out := cmd.OutOrStdout()
	_, _ = fmt.Fprintln(out, ui.Table(headers, rows))
	if !st.Features.Organizations {
		_, _ = fmt.Fprintln(cmd.ErrOrStderr(), ui.Fail.Render("Note:")+" organizations are turned off on this instance: any that exist keep working and can be removed, but none can be created or grow until the server runs with HEARTHKEY_ORGANIZATIONS=true.")
	}
	end.hint(cmd, nil)
	return nil
}

// orgRolesCell is the caller's standing in an organization: its roles, and
// the project roles it holds in every project it owns.
func orgRolesCell(o api.Organization) string {
	parts := append([]string{}, o.Roles...)
	if len(o.ProjectRoles) > 0 {
		labels := make([]string, len(o.ProjectRoles))
		for i, r := range o.ProjectRoles {
			labels[i] = roleLabel(r)
		}
		parts = append(parts, "projects: "+strings.Join(labels, ", "))
	}
	if len(parts) == 0 {
		return ui.Dim("(none)")
	}
	return strings.Join(parts, "; ")
}

// orgAdmins is the ADMINS column of an instance admin's listing.
func orgAdmins(o api.Organization) string {
	if o.Admins == nil || len(*o.Admins) == 0 {
		return ui.Dim("-")
	}
	names := make([]string, 0, len(*o.Admins))
	for _, a := range *o.Admins {
		names = append(names, a.Email)
	}
	return strings.Join(names, ", ")
}

// dateOrDash is a date column, or a dimmed dash when there is none.
func dateOrDash(t *time.Time) string {
	if t == nil {
		return ui.Dim("-")
	}
	return t.Local().Format("2006-01-02")
}

// orgHint adds the way forward to the organization routes' refusals.
func orgHint(err error, org string) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) {
		return err
	}
	switch apiErr.Code {
	case api.ErrOrganizationNotEmpty:
		var parts []string
		for _, kind := range []string{"projects", "users", "identities", "groups"} {
			if n, ok := apiErr.Params[kind].(float64); ok && n > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", int(n), kind))
			}
		}
		lead := "It still owns things"
		if len(parts) > 0 {
			lead = "It still owns " + strings.Join(parts, ", ")
		}
		return withHint(err, lead+": move projects out (hk projects update --no-org) and transfer or remove its principals first")
	case api.ErrPrincipalOutOfScope:
		return withHint(err, "A user the organization owns cannot leave it; an instance admin moves them out with `hk users transfer USER --no-org`")
	case "membership_not_found":
		return withHint(err, "You hold no membership of your own there (a group's does not count); `hk orgs list` shows where you do")
	case "last_admin":
		return withHint(err, "Somebody else must hold its admin role first: `hk members add --org "+ui.Clean(org)+" --user USER --role admin`")
	}
	return err
}
