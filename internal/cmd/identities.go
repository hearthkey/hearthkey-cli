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
	cmd := &cobra.Command{
		Use:     "identities",
		Aliases: []string{"identity"},
		Short:   "Manage machine identities (lists them when run on its own)",
		Long: `A machine identity logs in with a client id and a client secret and may read
the secrets whose keys match its allow patterns: jellyfin/*, shared/TZ or *.
It can never write. Commands take an identity by name, id or client id.
Run without a subcommand, this lists them.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return listIdentities(cmd, g) },
	}
	cmd.AddCommand(
		newIdentitiesListCmd(g),
		newIdentitiesCreateCmd(g),
		newIdentitiesAllowCmd(g),
		newIdentitiesRenameCmd(g),
		newIdentitiesRotateCmd(g),
		newIdentitiesRmCmd(g),
	)
	return cmd
}

func newIdentitiesListCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List identities with their client id, allow patterns and last login",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return listIdentities(cmd, g) },
	}
}

func listIdentities(cmd *cobra.Command, g *globals) error {
	client, err := g.client(cmd.Context())
	if err != nil {
		return err
	}
	list, err := client.ListIdentities(cmd.Context())
	if err != nil {
		return err
	}
	if list == nil {
		list = []api.Identity{}
	}
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), map[string]any{"identities": list})
	}
	rows := make([][]string, 0, len(list))
	for _, i := range list {
		rows = append(rows, []string{i.Name, i.ClientID, allowColumn(i.AllowPatterns), lastLogin(i)})
	}
	_, _ = fmt.Fprintln(cmd.OutOrStdout(), ui.Table([]string{"NAME", "CLIENT ID", "ALLOW", "LAST LOGIN"}, rows))
	return nil
}

func allowColumn(patterns []string) string {
	if len(patterns) == 0 {
		return ui.Muted.Render("(nothing)")
	}
	return strings.Join(patterns, ", ")
}

func lastLogin(i api.Identity) string {
	if i.LastLoginAt == nil {
		return ui.Muted.Render("never")
	}
	return relativeTime(*i.LastLoginAt)
}

func newIdentitiesCreateCmd(g *globals) *cobra.Command {
	var allow []string
	cmd := &cobra.Command{
		Use:   "create NAME",
		Short: "Create an identity and print its client id and secret once",
		Long: `Creates an identity that may read the keys matching the --allow patterns.
The client secret is printed once and never again; store it where the
workload will read it. "hk identities rotate NAME" issues a new one.`,
		Example: `  hk identities create jellyfin --allow 'jellyfin/*' --allow shared/TZ`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			creds, err := client.CreateIdentity(cmd.Context(), args[0], allow)
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), creds)
			}
			ui.Successf(cmd.OutOrStdout(), "created %s (allow: %s)", creds.Name, allowColumn(creds.AllowPatterns))
			printCredentials(cmd, g, creds)
			return nil
		},
	}
	cmd.Flags().StringArrayVar(&allow, "allow", nil, "key pattern the identity may read (repeatable; * matches anything, including /)")
	return cmd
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

func newIdentitiesAllowCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "allow IDENTITY [PATTERN...]",
		Short: "Replace an identity's allow patterns (none clears them)",
		Long: `Sets the complete list of key patterns the identity may read, replacing the
previous one. Tokens it already holds see the change on their next request.
With no patterns the identity can read nothing until patterns are set again.`,
		Example: `  hk identities allow jellyfin 'jellyfin/*' 'shared/*'
  hk identities allow jellyfin            # revoke all reads`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			id, err := resolveIdentity(cmd.Context(), client, args[0])
			if err != nil {
				return err
			}
			patterns := args[1:]
			if patterns == nil {
				patterns = []string{}
			}
			ident, err := client.UpdateIdentity(cmd.Context(), id.ID, nil, &patterns)
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), ident)
			}
			ui.Successf(cmd.OutOrStdout(), "%s may read: %s", ident.Name, allowColumn(ident.AllowPatterns))
			return nil
		},
	}
}

func newIdentitiesRenameCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "rename IDENTITY NEW_NAME",
		Short: "Rename an identity; its client id and secret stay the same",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			id, err := resolveIdentity(cmd.Context(), client, args[0])
			if err != nil {
				return err
			}
			ident, err := client.UpdateIdentity(cmd.Context(), id.ID, &args[1], nil)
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
			client, err := g.client(cmd.Context())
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
			client, err := g.client(cmd.Context())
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
	list, err := client.ListIdentities(ctx)
	if err != nil {
		return api.Identity{}, err
	}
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
		return api.Identity{}, fmt.Errorf("no identity named %q; \"hk identities\" lists them", ref)
	}
	return api.Identity{}, fmt.Errorf("%q matches more than one identity; use its id", ref)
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
