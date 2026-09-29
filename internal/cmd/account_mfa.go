package cmd

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/atomicfile"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newAccountMFACmd(g *globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mfa",
		Short: "Manage the second step your account signs in with (shows it when run on its own)",
		Long: `A second step is an authenticator app, a passkey, or a recovery code when
neither is to hand. Passkeys are registered in the web UI, since a browser
has to do the ceremony; "hk account passkeys" lists and manages them.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return showMFA(cmd, g) },
	}
	cmd.AddCommand(
		newAccountMFAStatusCmd(g),
		newAccountMFATOTPCmd(g),
		newAccountMFARecoveryCodesCmd(g),
	)
	return cmd
}

func newAccountMFAStatusCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show which second steps your account has",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return showMFA(cmd, g) },
	}
}

func showMFA(cmd *cobra.Command, g *globals) error {
	client, err := g.client(cmd.Context())
	if err != nil {
		return err
	}
	status, err := client.MFA(cmd.Context())
	if err != nil {
		return err
	}
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), status)
	}
	pairs := [][2]string{
		{"2-step", onOff(status.Enabled)},
		{"required", mfaRequiredRow(status.RequiredByPolicy)},
		{"authenticator app", totpRow(status.TOTP)},
		{"passkeys", passkeysRow(status)},
		{"recovery codes", recoveryCodesRow(status.RecoveryCodesRemaining)},
	}
	_, _ = fmt.Fprint(cmd.OutOrStdout(), ui.KeyValues(pairs))
	return nil
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func mfaRequiredRow(required bool) string {
	if required {
		return "yes, by this instance"
	}
	return ui.Dim("no")
}

// totpRow says when the authenticator app was confirmed and last used.
func totpRow(t *api.TOTPDetails) string {
	if t == nil {
		return ui.Dim("not set")
	}
	row := "set"
	if t.ConfirmedAt != nil {
		row = "added " + t.ConfirmedAt.Local().Format("2006-01-02")
	}
	if t.LastUsedAt == nil {
		return row + ", never used"
	}
	return row + ", last used " + relativeTime(*t.LastUsedAt)
}

// passkeysRow counts the account's passkeys and names them, and says when
// the server cannot register any at all.
func passkeysRow(status api.MFAStatus) string {
	names := make([]string, len(status.Passkeys))
	for i, p := range status.Passkeys {
		names[i] = p.Name
	}
	switch {
	case len(names) == 0 && !status.PasskeysAvailable:
		return ui.Dim("none (this server cannot register passkeys)")
	case len(names) == 0:
		return ui.Dim("none")
	}
	return fmt.Sprintf("%s: %s", pluralizeCount(len(names), "passkey"), strings.Join(names, ", "))
}

func recoveryCodesRow(remaining int) string {
	if remaining == 0 {
		return ui.Dim("none left")
	}
	return fmt.Sprintf("%d left", remaining)
}

// askForCode reads a code the person copies from their authenticator app,
// or a recovery code. It is a package variable, swapped in tests the way
// stepUpPrompt is, since a huh form needs a real terminal. The code is not
// masked: it is on screen in the app anyway, and a typo is easier to see.
// Spaces are dropped, since an app that shows "492 031" is showing one
// six-digit code, and no code of ours has a space in it.
var askForCode = func(title string) (string, error) {
	var code string
	err := huh.NewForm(huh.NewGroup(
		huh.NewInput().Title(title).Value(&code).Validate(notBlank("code")),
	)).Run()
	if errors.Is(err, huh.ErrUserAborted) {
		return "", errors.New("cancelled")
	}
	return strings.ReplaceAll(strings.TrimSpace(code), " ", ""), err
}

// askYesNo offers something that is not destructive, where declining is an
// answer rather than a cancellation, so it is not confirm(). Swapped in
// tests for the same reason as askForCode.
var askYesNo = func(title string) (bool, error) {
	var yes bool
	err := huh.NewForm(huh.NewGroup(huh.NewConfirm().Title(title).Value(&yes))).Run()
	if errors.Is(err, huh.ErrUserAborted) {
		return false, nil
	}
	return yes, err
}

// recoveryCodesFile is the name "save them to a file" writes, in the
// working directory (C06).
const recoveryCodesFile = "hearthkey-recovery-codes.txt"

// printRecoveryCodes prints codes the server will not show again: the codes
// themselves on standard output, and the line saying so on standard error,
// the way one-time links are printed (C01).
func printRecoveryCodes(cmd *cobra.Command, codes []string) {
	out := cmd.OutOrStdout()
	width := 0
	for _, c := range codes {
		width = max(width, len(ui.Clean(c)))
	}
	_, _ = fmt.Fprintln(out)
	_, _ = fmt.Fprintln(out, "These are your recovery codes. Each works once, when you cannot use your app or a passkey.")
	_, _ = fmt.Fprintln(cmd.ErrOrStderr(), ui.Muted.Render("They will not be shown again."))
	_, _ = fmt.Fprintln(out)
	for i := 0; i < len(codes); i += 2 {
		row := "    " + ui.Clean(codes[i])
		if i+1 < len(codes) {
			row = fmt.Sprintf("    %-*s    %s", width, ui.Clean(codes[i]), ui.Clean(codes[i+1]))
		}
		_, _ = fmt.Fprintln(out, row)
	}
	_, _ = fmt.Fprintln(out)
}

// offerRecoveryCodesFile offers to write the codes beside the person's
// work, mode 0600 and replaced atomically. Declining is fine: they are on
// screen. An existing file is only replaced when asked again, since its
// codes may belong to another account.
func offerRecoveryCodesFile(cmd *cobra.Command, codes []string) error {
	if !interactive() {
		return nil
	}
	save, err := askYesNo("Save them to " + recoveryCodesFile + "?")
	if err != nil || !save {
		return err
	}
	if _, err := os.Stat(recoveryCodesFile); err == nil {
		replace, err := askYesNo(recoveryCodesFile + " already exists. Replace it?")
		if err != nil || !replace {
			return err
		}
	}
	clean := make([]string, len(codes))
	for i, c := range codes {
		clean[i] = ui.Clean(c)
	}
	if err := atomicfile.Write(recoveryCodesFile, []byte(strings.Join(clean, "\n")+"\n"), 0o600); err != nil {
		return err
	}
	ui.Successf(cmd.OutOrStdout(), "wrote %s (mode 0600)", recoveryCodesFile)
	return nil
}
