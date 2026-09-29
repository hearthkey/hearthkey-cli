package cmd

import (
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newAccountCmd(g *globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "account",
		Short: "Manage your own account: profile, password, email, photo, sessions, second steps",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(
		newAccountShowCmd(g),
		newAccountUpdateCmd(g),
		newAccountPasswordCmd(g),
		newAccountEmailCmd(g),
		newAccountPhotoCmd(g),
		newAccountSessionsCmd(g),
		newAccountMFACmd(g),
		newAccountPasskeysCmd(g),
	)
	return cmd
}

func newAccountShowCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Show your profile, two-step verification, groups and project access",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			acct, err := client.GetAccount(cmd.Context())
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), acct)
			}
			// How many recovery codes are left is not on the account: it
			// lives on GET /account/mfa (P2 §6), so the row costs a second
			// call, and only when there is a second step to have them for.
			recoveryCodes := 0
			if acct.User.MFA.TOTP || acct.User.MFA.Passkeys > 0 {
				status, err := client.MFA(cmd.Context())
				if err != nil {
					return err
				}
				recoveryCodes = status.RecoveryCodesRemaining
			}
			printAccount(cmd.OutOrStdout(), acct, recoveryCodes)
			return nil
		},
	}
}

// printAccount renders the account the way C05 shows it: name and email,
// then the profile as key-value rows.
func printAccount(w io.Writer, a api.Account, recoveryCodes int) {
	_, _ = fmt.Fprintln(w, ui.Title.Render(ui.Clean(a.User.Name))+" "+ui.Muted.Render("<"+ui.Clean(a.User.Email)+">"))
	pairs := [][2]string{
		{"instance role", string(a.User.InstanceRole)},
		{"language", accountLanguage(a.Locale)},
		{"photo", accountPhoto(a.User.PhotoURL)},
		{"2-step", accountMFA(a.User.MFA, recoveryCodes)},
		{"groups", accountGroups(a.Groups)},
		{"projects", accountProjects(a.Projects)},
	}
	if a.PendingEmail != nil {
		pairs = append(pairs, [2]string{"pending email",
			fmt.Sprintf("%s (expires in %s)", ui.Clean(a.PendingEmail.Email), hoursUntil(a.PendingEmail.ExpiresAt))})
	}
	_, _ = fmt.Fprint(w, ui.KeyValues(pairs))
}

// accountLanguage shows the locale code the account has chosen. The
// contract carries no locale names to look one up by (only "hk account
// show lists them" in the design's prose), so this prints the code itself
// rather than inventing a name table.
func accountLanguage(locale *string) string {
	if locale == nil || *locale == "" {
		return ui.Dim("not set")
	}
	return *locale
}

// accountPhoto reports whether a photo is set. The contract has no
// per-photo timestamp to show it was "updated" on, unlike C05's sample.
func accountPhoto(photoURL *string) string {
	if photoURL == nil || *photoURL == "" {
		return ui.Dim("not set")
	}
	return "set"
}

// accountMFA lists the second steps the account has, and how many recovery
// codes are left to fall back on, which C05 shows in the same row.
func accountMFA(m api.MFASummary, recoveryCodes int) string {
	if !m.TOTP && m.Passkeys == 0 {
		return "off"
	}
	var parts []string
	if m.TOTP {
		parts = append(parts, "authenticator app")
	}
	switch {
	case m.Passkeys == 1:
		parts = append(parts, "1 passkey")
	case m.Passkeys > 1:
		parts = append(parts, fmt.Sprintf("%d passkeys", m.Passkeys))
	}
	switch recoveryCodes {
	case 0:
		parts = append(parts, "no recovery codes left")
	case 1:
		parts = append(parts, "1 recovery code left")
	default:
		parts = append(parts, fmt.Sprintf("%d recovery codes left", recoveryCodes))
	}
	return "on: " + strings.Join(parts, ", ")
}

func accountGroups(groups []api.GroupRef) string {
	if len(groups) == 0 {
		return ui.Dim("(none)")
	}
	slugs := make([]string, len(groups))
	for i, g := range groups {
		slugs[i] = g.Slug
	}
	return strings.Join(slugs, ", ")
}

func accountProjects(projects []api.AccountProject) string {
	if len(projects) == 0 {
		return ui.Dim("(none)")
	}
	parts := make([]string, len(projects))
	for i, p := range projects {
		roles := make([]string, len(p.Roles))
		for j, r := range p.Roles {
			roles[j] = r.Role
			if r.TemporaryAccessEndTime != nil {
				roles[j] += ", until " + absoluteLocal(*r.TemporaryAccessEndTime)
			}
		}
		parts[i] = p.Slug + " (" + strings.Join(roles, ", ") + ")"
	}
	return strings.Join(parts, " · ")
}

// absoluteLocal renders a timestamp as a date and time for a person to read,
// unlike relativeTime's ages: a temporary grant's end time is a fact to
// plan around, not a "how long ago".
func absoluteLocal(t time.Time) string {
	return t.Local().Format("2006-01-02 15:04")
}

// hoursUntil renders a future time as whole hours from now, the way a
// mailed link's remaining life is announced.
func hoursUntil(t time.Time) string {
	d := time.Until(t)
	if d < time.Hour {
		return "less than an hour"
	}
	h := int(d.Round(time.Hour).Hours())
	if h == 1 {
		return "1 hour"
	}
	return fmt.Sprintf("%d hours", h)
}

// resolveLink turns a link the server returned into an absolute one: P2
// notes such a link may be a bare path, resolved against the server the
// client is already talking to, never anything the server sent as a host.
func resolveLink(serverURL, link string) string {
	if link == "" {
		return link
	}
	if u, err := url.Parse(link); err == nil && u.IsAbs() {
		return link
	}
	return strings.TrimRight(serverURL, "/") + link
}
