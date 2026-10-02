package cmd

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newIdentitiesCmd(g *globals) *cobra.Command {
	var flags searchPageFlags
	cmd := &cobra.Command{
		Use:     "identities",
		Aliases: []string{"identity"},
		Short:   "Manage machine identities (lists them when run on its own)",
		Long: `A machine identity logs in with a client id and a client secret. It starts
with no access, the same as a new user: add it to a project with "hk members
add", then grant it a narrower rule with "hk members grant" where a role
would be too broad. Commands take an identity by name, id or client id. Run
without a subcommand, this lists the ones you manage: those you created,
and every one of a scope you administer.

Creating one needs the identity:create permission: on the instance (its
admins hold it) or, with --org ORG, in that organization, whose
identities these commands then act on. An identity an organization owns
joins only its projects. A user an organization owns acts on that
organization by default.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return listIdentities(cmd, g, &flags) },
	}
	bindPrincipalOrg(cmd.PersistentFlags())
	flags.bind(cmd.Flags(), identitiesSearch)
	cmd.AddCommand(
		newIdentitiesListCmd(g),
		newIdentitiesCreateCmd(g),
		newIdentitiesRenameCmd(g),
		newIdentitiesRotateCmd(g),
		newIdentitiesRmCmd(g),
		newIdentitiesTransferCmd(g),
	)
	return cmd
}

func newIdentitiesListCmd(g *globals) *cobra.Command {
	var flags searchPageFlags
	cmd := &cobra.Command{
		Use:     "list [--search TEXT] [--limit N] [--cursor CURSOR]",
		Aliases: []string{"ls"},
		Short:   "List identities with their client id and last login",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return listIdentities(cmd, g, &flags) },
	}
	flags.bind(cmd.Flags(), identitiesSearch)
	return cmd
}

// identitiesSearch is the identity --search usage.
const identitiesSearch = "only identities whose name contains TEXT"

func listIdentities(cmd *cobra.Command, g *globals, f *searchPageFlags) error {
	page, err := f.page.page()
	if err != nil {
		return err
	}
	client, err := g.principalClient(cmd)
	if err != nil {
		return err
	}
	res, err := client.ListIdentities(cmd.Context(), f.search, page)
	if err != nil {
		return err
	}
	list, end := res.Items, endOf("identities", res)
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), end.envelope(list))
	}
	rows := make([][]string, 0, len(list))
	for _, i := range list {
		rows = append(rows, []string{i.Name, i.ClientID, orgCell(i.Organization), createdByCell(i.CreatedBy), lastLogin(i)})
	}
	_, _ = fmt.Fprintln(cmd.OutOrStdout(), ui.Table([]string{"NAME", "CLIENT ID", "ORG", "CREATED BY", "LAST LOGIN"}, rows))
	end.hint(cmd, nil)
	return nil
}

// createdByCell is who created an identity, who may manage it besides the
// admins of its scope.
func createdByCell(u *api.UserRef) string {
	if u == nil {
		return ui.Dim("-")
	}
	return u.DisplayName()
}

func lastLogin(i api.Identity) string {
	if i.LastLoginAt == nil {
		return ui.Dim("never")
	}
	return relativeTime(*i.LastLoginAt)
}

func newIdentitiesCreateCmd(g *globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "create NAME",
		Short: "Create an identity with no access, and print its client id and secret once",
		Long: `Creates an identity with no access to anything. The client secret is
printed once and never again; store it where the workload will read it.
"hk identities rotate NAME" issues a new one.`,
		Example: `  hk identities create sonarr`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.principalClient(cmd)
			if err != nil {
				return err
			}
			creds, err := client.CreateIdentity(cmd.Context(), args[0])
			if err != nil {
				return identityCreateHint(err, client.Organization())
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), creds)
			}
			out := cmd.OutOrStdout()
			ui.Successf(out, "created identity %s", creds.Name)
			printCredentials(cmd, g, creds)
			_, _ = fmt.Fprintln(out, ui.Muted.Render(fmt.Sprintf(
				"It has no access yet. Add it to a project with `hk members add --identity %s --role ROLE`.", creds.Name)))
			return nil
		},
	}
	return cmd
}

// identityCreateHint explains a refusal to create an identity: it is a
// permission of its own, on the instance or in an organization.
func identityCreateHint(err error, org string) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) || apiErr.Code != "permission_denied" {
		return err
	}
	if subj, _ := apiErr.Params["subject"].(string); subj != "identity" {
		return err
	}
	if org != "" {
		return withHint(err, "Creating identities in "+ui.Clean(org)+" needs its identity:create permission: its admins hold it and grant it with `hk members grant --org "+ui.Clean(org)+" --user USER SLUG --permission identity:create`")
	}
	return withHint(err, "Creating identities needs the identity:create permission: instance admins hold it and grant it with `hk instance grant --user USER --permission identity:create`; in an organization, use --org ORG, where its admins grant it")
}

// printCredentials shows a client id and secret the way create and rotate
// do, with the reminder that the secret is not stored anywhere readable.
func printCredentials(cmd *cobra.Command, g *globals, creds api.IdentityCredentials) {
	out := cmd.OutOrStdout()
	_, _ = fmt.Fprintln(out)
	_, _ = fmt.Fprint(out, ui.KeyValues([][2]string{
		{"HEARTHKEY_SERVER", g.serverURL()},
		{"HEARTHKEY_CLIENT_ID", creds.ClientID},
		{"HEARTHKEY_CLIENT_SECRET", creds.ClientSecret},
	}))
	_, _ = fmt.Fprintln(out)
	_, _ = fmt.Fprintln(out, ui.Fail.Render("The client secret is shown only this once.")+" Store it now; the server keeps only a hash.")
	_, _ = fmt.Fprintln(out, ui.Muted.Render(fmt.Sprintf("Lost it? \"hk identities rotate %s\" issues a new one.", creds.Name)))
}

func newIdentitiesRenameCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "rename IDENTITY NEW_NAME",
		Short: "Rename an identity; its client id and secret stay the same",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.principalClient(cmd)
			if err != nil {
				return err
			}
			id, err := resolveIdentity(cmd.Context(), client, args[0])
			if err != nil {
				return err
			}
			ident, err := client.UpdateIdentity(cmd.Context(), id.ID, args[1])
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), ident)
			}
			ui.Successf(cmd.OutOrStdout(), "renamed %s to %s", id.Name, ident.Name)
			return nil
		},
	}
}

func newIdentitiesRotateCmd(g *globals) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "rotate IDENTITY",
		Short: "Issue a new client secret; the old one stops working at once",
		Long: `Replaces the client secret and prints the new one once. Tokens the identity
already holds keep working until they expire (an hour at most); the next
login needs the new secret.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.principalClient(cmd)
			if err != nil {
				return err
			}
			id, err := resolveIdentity(cmd.Context(), client, args[0])
			if err != nil {
				return err
			}
			if err := confirm(yes, "Rotate the client secret for "+id.Name+"?", "Anything using the current secret stops logging in."); err != nil {
				return err
			}
			creds, err := client.RotateIdentity(cmd.Context(), id.ID)
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), creds)
			}
			ui.Successf(cmd.OutOrStdout(), "rotated the client secret for %s", creds.Name)
			printCredentials(cmd, g, creds)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}

func newIdentitiesRmCmd(g *globals) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "rm IDENTITY",
		Aliases: []string{"delete", "remove"},
		Short:   "Delete an identity and revoke its tokens (asks first unless --yes)",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.principalClient(cmd)
			if err != nil {
				return err
			}
			id, err := resolveIdentity(cmd.Context(), client, args[0])
			if err != nil {
				return err
			}
			if err := confirm(yes, "Delete "+id.Name+"?", "Its tokens are revoked immediately and its client id cannot be reused."); err != nil {
				return err
			}
			if err := client.DeleteIdentity(cmd.Context(), id.ID); err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"id": id.ID, "name": id.Name, "deleted": true})
			}
			ui.Successf(cmd.OutOrStdout(), "deleted %s", id.Name)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}

// resolveIdentity finds an identity by name, id or client id. Names are
// matched exactly first, then case-insensitively when that is unambiguous.
func resolveIdentity(ctx context.Context, client *api.Client, ref string) (api.Identity, error) {
	all, err := client.ListIdentities(ctx, "", api.Page{})
	if err != nil {
		return api.Identity{}, err
	}
	list := all.Items
	if _, err := uuid.Parse(ref); err == nil {
		for _, i := range list {
			if strings.EqualFold(i.ID, ref) || strings.EqualFold(i.ClientID, ref) {
				return i, nil
			}
		}
	}
	for _, i := range list {
		if i.Name == ref {
			return i, nil
		}
	}
	var loose []api.Identity
	for _, i := range list {
		if strings.EqualFold(i.Name, ref) {
			loose = append(loose, i)
		}
	}
	switch len(loose) {
	case 1:
		return loose[0], nil
	case 0:
		return api.Identity{}, identityNotFoundError{ref: ref, org: client.Organization()}
	}
	return api.Identity{}, fmt.Errorf("more than one identity matches %q; use its id", ref)
}

// identityNotFoundError is resolveIdentity finding nothing by that name or
// id among the identities the client lists.
type identityNotFoundError struct{ ref, org string }

func (e identityNotFoundError) Error() string {
	list := "hk identities"
	if e.org != "" {
		list += " --org " + e.org
	}
	return fmt.Sprintf("no identity named %q; %q lists them", e.ref, list)
}

// resolveMemberIdentity resolves an identity to seat in an organization's
// group. On a client scoped to an organization that is one of its own or an
// instance-level one (an external member), so the instance's list is asked
// when the organization's has no match; an id neither list shows is passed
// on as it is, for the server to judge.
func resolveMemberIdentity(ctx context.Context, client *api.Client, ref string) (api.Identity, error) {
	ident, err := resolveIdentity(ctx, client, ref)
	var notFound identityNotFoundError
	if client.Organization() == "" || !errors.As(err, &notFound) {
		return ident, err
	}
	if ident, err = resolveIdentity(ctx, client.ForOrganization(""), ref); !errors.As(err, &notFound) {
		return ident, err
	}
	if _, parseErr := uuid.Parse(ref); parseErr == nil {
		return api.Identity{ID: ref, Name: ref}, nil
	}
	return api.Identity{}, identityNotFoundError{ref: ref, org: client.Organization()}
}

// confirm asks before a destructive step unless yes is set. Without a
// terminal it refuses rather than guessing.
func confirm(yes bool, title, description string) error {
	if yes {
		return nil
	}
	if !interactive() {
		return errors.New("no terminal to confirm on; pass --yes")
	}
	var ok bool
	err := huh.NewForm(huh.NewGroup(
		huh.NewConfirm().Title(title).Description(description).Value(&ok),
	)).Run()
	if err != nil || !ok {
		return errors.New("cancelled")
	}
	return nil
}
