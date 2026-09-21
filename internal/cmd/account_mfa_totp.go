package cmd

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
	"github.com/hearthkey/hearthkey-cli/internal/ui/qr"
)

func newAccountMFATOTPCmd(g *globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "totp",
		Short: "Manage the authenticator app on your account",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newAccountMFATOTPEnableCmd(g), newAccountMFATOTPDisableCmd(g))
	return cmd
}

func newAccountMFATOTPEnableCmd(g *globals) *cobra.Command {
	var noQR bool
	cmd := &cobra.Command{
		Use:   "enable [--no-qr]",
		Short: "Set up an authenticator app on your account",
		Long: `Draws a QR code to scan with the app, then reads a code back from it to
prove the app works before anything changes. --no-qr prints the key and the
otpauth:// URI to type in instead.

This needs a terminal: it shows a secret and then waits for an answer. When
the app is the first second step on the account, ten recovery codes are
printed once afterwards.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !interactive() {
				return errors.New("setting up an authenticator app needs a terminal: it shows a secret and then reads a code back from the app")
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			var setup api.TOTPSetup
			if err := withStepUp(cmd, client, func() error {
				var serr error
				setup, serr = client.StartTOTP(cmd.Context())
				return serr
			}); err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if g.json() {
				if err := ui.JSON(out, setup); err != nil {
					return err
				}
			} else {
				printTOTPSetup(out, cmd.ErrOrStderr(), setup, noQR)
			}

			code, err := askForCode("Code from the app")
			if err != nil {
				return err
			}
			var codes []string
			if err := withStepUp(cmd, client, func() error {
				var serr error
				codes, serr = client.ConfirmTOTP(cmd.Context(), code)
				return serr
			}); err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(out, map[string]any{"recoveryCodes": codes})
			}
			ui.Successf(out, "authenticator app enabled")
			if len(codes) == 0 {
				// Not the account's first second step, so the recovery codes
				// it already has still stand.
				return nil
			}
			printRecoveryCodes(cmd, codes)
			return offerRecoveryCodesFile(cmd, codes)
		},
	}
	cmd.Flags().BoolVar(&noQR, "no-qr", false, "print the key and the otpauth:// URI instead of drawing a QR code")
	return cmd
}

// printTOTPSetup shows what an authenticator app needs to take the account
// on: the QR code to scan, or the key to type. Everything the server sent
// is cleaned before it reaches the terminal, and the QR code carries the
// cleaned URI too.
func printTOTPSetup(out, errOut io.Writer, setup api.TOTPSetup, noQR bool) {
	uri := ui.Clean(setup.OTPAuthURI)
	_, _ = fmt.Fprintln(out)
	if noQR {
		_, _ = fmt.Fprintln(out, "Enter this key in your authenticator app.")
	} else {
		_, _ = fmt.Fprintln(out, "Scan this with your authenticator app, or enter the key by hand.")
		_, _ = fmt.Fprintln(out)
		code, err := qr.Encode(uri)
		if err != nil {
			_, _ = fmt.Fprintln(errOut, ui.Fail.Render("Warning:")+" the URI the server sent is too long to draw as a QR code; enter the key by hand")
		} else {
			_, _ = fmt.Fprint(out, indent(code.String(), "    "))
		}
	}
	_, _ = fmt.Fprintln(out)
	pairs := [][2]string{{"key", spaceEveryFour(ui.Clean(setup.Secret))}}
	if account := otpauthAccount(uri); account != "" {
		pairs = append(pairs, [2]string{"account", account})
	}
	if noQR {
		pairs = append(pairs, [2]string{"uri", uri})
	}
	_, _ = fmt.Fprint(out, indent(ui.KeyValues(pairs), "    "))
	_, _ = fmt.Fprintln(out)
}

// indent puts prefix in front of every non-empty line.
func indent(s, prefix string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = prefix + line
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

// spaceEveryFour breaks a base32 secret into groups of four, which is how a
// person reads one off a screen without losing their place.
func spaceEveryFour(secret string) string {
	var b strings.Builder
	for i, r := range []rune(secret) {
		if i > 0 && i%4 == 0 {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// otpauthAccount is the "issuer (account)" line under the key: who the
// secret is for, read out of the URI's own label and issuer. An unparseable
// URI simply has no line.
func otpauthAccount(uri string) string {
	u, err := url.Parse(uri)
	if err != nil {
		return ""
	}
	issuer := u.Query().Get("issuer")
	account := strings.TrimPrefix(u.Path, "/")
	if label, rest, ok := strings.Cut(account, ":"); ok {
		account = strings.TrimSpace(rest)
		if issuer == "" {
			issuer = label
		}
	}
	switch {
	case account == "":
		return issuer
	case issuer == "":
		return account
	}
	return issuer + " (" + account + ")"
}

func newAccountMFATOTPDisableCmd(g *globals) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "disable [-y]",
		Short: "Remove the authenticator app from your account (asks first unless --yes)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := confirm(yes, "Remove the authenticator app?",
				"You will sign in without it, unless a passkey or this instance's policy still asks for a second step."); err != nil {
				return err
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			if err := withStepUp(cmd, client, func() error {
				return client.DisableTOTP(cmd.Context())
			}); err != nil {
				return lastFactorHint(err)
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"totp": false})
			}
			ui.Successf(cmd.OutOrStdout(), "removed the authenticator app")
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}

// lastFactorHint explains the refusal to take away the only second step on
// an instance that requires one.
func lastFactorHint(err error) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) || apiErr.Code != api.ErrMFARequiredByPolicy {
		return err
	}
	return fmt.Errorf("%w\n  This instance requires a second step. Register a passkey in the web UI first, then remove the app", err)
}
