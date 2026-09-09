// Package cmd defines the cobra command tree.
package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/config"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

// globals are the persistent flags every subcommand can read.
type globals struct {
	server  string
	output  string
	noColor bool

	cfg config.Config
}

// New builds the root command.
func New() *cobra.Command {
	g := &globals{}

	root := &cobra.Command{
		Use:   "hearthkey",
		Short: "Secrets management you run at home",
		Long: `Hearthkey is a self-hosted secrets manager. This CLI talks to a Hearthkey
server; point it at yours with --server, HEARTHKEY_SERVER, or "hearthkey config set server URL".

Installed as both "hearthkey" and the short alias "hk".`,
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(_ *cobra.Command, _ []string) error {
			if g.noColor {
				ui.DisableColor()
			}
			switch g.output {
			case "text", "json":
			default:
				return fmt.Errorf("--output must be text or json, got %q", g.output)
			}
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			g.cfg = cfg
			return nil
		},
	}

	pf := root.PersistentFlags()
	pf.StringVar(&g.server, "server", "", "server URL (overrides HEARTHKEY_SERVER and the config file)")
	pf.StringVarP(&g.output, "output", "o", "text", "output format: text or json")
	pf.BoolVar(&g.noColor, "no-color", false, "disable colored output")

	root.AddCommand(
		newSetupCmd(g),
		newLoginCmd(g),
		newLogoutCmd(g),
		newWhoamiCmd(g),
		newSecretsCmd(g),
		newStatusCmd(g),
		newConfigCmd(g),
		newVersionCmd(g),
	)
	return root
}

// serverURL resolves the server in precedence order: flag, env, config file, default.
func (g *globals) serverURL() string {
	if g.server != "" {
		return g.server
	}
	if s := os.Getenv("HEARTHKEY_SERVER"); s != "" {
		return s
	}
	if g.cfg.Server != "" {
		return g.cfg.Server
	}
	return config.DefaultServer
}

func (g *globals) client() *api.Client {
	return api.New(g.serverURL(), g.cfg.Token)
}

func (g *globals) json() bool { return g.output == "json" }
