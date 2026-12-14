package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/creds"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newLoginCmd(g *globals) *cobra.Command {
	var person credentialFlags
	var totp, clientID string
	var clientSecretStdin bool
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Log in and store the credential: your session, or a machine identity's",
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
has to use the browser flow.

On a host that runs services, --client-id logs a machine identity in
instead. Its client secret comes from the prompt, or from standard input
with --client-secret-stdin, never from a flag. The ID and secret are stored
in place of a session, and each command trades them for a one-hour token,
as HEARTHKEY_CLIENT_ID and HEARTHKEY_CLIENT_SECRET do. Name the server with
--server or HEARTHKEY_SERVER: a secret is never sent to a server that
.hearthkey.json chose.

  hk login --server https://hearthkey.example --client-id ID --client-secret-stdin`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			withPassword := person.email != "" || person.password != "" || person.passwordStdin
			if clientID != "" || clientSecretStdin {
				if withPassword || totp != "" {
					return errors.New("--client-id logs a machine identity in; it does not go with --email, --password or --totp")
				}
				return g.identityLogin(cmd, clientID, clientSecretStdin)
			}
			var sess api.Session
			var err error
			if withPassword {
				if err := g.allowCredential("a password is being sent"); err != nil {
					return err
				}
				if err := person.resolve(cmd.InOrStdin()); err != nil {
					return err
				}
				client := api.New(g.serverURL(), "")
				var res api.LoginResult
				if res, err = client.Login(cmd.Context(), person.email, person.password); err == nil {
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
	person.bind(cmd.Flags())
	cmd.Flags().StringVar(&totp, "totp", "", "code from your authenticator app, when the account needs a second step (with --email)")
	cmd.Flags().StringVar(&clientID, "client-id", "", "log in as the machine identity with this client ID, and store it for this server")
	cmd.Flags().BoolVar(&clientSecretStdin, "client-secret-stdin", false, "read the machine identity's client secret from standard input (with --client-id)")
	return cmd
}

// identityLogin stores a machine identity for the resolved server, for a
// host that logs itself in. The secret is tried before it is stored, so a
// mistyped one is refused now rather than at the next command. A person's
// session stored for the server is left for hk logout, which revokes it
// rather than just forgetting it.
func (g *globals) identityLogin(cmd *cobra.Command, clientID string, fromStdin bool) error {
	if clientID == "" {
		return errors.New("--client-secret-stdin goes with --client-id")
	}
	if err := g.allowCredential("a machine identity's client secret is being sent"); err != nil {
		return err
	}
	server := g.serverURL()
	if tok, err := g.store.Get(server); err != nil {
		return err
	} else if tok != "" {
		return withHint(fmt.Errorf("you are logged in to %s as a person, and a server keeps one credential", ui.Clean(server)),
			"Run `hk logout` first to revoke that session, then log the identity in")
	}
	secret, err := readClientSecret(cmd.InOrStdin(), fromStdin)
	if err != nil {
		return err
	}
	ctx := cmd.Context()
	tok, err := api.New(server, "").IdentityLogin(ctx, clientID, secret)
	if err != nil {
		return fmt.Errorf("identity login: %w", err)
	}
	me, err := api.New(server, tok.AccessToken).Me(ctx)
	if err != nil {
		return err
	}
	loc, err := g.store.SetIdentity(server, creds.Identity{ClientID: clientID, ClientSecret: secret})
	if err != nil {
		return err
	}
	if err := g.stored(cmd, loc, "the identity's client ID and secret were"); err != nil {
		return err
	}
	if g.json() {
		err = ui.JSON(cmd.OutOrStdout(), me)
	} else {
		ui.Successf(cmd.OutOrStdout(), "logged in to %s as the machine identity %s", server, me.Name)
		_, _ = fmt.Fprintln(cmd.ErrOrStderr(), ui.Muted.Render("Its client ID and secret are stored; each command trades them for a one-hour token."))
	}
	g.defaultServerHint(cmd)
	return err
}

// readClientSecret reads a machine identity's client secret: the first line
// of stdin with --client-secret-stdin, otherwise a masked prompt.
func readClientSecret(stdin io.Reader, fromStdin bool) (string, error) {
	var secret string
	switch {
	case fromStdin:
		line, err := bufio.NewReader(stdin).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", fmt.Errorf("read client secret from stdin: %w", err)
		}
		secret = strings.TrimRight(line, "\r\n")
	case !interactive():
		return "", errors.New("no terminal to prompt on; pass the client secret on standard input with --client-secret-stdin")
	default:
		in := huh.NewInput().Title("Client secret").EchoMode(huh.EchoModePassword).Value(&secret).Validate(notBlank("client secret"))
		if err := huh.NewForm(huh.NewGroup(in)).Run(); err != nil {
			if errors.Is(err, huh.ErrUserAborted) {
				return "", errors.New("cancelled")
			}
			return "", err
		}
	}
	if strings.TrimSpace(secret) == "" {
		return "", errors.New("the client secret is empty")
	}
	return secret, nil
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
			"For scripts and services, use a machine identity (hk login --client-id, or HEARTHKEY_CLIENT_ID and HEARTHKEY_CLIENT_SECRET) rather than a person's login")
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
