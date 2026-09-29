package cmd

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newAccountSessionsCmd(g *globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "sessions",
		Aliases: []string{"session"},
		Short:   "Manage the sessions signed in to your account (lists them when run on its own)",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return listSessions(cmd, g) },
	}
	cmd.AddCommand(newAccountSessionsListCmd(g), newAccountSessionsRevokeCmd(g))
	return cmd
}

func newAccountSessionsListCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List every live session, marking the one this command is using",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return listSessions(cmd, g) },
	}
}

// sessionAuthWords name the ways a session signed in, for the sessions
// table; an unknown method is shown as the server spelled it.
var sessionAuthWords = map[string]string{
	"pwd":      "password",
	"otp":      "authenticator app",
	"passkey":  "passkey",
	"recovery": "recovery code",
}

func signedInWith(methods []string) string {
	words := make([]string, 0, len(methods))
	for _, m := range methods {
		if w, ok := sessionAuthWords[m]; ok {
			words = append(words, w)
			continue
		}
		words = append(words, m)
	}
	return strings.Join(words, " + ")
}

// sessionLabel is the label a CLI login was given, or the raw user agent
// for a browser session; there is no user-agent parser in this CLI to turn
// it into "Browser N on OS" the way C05's sample does.
func sessionLabel(s api.AccountSession) string {
	if s.Label != "" {
		return s.Label
	}
	return s.UserAgent
}

func listSessions(cmd *cobra.Command, g *globals) error {
	client, err := g.client(cmd.Context())
	if err != nil {
		return err
	}
	sessions, err := client.ListSessions(cmd.Context())
	if err != nil {
		return err
	}
	if sessions == nil {
		sessions = []api.AccountSession{}
	}
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), map[string]any{"sessions": sessions})
	}
	rows := make([][]string, 0, len(sessions))
	marked := false
	for _, s := range sessions {
		id := shortID(s.ID)
		if s.Current {
			id = "* " + id
			marked = true
		}
		rows = append(rows, []string{id, s.Kind, signedInWith(s.AuthMethods), sessionLabel(s), s.CreatedFrom, lastUsedColumn(s.LastUsedAt)})
	}
	out := cmd.OutOrStdout()
	_, _ = fmt.Fprintln(out, ui.Table([]string{"ID", "KIND", "SIGNED IN WITH", "LABEL / BROWSER", "FROM", "LAST USED"}, rows))
	if marked {
		_, _ = fmt.Fprintln(out, ui.Muted.Render("* the session this command is using"))
	}
	return nil
}

// shortID is the id a person can type back at "sessions revoke": the first
// segment of the UUID, the way C05 prints it.
func shortID(id string) string {
	if i := strings.IndexByte(id, '-'); i > 0 {
		return id[:i]
	}
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func newAccountSessionsRevokeCmd(g *globals) *cobra.Command {
	var others, yes bool
	cmd := &cobra.Command{
		Use:   "revoke [SESSION_ID] [--others] [-y]",
		Short: "Sign a session out, or every session but this one with --others",
		Long: `SESSION_ID is any unambiguous prefix of the id "sessions list" shows.
--others signs out every session but the one running this command, and
asks first unless --yes.`,
		Args: func(_ *cobra.Command, args []string) error {
			switch {
			case others && len(args) != 0:
				return errors.New("give SESSION_ID or --others, not both")
			case !others && len(args) != 1:
				return errors.New("give a SESSION_ID, or --others for every session but this one")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			if others {
				return revokeOtherSessions(cmd, g, client, yes)
			}
			return revokeOneSession(cmd, g, client, args[0])
		},
	}
	cmd.Flags().BoolVar(&others, "others", false, "sign out every session but the one running this command")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation (with --others)")
	return cmd
}

func revokeOtherSessions(cmd *cobra.Command, g *globals, client *api.Client, yes bool) error {
	if err := confirm(yes, "Sign out every other session?", "Every session but this one is revoked immediately."); err != nil {
		return err
	}
	revoked, err := client.RevokeOtherSessions(cmd.Context())
	if err != nil {
		return err
	}
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), map[string]any{"revoked": revoked})
	}
	ui.Successf(cmd.OutOrStdout(), "signed out %s other session(s)", strconv.Itoa(revoked))
	return nil
}

func revokeOneSession(cmd *cobra.Command, g *globals, client *api.Client, ref string) error {
	sessions, err := client.ListSessions(cmd.Context())
	if err != nil {
		return err
	}
	s, err := resolveSession(sessions, ref)
	if err != nil {
		return err
	}
	if err := client.RevokeSession(cmd.Context(), s.ID); err != nil {
		return err
	}
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), map[string]any{"id": s.ID, "revoked": true})
	}
	ui.Successf(cmd.OutOrStdout(), "signed out session %s", shortID(s.ID))
	return nil
}

// resolveSession finds the one session whose id starts with ref, the way
// "sessions list" shows it: the printed short id, or any longer prefix.
func resolveSession(sessions []api.AccountSession, ref string) (api.AccountSession, error) {
	var matches []api.AccountSession
	for _, s := range sessions {
		if strings.HasPrefix(strings.ToLower(s.ID), strings.ToLower(ref)) {
			matches = append(matches, s)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return api.AccountSession{}, fmt.Errorf("no session starts with %q; \"hk account sessions\" lists them", ref)
	}
	return api.AccountSession{}, fmt.Errorf("more than one session matches %q; give more of the id", ref)
}
