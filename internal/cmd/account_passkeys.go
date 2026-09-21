package cmd

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newAccountPasskeysCmd(g *globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "passkeys",
		Aliases: []string{"passkey"},
		Short:   "Manage the passkeys on your account (lists them when run on its own)",
		Long: `A passkey is registered in a browser, since only a browser can run the
WebAuthn ceremony; "passkeys add" prints the link to the page that does it.
Everything else about them can be done from here.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return listPasskeys(cmd, g) },
	}
	cmd.AddCommand(
		newAccountPasskeysListCmd(g),
		newAccountPasskeysAddCmd(g),
		newAccountPasskeysRenameCmd(g),
		newAccountPasskeysRmCmd(g),
	)
	return cmd
}

func newAccountPasskeysListCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List the passkeys registered on your account",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return listPasskeys(cmd, g) },
	}
}

func listPasskeys(cmd *cobra.Command, g *globals) error {
	client, err := g.client(cmd.Context())
	if err != nil {
		return err
	}
	passkeys, err := client.ListPasskeys(cmd.Context())
	if err != nil {
		return err
	}
	if passkeys == nil {
		passkeys = []api.Passkey{}
	}
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), map[string]any{"passkeys": passkeys})
	}
	rows := make([][]string, 0, len(passkeys))
	for _, p := range passkeys {
		rows = append(rows, []string{
			p.Name, shortID(p.ID), passkeyKind(p.Synced),
			p.CreatedAt.Local().Format("2006-01-02"), lastUsedColumn(p.LastUsedAt),
		})
	}
	_, _ = fmt.Fprintln(cmd.OutOrStdout(), ui.Table([]string{"NAME", "ID", "KIND", "ADDED", "LAST USED"}, rows))
	return nil
}

// passkeyKind says whether the credential travels with the person or stays
// on the one device, which is what decides whether losing that device loses
// the passkey.
func passkeyKind(synced bool) string {
	if synced {
		return "synced"
	}
	return "this device only"
}

// lastUsedColumn is an age, or "never" for a passkey that has not signed
// anyone in yet.
func lastUsedColumn(t *time.Time) string {
	if t == nil {
		return ui.Dim("never")
	}
	return relativeTime(*t)
}

func newAccountPasskeysAddCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "add",
		Short: "Print the link to the page that registers a passkey",
		Long: `Registering a passkey is a WebAuthn ceremony between the browser and the
device holding the key, so it cannot happen here. This prints the link to
your account page's Security section, the way "hk login" prints its link
rather than opening a browser itself.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			status, err := client.Status(cmd.Context())
			if err != nil {
				return err
			}
			if !status.PasskeysAvailable {
				return errors.New("this server cannot register passkeys; ask an administrator to check its public URL (hk instance show says whether they are available)")
			}
			link := webURLFor(status, g.serverURL()) + "/account#security"
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"url": link})
			}
			out := cmd.OutOrStdout()
			_, _ = fmt.Fprintln(out, "A passkey is registered by your browser and the device holding the key, so it cannot be done from a terminal.")
			_, _ = fmt.Fprintln(out)
			_, _ = fmt.Fprintln(out, "Open this link and use Add a passkey, under Security:")
			_, _ = fmt.Fprintln(out)
			_, _ = fmt.Fprintln(out, "  "+ui.Title.Render(ui.Clean(link)))
			return nil
		},
	}
}

func newAccountPasskeysRenameCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "rename PASSKEY NEW_NAME",
		Short: "Rename a passkey (its name is the only thing you can change)",
		Long:  `PASSKEY is a passkey's name or the short id "passkeys list" shows.`,
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			p, err := findPasskey(cmd, client, args[0])
			if err != nil {
				return err
			}
			renamed := p
			if err := withStepUp(cmd, client, func() error {
				var serr error
				renamed, serr = client.RenamePasskey(cmd.Context(), p.ID, args[1])
				return serr
			}); err != nil {
				return err
			}
			if renamed.ID == "" {
				// A server that answers the update with nothing still did
				// it; say what was asked for rather than an empty name.
				renamed = p
				renamed.Name = args[1]
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), renamed)
			}
			ui.Successf(cmd.OutOrStdout(), "renamed %s to %s", p.Name, renamed.Name)
			return nil
		},
	}
}

func newAccountPasskeysRmCmd(g *globals) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "rm PASSKEY [-y]",
		Aliases: []string{"delete", "remove"},
		Short:   "Remove a passkey from your account (asks first unless --yes)",
		Long:    `PASSKEY is a passkey's name or the short id "passkeys list" shows.`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			p, err := findPasskey(cmd, client, args[0])
			if err != nil {
				return err
			}
			if err := confirm(yes, "Remove the passkey "+ui.Clean(p.Name)+"?",
				"Whatever it was registered on can no longer sign in with it."); err != nil {
				return err
			}
			if err := withStepUp(cmd, client, func() error {
				return client.DeletePasskey(cmd.Context(), p.ID)
			}); err != nil {
				return lastFactorHint(err)
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"id": p.ID, "name": p.Name, "removed": true})
			}
			ui.Successf(cmd.OutOrStdout(), "removed the passkey %s", p.Name)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}

// findPasskey resolves the PASSKEY argument against the account's own list,
// since the routes act on an id and a person reads a name.
func findPasskey(cmd *cobra.Command, client *api.Client, ref string) (api.Passkey, error) {
	passkeys, err := client.ListPasskeys(cmd.Context())
	if err != nil {
		return api.Passkey{}, err
	}
	return resolvePasskey(passkeys, ref)
}

// resolvePasskey finds the one passkey ref names: its name, or any prefix
// of its id, the way "passkeys list" prints it.
func resolvePasskey(passkeys []api.Passkey, ref string) (api.Passkey, error) {
	var matches []api.Passkey
	for _, p := range passkeys {
		if strings.EqualFold(p.Name, ref) || strings.HasPrefix(strings.ToLower(p.ID), strings.ToLower(ref)) {
			matches = append(matches, p)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return api.Passkey{}, fmt.Errorf("no passkey called %q; \"hk account passkeys\" lists them", ref)
	}
	return api.Passkey{}, fmt.Errorf("more than one passkey matches %q; use its id", ref)
}
