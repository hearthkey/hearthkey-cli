package cmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newLoginCmd(g *globals) *cobra.Command {
	var creds credentialFlags
	var totp string
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Log in through the browser and store the session token",
		Long: `Prints a link to the web UI and a short code. Open the link, log in there,
type the code to approve this terminal, and the CLI continues on its own.
The session token is kept per server in the system keyring, else in
~/.hearthkey/credentials (mode 0600). Sessions last 12 hours from last use,
up to 30 days.

The first login makes its server the default. A login to another server
leaves the default alone and says how to change it
(hk config set server URL).

Pass --email with --password-stdin (or --password) to log in with a password
directly, for scripts. On a server with no users yet, run "hk init" first.

When the account needs a second step, --totp carries the code from its
authenticator app. A recovery code is only ever accepted at the prompt, so
it stays out of shell history, and an account that signs in with a passkey
has to use the browser flow.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var sess api.Session
			var err error
			if creds.email != "" || creds.password != "" || creds.passwordStdin {
				if err := g.allowCredential("a password is being sent"); err != nil {
					return err
				}
				if err := creds.resolve(cmd.InOrStdin()); err != nil {
					return err
				}
				client := api.New(g.serverURL(), "")
				var res api.LoginResult
				if res, err = client.Login(cmd.Context(), creds.email, creds.password); err == nil {
					sess, err = finishLogin(cmd, client, res, totp)
				}
			} else if totp != "" {
				return errors.New("--totp goes with --email; the browser login asks for the second step in the browser")
			} else {
				sess, err = g.browserLogin(cmd.Context(), cmd.ErrOrStderr(), browserLoginOptions{})
			}
			if err != nil {
				return err
			}
			if err := g.saveSession(cmd, sess); err != nil {
				return err
			}
			if g.json() {
				err = ui.JSON(cmd.OutOrStdout(), sess.User)
			} else {
				ui.Successf(cmd.OutOrStdout(), "logged in to %s as %s", g.serverURL(), sess.User.Email)
			}
			g.defaultServerHint(cmd)
			return err
		},
	}
	creds.bind(cmd.Flags())
	cmd.Flags().StringVar(&totp, "totp", "", "code from your authenticator app, when the account needs a second step (with --email)")
	return cmd
}

// finishLogin takes a login the server has not finished through its second
// step: the code from --totp, or one typed at the prompt, where a
// recovery code is accepted too. A login that needed nothing is returned as
// it came.
func finishLogin(cmd *cobra.Command, client *api.Client, res api.LoginResult, totp string) (api.Session, error) {
	totp = strings.ReplaceAll(strings.TrimSpace(totp), " ", "")
	switch {
	case res.MFAEnrollmentRequired:
		return api.Session{}, withHint(
			errors.New("mfa_enrollment_required: this instance requires a second step and this account has none yet"),
			"Sign in through the browser once to set one up: run `hk login` with no flags")
	case !res.MFARequired:
		return res.Session, nil
	case totp != "" && !res.Offers("totp"):
		return api.Session{}, withHint(
			errors.New("this account has no authenticator app to take a --totp code from"),
			"Run `hk login` with no flags and approve this terminal from your browser")
	case totp != "":
		return client.FinishLoginTOTP(cmd.Context(), res.MFAToken, totp)
	case !interactive():
		return api.Session{}, withHint(
			errors.New(api.ErrMFARequired+": this account needs a second step to sign in"),
			"Run `hk login` and approve it from your browser, or pass --totp CODE",
			"For scripts and services, use a machine identity (HEARTHKEY_CLIENT_ID and HEARTHKEY_CLIENT_SECRET) rather than a person's login")
	case !res.Offers("totp") && !res.Offers("recovery"):
		// A passkey needs a browser, which is what the browser flow is for.
		return api.Session{}, withHint(
			errors.New("this account signs in with a passkey, which needs a browser"),
			"Run `hk login` with no flags and approve this terminal from your browser")
	}

	code, err := askForCode("Code from your authenticator app (or a recovery code)")
	if err != nil {
		return api.Session{}, err
	}
	if digitsOnly(code) && res.Offers("totp") {
		return client.FinishLoginTOTP(cmd.Context(), res.MFAToken, strings.ReplaceAll(code, " ", ""))
	}
	if !res.Offers("recovery") {
		return api.Session{}, errors.New("that is not a code from an authenticator app, and this account has no recovery codes")
	}
	used, err := client.FinishLoginRecovery(cmd.Context(), res.MFAToken, code)
	if err != nil {
		return api.Session{}, err
	}
	spent := "That recovery code is spent."
	if used.RecoveryCodesRemaining != nil {
		spent = fmt.Sprintf("That recovery code is spent; %d left.", *used.RecoveryCodesRemaining)
	}
	_, _ = fmt.Fprintln(cmd.ErrOrStderr(), ui.Muted.Render(spent+" `hk account mfa recovery-codes regenerate` issues a new set."))
	return used.Session, nil
}

// digitsOnly reports whether a code is the string of digits an
// authenticator app shows, spaces and all; anything else typed at the
// prompt is a recovery code.
func digitsOnly(code string) bool {
	code = strings.ReplaceAll(code, " ", "")
	if code == "" {
		return false
	}
	for _, r := range code {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
