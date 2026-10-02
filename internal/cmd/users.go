package cmd

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newUsersCmd(g *globals) *cobra.Command {
	var flags listUsersFlags
	cmd := &cobra.Command{
		Use:     "users",
		Aliases: []string{"user"},
		Short:   "Manage users (lists them when run on its own)",
		Long: `USER is an email or id everywhere below. An instance admin invites
someone by email; the account starts "invited" until they accept the link.

With --org ORG these commands act on an organization's people instead: the
users it owns, which its admins manage, and its external members, whose
accounts stay the instance's. A user an organization owns acts on that
organization by default. "transfer" moves a user between the instance and
an organization (instance admins only).`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return flags.run(cmd, g) },
	}
	bindPrincipalOrg(cmd.PersistentFlags())
	flags.bind(cmd.Flags())
	cmd.AddCommand(
		newUsersListCmd(g),
		newUsersShowCmd(g),
		newUsersInviteCmd(g),
		newUsersResendInviteCmd(g),
		newUsersUpdateCmd(g),
		newUsersDisableCmd(g),
		newUsersEnableCmd(g),
		newUsersResetPasswordCmd(g),
		newUsersResetMFACmd(g),
		newUsersRemovePhotoCmd(g),
		newUsersRmCmd(g),
		newUsersTransferCmd(g),
	)
	return cmd
}

// listUsersFlags are shared by "hk users" and "hk users list".
type listUsersFlags struct {
	status, role string
	external     bool
	search       searchPageFlags
}

func (f *listUsersFlags) bind(fs *pflag.FlagSet) {
	fs.StringVar(&f.status, "status", "", "filter by status: invited, active or disabled")
	fs.StringVar(&f.role, "role", "", "filter by instance role: admin or member")
	fs.BoolVar(&f.external, "external", false, "with --org: only its external members (--external=false: only the users it owns)")
	f.search.bind(fs, "only users whose name or email contains TEXT")
}

func newUsersListCmd(g *globals) *cobra.Command {
	var flags listUsersFlags
	cmd := &cobra.Command{
		Use:     "list [--status invited|active|disabled] [--role admin|member] [--external[=false]] [--search TEXT] [--limit N] [--cursor CURSOR]",
		Aliases: []string{"ls"},
		Short:   "List users with their role, status, second factor and last login",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return flags.run(cmd, g) },
	}
	flags.bind(cmd.Flags())
	return cmd
}

func (f *listUsersFlags) run(cmd *cobra.Command, g *globals) error {
	page, err := f.search.page.page()
	if err != nil {
		return err
	}
	client, err := g.principalClient(cmd)
	if err != nil {
		return err
	}
	if client.Organization() != "" {
		return f.runOrganization(cmd, g, client, page)
	}
	if cmd.Flags().Changed("external") {
		return errors.New("only an organization's people are told apart as external: add --org ORG to use --external")
	}
	res, err := client.ListUsers(cmd.Context(), api.UserFilter{Status: api.UserStatus(f.status), Role: api.InstanceRole(f.role), Search: f.search.search}, page)
	if err != nil {
		return err
	}
	list, end := res.Items, endOf("users", res)
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), end.envelope(list))
	}
	rows := make([][]string, 0, len(list))
	for _, u := range list {
		rows = append(rows, []string{u.Name, u.Email, instanceRoleText(u.InstanceRole), orgCell(u.Organization), string(u.Status), mfaColumn(u.MFA), lastLoginColumn(u.LastLoginAt)})
	}
	_, _ = fmt.Fprintln(cmd.OutOrStdout(), ui.Table([]string{"NAME", "EMAIL", "ROLE", "ORG", "STATUS", "2-STEP", "LAST LOGIN"}, rows))
	end.hint(cmd, nil)
	return nil
}

// runOrganization is the list of an organization's people: its own users,
// then its external members, with no instance role to show.
func (f *listUsersFlags) runOrganization(cmd *cobra.Command, g *globals, client *api.Client, page api.Page) error {
	if f.role != "" {
		return errors.New("an organization's people hold no instance role to filter by; `hk members --org " + client.Organization() + " --role ROLE` lists its roles")
	}
	filter := api.OrganizationUserFilter{Status: api.UserStatus(f.status), Search: f.search.search}
	if cmd.Flags().Changed("external") {
		filter.External = &f.external
	}
	res, err := client.ListOrganizationUsers(cmd.Context(), filter, page)
	if err != nil {
		return err
	}
	list, end := res.Items, endOf("users", res)
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), end.envelope(list))
	}
	rows := make([][]string, 0, len(list))
	for _, u := range list {
		rows = append(rows, []string{u.Name, u.Email, string(u.Status), mfaColumn(u.MFA), lastLoginColumn(u.LastLoginAt), yesOrDash(u.External)})
	}
	_, _ = fmt.Fprintln(cmd.OutOrStdout(), ui.Table([]string{"NAME", "EMAIL", "STATUS", "2-STEP", "LAST LOGIN", "EXTERNAL"}, rows))
	end.hint(cmd, nil)
	return nil
}

// externalAccountHint explains an organization's refusal to change an
// external member's account: the account is the instance's, so only an
// instance admin changes it, and the organization only removes the member.
func externalAccountHint(err error, client *api.Client, u api.AdminUser) error {
	var apiErr *api.Error
	if client.Organization() == "" || u.Organization != nil || !errors.As(err, &apiErr) || apiErr.Code != "permission_denied" {
		return err
	}
	org := ui.Clean(client.Organization())
	return withHint(err, "The account of "+ui.Clean(u.Email)+", an external member of "+org+", is the instance's: an instance admin changes it without --org, and "+org+" removes the member with `hk members rm --org "+org+" --user "+ui.Clean(u.Email)+"`")
}

// mfaColumn shows which second factors a user has, passkey before app since
// that is the order "hk users reset-mfa" removes them in.
func mfaColumn(m api.MFASummary) string {
	var parts []string
	if m.Passkeys > 0 {
		parts = append(parts, "passkey")
	}
	if m.TOTP {
		parts = append(parts, "app")
	}
	if len(parts) == 0 {
		return ui.Dim("-")
	}
	return strings.Join(parts, ", ")
}

// lastLoginColumn is an absolute local timestamp, or "-": a table of many
// users is a place to scan for who has not signed in, not a place for ages.
func lastLoginColumn(t *time.Time) string {
	if t == nil {
		return ui.Dim("-")
	}
	return t.Local().Format("2006-01-02 15:04")
}

// instanceRoleText is an instance role, or a muted dash for a user an
// organization owns, who holds none.
func instanceRoleText(r *api.InstanceRole) string {
	if r == nil || *r == "" {
		return ui.Dim("-")
	}
	return string(*r)
}

// orgCell is the ORG column: the owning organization's slug, or a muted dash
// for an instance-level row.
func orgCell(o *api.OrganizationRef) string {
	if o == nil {
		return ui.Dim("-")
	}
	return o.Slug
}

// ownerText says who manages an account: the organization that owns it, or
// the instance.
func ownerText(o *api.OrganizationRef) string {
	if o == nil {
		return ui.Dim("none (instance-level)")
	}
	return "managed by " + o.Name + " (" + o.Slug + ")"
}

// standingText lists the organizations someone holds a membership in, with
// their roles there.
func standingText(orgs []api.OrganizationStanding) string {
	parts := make([]string, 0, len(orgs))
	for _, o := range orgs {
		part := o.Slug
		if len(o.Roles) > 0 {
			part += " (" + strings.Join(o.Roles, ", ") + ")"
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, ", ")
}

// yesNo renders a bool the way "hk users show" and "hk instance show" do.
func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// normalizeRoleSlug maps the CLI's accepted alias for the built-in "member"
// project role to its slug: the web UI calls it "Developer".
func normalizeRoleSlug(role string) string {
	if role == "developer" {
		return "member"
	}
	return role
}

// firstNameOr is the name to greet a user by: their first name, falling
// back to their full name and then their email when neither is set.
func firstNameOr(u api.AdminUser) string {
	switch {
	case u.FirstName != "":
		return u.FirstName
	case u.Name != "":
		return u.Name
	default:
		return u.Email
	}
}

// resolveUser finds a user by id or by email (case-insensitive, since that
// is how sign-in treats it).
func resolveUser(ctx context.Context, client *api.Client, ref string) (api.AdminUser, error) {
	if _, err := uuid.Parse(ref); err == nil {
		u, err := client.GetUser(ctx, ref)
		var apiErr *api.Error
		switch {
		case err == nil:
			return u, nil
		case !errors.As(err, &apiErr) || apiErr.Status != http.StatusNotFound:
			return api.AdminUser{}, err
		}
	}
	list, err := client.ListUsers(ctx, api.UserFilter{Search: ref}, api.Page{})
	if err != nil {
		return api.AdminUser{}, err
	}
	for _, u := range list.Items {
		if strings.EqualFold(u.Email, ref) {
			return u, nil
		}
	}
	return api.AdminUser{}, fmt.Errorf("no user with email or id %q; \"hk users list\" shows them", ref)
}

// resolveGroupSlug turns a group slug into the group, for a command that
// addresses a group as a subject without owning "hk groups" itself.
func resolveGroupSlug(ctx context.Context, client *api.Client, slug string) (api.GroupRef, error) {
	groups, err := client.ListGroupRefs(ctx)
	if err != nil {
		return api.GroupRef{}, err
	}
	for _, gr := range groups {
		if gr.Slug == slug {
			return gr, nil
		}
	}
	return api.GroupRef{}, fmt.Errorf("no group with slug %q; \"hk groups\" lists them", slug)
}

// resolveLink makes a link the server may have returned as a bare path
// absolute, against the configured server: a client resolves such a
// path against where it is already talking, never against anything else
// the server sent.
func (g *globals) resolveLink(link string) string {
	if strings.HasPrefix(link, "http://") || strings.HasPrefix(link, "https://") {
		return link
	}
	return strings.TrimRight(g.serverURL(), "/") + link
}

// printOneTimeLink prints a link the server returns once: to standard
// output, with the reminder that it will not be shown again on standard
// error. A link may come back as a bare path; it is resolved against
// the configured server, never against anything else the server sent.
func printOneTimeLink(cmd *cobra.Command, g *globals, lead, link, resendHint string) {
	out := cmd.OutOrStdout()
	_, _ = fmt.Fprintln(out, ui.Clean(lead))
	_, _ = fmt.Fprintln(out)
	_, _ = fmt.Fprintln(out, ui.Clean(g.resolveLink(link)))
	errOut := cmd.ErrOrStderr()
	_, _ = fmt.Fprintln(errOut)
	_, _ = fmt.Fprintf(errOut, "This link will not be shown again. %s\n", ui.Clean(resendHint))
}

// printLinkResult is printOneTimeLink for the three commands that hand back
// an invite or password-reset link, wording the lead sentence by whether
// mail actually went out ("mailSent" is never an error: the link is the
// fallback either way).
func printLinkResult(cmd *cobra.Command, g *globals, kind, name, email, link string, expiresAt time.Time, mailSent bool, resendHint string) {
	if name == "" {
		name = email
	}
	when := expiresAt.Local().Format("2006-01-02 15:04")
	lead := fmt.Sprintf("No mail transport is configured, so nothing was sent. Give %s this %s link; it works once and expires %s:", name, kind, when)
	if mailSent {
		lead = fmt.Sprintf("Mailed the %s link to %s. It also works once here, in case the mail does not arrive; it expires %s:", kind, email, when)
	}
	printOneTimeLink(cmd, g, lead, link, resendHint)
}

// usersCommand is the command that repeats sub for one user, naming the
// organization when the client is scoped to one.
func usersCommand(client *api.Client, sub, email string) string {
	if org := client.Organization(); org != "" {
		return "hk users " + sub + " --org " + org + " " + email
	}
	return "hk users " + sub + " " + email
}
