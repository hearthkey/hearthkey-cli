// Package cmd defines the cobra command tree.
package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/config"
	"github.com/hearthkey/hearthkey-cli/internal/creds"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

// globals are the persistent flags every subcommand can read, plus the
// resolved configuration.
type globals struct {
	server  string
	output  string
	noColor bool

	cfg         config.Config
	project     config.Project
	projectPath string
	store       *creds.Store
	// identityToken caches the token from a client-credential login so one
	// command logs in at most once.
	identityToken string
}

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
	pf.StringVarP(&g.output, "output", "o", "text", "output format: text or json")
	pf.BoolVar(&g.noColor, "no-color", false, "disable colored output")

	root.AddCommand(
		newInitCmd(g),
		newLoginCmd(g),
		newLogoutCmd(g),
		newWhoamiCmd(g),
		newSecretsCmd(g),
		newIdentitiesCmd(g),
		newRunCmd(g),
		newExportCmd(g),
		newStatusCmd(g),
		newConfigCmd(g),
		newVersionCmd(g),
	)
	return root
}

// load reads both config files and opens the credential store. A token left
// in the user config by an older release is moved into the store.
func (g *globals) load(cmd *cobra.Command) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	g.cfg = cfg
	wd, err := os.Getwd()
	if err == nil {
		if g.project, g.projectPath, err = config.FindProject(wd); err != nil {
			return err
		}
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
// project file, user config, default.
func (g *globals) serverURL() string {
	url, _ := g.serverSource()
	return url
}

// serverSource is serverURL plus where the value came from, for config show.
func (g *globals) serverSource() (string, string) {
	if g.server != "" {
		return g.server, "--server"
	}
	if s := os.Getenv("HEARTHKEY_SERVER"); s != "" {
		return s, "HEARTHKEY_SERVER"
	}
	if g.project.Server != "" {
		return g.project.Server, g.projectPath
	}
	if g.cfg.Server != "" {
		p, _ := config.Path()
		return g.cfg.Server, p
	}
	return config.DefaultServer, "default"
}

// token is the credential for the resolved server, in order: HEARTHKEY_TOKEN
// for CI and scripts, a machine identity's HEARTHKEY_CLIENT_ID and
// HEARTHKEY_CLIENT_SECRET (exchanged for a one-hour token, the path a
// container takes), otherwise the stored session.
func (g *globals) token(ctx context.Context) (string, error) {
	if t := os.Getenv("HEARTHKEY_TOKEN"); t != "" {
		return t, nil
	}
	if id, secret := os.Getenv("HEARTHKEY_CLIENT_ID"), os.Getenv("HEARTHKEY_CLIENT_SECRET"); id != "" || secret != "" {
		if id == "" || secret == "" {
			return "", errors.New("set both HEARTHKEY_CLIENT_ID and HEARTHKEY_CLIENT_SECRET, or neither")
		}
		if g.identityToken == "" {
			tok, err := api.New(g.serverURL(), "").IdentityLogin(ctx, id, secret)
			if err != nil {
				return "", fmt.Errorf("identity login: %w", err)
			}
			g.identityToken = tok.AccessToken
		}
		return g.identityToken, nil
	}
	return g.store.Get(g.serverURL())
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

// saveSession stores the token for the server it belongs to and makes that
// server the default when none was set. It warns when the token had to go to
// the credentials file because no keyring was available, unless the user has
// chosen the file backend explicitly.
func (g *globals) saveSession(cmd *cobra.Command, sess api.Session) error {
	server := g.serverURL()
	loc, err := g.store.Set(server, sess.Token)
	if err != nil {
		return err
	}
	if g.cfg.Server == "" {
		g.cfg.Server = server
		if err := config.Save(g.cfg); err != nil {
			return err
		}
	}
	if loc == creds.InFile && g.store.Backend() != creds.File {
		out := cmd.ErrOrStderr()
		_, _ = fmt.Fprintln(out, ui.Fail.Render("Warning:")+" no system keyring is available, so the session token was written to")
		_, _ = fmt.Fprintln(out, "  "+g.store.Path()+" (readable only by you).")
		_, _ = fmt.Fprintln(out, "  To accept this and silence the warning: "+ui.Title.Render("hk config set credentials file"))
	}
	return nil
}

func (g *globals) json() bool { return g.output == "json" }
