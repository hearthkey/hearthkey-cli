// Package cmd defines the cobra command tree.
package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/config"
	"github.com/hearthkey/hearthkey-cli/internal/creds"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

// globals are the persistent flags every subcommand can read, plus the
// resolved configuration.
type globals struct {
	server     string
	output     string
	noColor    bool
	requireTLS bool

	cfg   config.Config
	local config.Local
	// localFrom says which .hearthkey.json gave each of local's settings.
	localFrom config.Sources
	store     *creds.Store
	// errOut is the command's stderr, for warnings raised below the
	// command layer.
	errOut io.Writer
	// warnedPlainHTTP makes the plain-HTTP warning print once per run.
	warnedPlainHTTP bool
	// identityToken caches the token from a client-credential login so one
	// command logs in at most once.
	identityToken string
	// tokenSource says where the last client's credential came from, so a
	// rejected one can be explained in its own terms.
	tokenSource tokenSource
}

// tokenSource is where a client's token came from.
type tokenSource int

const (
	tokenNone tokenSource = iota
	tokenFromEnv
	tokenFromIdentity
	tokenFromStore
	tokenFromStoredIdentity
)

// sessionRejectedError replaces the server's bare 401 for a stored session
// with what to do about it. The api.Error stays reachable through Unwrap.
type sessionRejectedError struct {
	source tokenSource
	server string
	cause  error
}

func (e *sessionRejectedError) Error() string {
	switch e.source {
	case tokenFromEnv:
		return "the token in HEARTHKEY_TOKEN was rejected by " + e.server + ": it has expired or been revoked"
	case tokenFromIdentity:
		return "the identity token was rejected by " + e.server + "; the identity may have been rotated or deleted"
	case tokenFromStoredIdentity:
		return "the identity token was rejected by " + e.server + "; the identity may have been deleted: log it in again with hk login --client-id"
	default:
		return "your session with " + e.server + " has expired or been revoked; run hk login"
	}
}

func (e *sessionRejectedError) Unwrap() error { return e.cause }

// New builds the root command.
func New() *cobra.Command {
	g := &globals{}

	root := &cobra.Command{
		Use:   "hearthkey",
		Short: "Secrets management you run at home",
		Long: `Hearthkey is a self-hosted secrets manager. This CLI talks to a Hearthkey
server; point it at yours with --server, HEARTHKEY_SERVER, a .hearthkey.json
in your project, or "hearthkey config set server URL".

Installed as both "hearthkey" and the short alias "hk".`,
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			if g.noColor {
				ui.DisableColor()
			}
			switch g.output {
			case "text", "json":
			default:
				return fmt.Errorf("--output must be text or json, got %q", g.output)
			}
			return g.load(cmd)
		},
	}

	pf := root.PersistentFlags()
	pf.StringVar(&g.server, "server", "", "server URL (overrides HEARTHKEY_SERVER, .hearthkey.json and the config file)")
	pf.BoolVar(&g.requireTLS, "require-tls", false, "refuse to send credentials over plain HTTP to anything but loopback (also HEARTHKEY_REQUIRE_TLS or requireTls in the config file)")
	pf.StringVarP(&g.output, "output", "o", "text", "output format: text or json")
	pf.BoolVar(&g.noColor, "no-color", false, "disable colored output")

	root.AddCommand(
		newInitCmd(g),
		newLoginCmd(g),
		newLogoutCmd(g),
		newWhoamiCmd(g),
		newAccountCmd(g),
		newProjectsCmd(g),
		newEnvsCmd(g),
		newFoldersCmd(g),
		newSecretsCmd(g),
		newIdentitiesCmd(g),
		newUsersCmd(g),
		newGroupsCmd(g),
		newOrgsCmd(g),
		newInstanceCmd(g),
		newRolesCmd(g),
		newMembersCmd(g),
		newAccessCmd(g),
		newRunCmd(g),
		newExportCmd(g),
		newStatusCmd(g),
		newConfigCmd(g),
		newVersionCmd(g),
	)
	explainErrors(root, g)
	return root
}

// explainErrors wraps every command so a token the server no longer accepts
// is reported as an expired session rather than a raw 401, and a refusal
// that has a next step everywhere (organizations off, an organization's
// door) says
// what it is.
func explainErrors(cmd *cobra.Command, g *globals) {
	if runE := cmd.RunE; runE != nil {
		cmd.RunE = func(cmd *cobra.Command, args []string) error {
			return g.explain(runE(cmd, args))
		}
	}
	for _, sub := range cmd.Commands() {
		explainErrors(sub, g)
	}
}

func (g *globals) explain(err error) error {
	var apiErr *api.Error
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusUnauthorized && apiErr.Code == "unauthorized" && g.tokenSource != tokenNone {
		return &sessionRejectedError{source: g.tokenSource, server: g.serverURL(), cause: err}
	}
	return nextStep(err)
}

// nextStep adds what to do to the refusals any command can meet: a write
// that grows an organization while organizations are off, and an
// organization's door, which
// refuses a session or token its policy does not accept. A command's own
// hint, when it has one, is kept as it is.
func nextStep(err error) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) || errorHints(err) != nil {
		return err
	}
	org, _ := apiErr.Params["organizationName"].(string)
	if org == "" {
		org, _ = apiErr.Params["organizationSlug"].(string)
	}
	if org == "" {
		org = "the organization"
	}
	org = ui.Clean(org)
	switch apiErr.Code {
	case api.ErrOrgsDisabled:
		return withHint(err,
			"Organizations are turned off on this instance; whoever runs the server turns them on by setting HEARTHKEY_ORGANIZATIONS=true.",
			"While they are off, everything that exists keeps working and can be removed or moved out, but nothing new is added.")
	case api.ErrMFARequiredByOrganization:
		return withHint(err,
			org+" requires two-step verification of you, and this session signed in without it.",
			"Set up an authenticator with `hk account mfa totp enable` if you have none, then sign in again with it (`hk login`). Your session still works outside "+org+".")
	case api.ErrOrganizationSessionExpired:
		return withHint(err,
			org+" limits how old a session may be when acting in it, and this one is older.",
			"Sign in again (`hk login`) to act there; your session still works outside "+org+".")
	case api.ErrOrganizationTokenExpired:
		return withHint(err,
			org+" limits how old an identity token may be when acting in it, and this one is older.",
			"Log the identity in again: run the command again with HEARTHKEY_CLIENT_ID and HEARTHKEY_CLIENT_SECRET, or restart the service that holds the token.")
	}
	return err
}

// load reads both config files and opens the credential store. A token left
// in the user config by an older release is moved into the store.
func (g *globals) load(cmd *cobra.Command) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	g.cfg = cfg
	g.errOut = cmd.ErrOrStderr()
	if raw := os.Getenv("HEARTHKEY_REQUIRE_TLS"); raw != "" && !cmd.Flags().Changed("require-tls") {
		v, err := strconv.ParseBool(raw)
		if err != nil {
			return fmt.Errorf("HEARTHKEY_REQUIRE_TLS must be true or false, got %q", raw)
		}
		g.requireTLS = v
	}
	// A working directory that cannot be read (deleted under the shell, say)
	// means .hearthkey.json cannot be looked for; say so rather than quietly
	// falling through to the user config. A local file owned by someone else
	// is not read, and neither is any above it: it would choose the server,
	// the project, the environment and the folders, and anyone with an
	// account on the machine can plant one in /tmp or a shared parent. The
	// caller's own files below it still count.
	var notOwned *config.NotOwnedError
	if wd, err := os.Getwd(); err != nil {
		_, _ = fmt.Fprintln(g.errOut, ui.Fail.Render("Warning:")+" cannot read the working directory ("+err.Error()+"); skipping .hearthkey.json")
	} else if g.local, g.localFrom, err = config.FindLocal(wd); errors.As(err, &notOwned) {
		_, _ = fmt.Fprintln(g.errOut, ui.Fail.Render("Warning:")+" ignoring "+notOwned.Path+" and any "+config.LocalFile+" above it: it is owned by another user (uid "+strconv.Itoa(notOwned.UID)+"). Set --server, HEARTHKEY_SERVER, --project or HEARTHKEY_PROJECT to use its settings.")
	} else if err != nil {
		return err
	}
	backend, err := creds.ParseBackend(cfg.Credentials)
	if err != nil {
		return fmt.Errorf("config file: %w", err)
	}
	if g.store, err = creds.New(backend); err != nil {
		return err
	}
	if cfg.Token != "" {
		server := cfg.Server
		if server == "" {
			server = config.DefaultServer
		}
		if _, err := g.store.Set(server, cfg.Token); err != nil {
			return fmt.Errorf("move token out of the config file: %w", err)
		}
		g.cfg.Token = ""
		if err := config.Save(g.cfg); err != nil {
			return err
		}
		_, _ = fmt.Fprintln(cmd.ErrOrStderr(), ui.Muted.Render("moved the session token out of the config file into the credential store"))
	}
	return nil
}

// serverURL resolves the server in precedence order: flag, environment,
// local file, user config, default.
func (g *globals) serverURL() string {
	url, _ := g.serverSource()
	return url
}

// serverSource is serverURL plus where the value came from, for config show.
func (g *globals) serverSource() (string, string) {
	url, source, _ := g.serverOrigin()
	return url, source
}

// serverOrigin is serverSource plus which layer answered.
func (g *globals) serverOrigin() (url, source string, fromLocalFile bool) {
	if g.server != "" {
		return g.server, "--server", false
	}
	if s := os.Getenv("HEARTHKEY_SERVER"); s != "" {
		return s, "HEARTHKEY_SERVER", false
	}
	if g.local.Server != "" {
		return g.local.Server, g.localFrom.Server, true
	}
	if g.cfg.Server != "" {
		p, _ := config.Path()
		return g.cfg.Server, p, false
	}
	return config.DefaultServer, "default", false
}

// allowCredential decides whether a credential may go to the resolved
// server, and warns or refuses about the transport on the way.
//
// A credential that did not come out of the credential store (HEARTHKEY_TOKEN,
// a machine identity, a password) is sent only to a server named by the
// flag, the environment or the user config, never one from a local file:
// the file ships with the code, so a pull request or a cloned repository
// could otherwise point it at a server that collects whatever CI or a
// developer has exported. Stored sessions need no such rule, since the
// store keys them by server and a token for one server never reaches
// another. what names the credential, as the subject of a clause, for the
// error.
func (g *globals) allowCredential(what string) error {
	url, source, fromLocalFile := g.serverOrigin()
	if fromLocalFile {
		return fmt.Errorf("a credential from outside the credential store is only sent to a server named by --server, HEARTHKEY_SERVER or the user config (hk config set server URL); %s, but the server %s comes from %s", what, url, source)
	}
	return g.checkTransport(url)
}

// checkTransport warns once per run when credentials are about to travel
// over plain HTTP to anything but loopback, or refuses when TLS is required.
func (g *globals) checkTransport(server string) error {
	u, err := url.Parse(server)
	if err != nil || u.Scheme != "http" || isLoopback(u.Hostname()) {
		return nil
	}
	if g.requireTLS || g.cfg.RequireTLS {
		return fmt.Errorf("refusing to send credentials to %s over plain HTTP: TLS is required (--require-tls, HEARTHKEY_REQUIRE_TLS or requireTls in the config file)", server)
	}
	if !g.warnedPlainHTTP && g.errOut != nil {
		g.warnedPlainHTTP = true
		_, _ = fmt.Fprintln(g.errOut, ui.Fail.Render("Warning:")+" sending credentials to "+server+" over plain HTTP; anyone on the network path can read them. Use https, or --require-tls to refuse.")
	}
	return nil
}

// isLoopback reports whether host is the local machine: localhost or a
// loopback address. A variable so tests can reach the plain-HTTP paths with
// a server on 127.0.0.1.
var isLoopback = func(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// token is the credential for the resolved server, in order: HEARTHKEY_TOKEN
// for CI and scripts, a machine identity's HEARTHKEY_CLIENT_ID and
// HEARTHKEY_CLIENT_SECRET (exchanged for a one-hour token, the path a
// container takes), the stored session, then a machine identity stored by
// "hk login --client-id" (exchanged the same way, the path a host takes).
func (g *globals) token(ctx context.Context) (string, error) {
	if t := os.Getenv("HEARTHKEY_TOKEN"); t != "" {
		if err := g.allowCredential("HEARTHKEY_TOKEN is set"); err != nil {
			return "", err
		}
		g.tokenSource = tokenFromEnv
		return t, nil
	}
	if id, secret := identityCredentials(); id != "" || secret != "" {
		if id == "" || secret == "" {
			return "", errors.New("set both HEARTHKEY_CLIENT_ID and HEARTHKEY_CLIENT_SECRET, or neither")
		}
		if err := g.allowCredential("HEARTHKEY_CLIENT_ID and HEARTHKEY_CLIENT_SECRET are set"); err != nil {
			return "", err
		}
		if g.identityToken == "" {
			tok, err := api.New(g.serverURL(), "").IdentityLogin(ctx, id, secret)
			if err != nil {
				return "", fmt.Errorf("identity login: %w", err)
			}
			g.identityToken = tok.AccessToken
		}
		g.tokenSource = tokenFromIdentity
		return g.identityToken, nil
	}
	server := g.serverURL()
	tok, err := g.store.Get(server)
	if err != nil || tok != "" {
		if err == nil {
			if err = g.checkTransport(server); err == nil {
				g.tokenSource = tokenFromStore
			}
		}
		return tok, err
	}
	id, ok, err := g.store.GetIdentity(server)
	if err != nil || !ok {
		return "", err
	}
	// The store keys the identity by server, so its secret only ever goes
	// back to the server it was logged in to, as a stored session does.
	if err := g.checkTransport(server); err != nil {
		return "", err
	}
	if g.identityToken == "" {
		t, err := api.New(server, "").IdentityLogin(ctx, id.ClientID, id.ClientSecret)
		if err != nil {
			return "", withHint(fmt.Errorf("identity login with the machine identity stored for %s: %w", ui.Clean(server), err),
				"If its client secret was rotated, log it in again with `hk login --server "+ui.Clean(server)+" --client-id "+ui.Clean(id.ClientID)+" --client-secret-stdin`")
		}
		g.identityToken = t.AccessToken
	}
	g.tokenSource = tokenFromStoredIdentity
	return g.identityToken, nil
}

// identityCredentials reads the machine-identity variables.
func identityCredentials() (id, secret string) {
	return os.Getenv("HEARTHKEY_CLIENT_ID"), os.Getenv("HEARTHKEY_CLIENT_SECRET")
}

// client builds an API client for the resolved server. A credential store
// that cannot be read is reported rather than silently treated as logged out.
func (g *globals) client(ctx context.Context) (*api.Client, error) {
	token, err := g.token(ctx)
	if err != nil {
		return nil, err
	}
	return api.New(g.serverURL(), token), nil
}

// saveSession stores the token for the server it belongs to, in place of
// any machine identity stored for it, then does what stored does.
func (g *globals) saveSession(cmd *cobra.Command, sess api.Session) error {
	loc, err := g.store.Set(g.serverURL(), sess.Token)
	if err != nil {
		return err
	}
	return g.stored(cmd, loc, "the session token was")
}

// stored follows a login's write to the credential store. It makes the
// server the default when none was set, and warns when what (the subject
// of the sentence, with its verb) had to go to the credentials file
// because no keyring was available, unless the user has chosen the file
// backend explicitly.
func (g *globals) stored(cmd *cobra.Command, loc creds.Location, what string) error {
	if g.cfg.Server == "" {
		g.cfg.Server = g.serverURL()
		if err := config.Save(g.cfg); err != nil {
			return err
		}
	}
	if loc == creds.InFile && g.store.Backend() != creds.File {
		out := cmd.ErrOrStderr()
		_, _ = fmt.Fprintln(out, ui.Fail.Render("Warning:")+" no system keyring is available, so "+what+" written to")
		_, _ = fmt.Fprintln(out, "  "+g.store.Path()+" (readable only by you).")
		_, _ = fmt.Fprintln(out, "  To accept this and silence the warning: "+ui.Title.Render("hk config set credentials file"))
	}
	return nil
}

// defaultServerHint follows a login to a server that only --server or
// HEARTHKEY_SERVER named. saveSession makes a server the default only when
// there is none, so if another server is already the default, a command
// that names no server will not use the session just stored. Say so on
// standard error, and how to change it.
func (g *globals) defaultServerHint(cmd *cobra.Command) {
	server, source := g.serverSource()
	if source != "--server" && source != "HEARTHKEY_SERVER" {
		return
	}
	without := "--server"
	if source == "HEARTHKEY_SERVER" {
		without = "--server or HEARTHKEY_SERVER"
	}
	var note, change string
	if g.local.Server != "" {
		if creds.Key(g.local.Server) == creds.Key(server) {
			return
		}
		note = fmt.Sprintf("Note: commands in this directory without %s still go to %s, set in %s.",
			without, ui.Clean(g.local.Server), ui.Clean(g.localFrom.Server))
		change = "  To use " + ui.Clean(server) + " here instead: " + ui.Title.Render("hk config set server "+ui.Clean(server)+" --local")
	} else {
		if g.cfg.Server == "" || creds.Key(g.cfg.Server) == creds.Key(server) {
			return
		}
		path, _ := config.Path()
		note = fmt.Sprintf("Note: commands without %s still go to %s, the default in %s.",
			without, ui.Clean(g.cfg.Server), ui.Clean(path))
		change = "  To make " + ui.Clean(server) + " the default: " + ui.Title.Render("hk config set server "+ui.Clean(server)) +
			" (with --local, for this directory only)"
	}
	out := cmd.ErrOrStderr()
	_, _ = fmt.Fprintln(out, note)
	_, _ = fmt.Fprintln(out, change)
}

func (g *globals) json() bool { return g.output == "json" }
