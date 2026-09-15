package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/config"
	"github.com/hearthkey/hearthkey-cli/internal/creds"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newConfigCmd(g *globals) *cobra.Command {
	cfgCmd := &cobra.Command{
		Use:   "config",
		Short: "Read and write the config files",
		Long: `Settings come from, in order: flags, HEARTHKEY_* variables, a .hearthkey.json
found in the working directory or a parent (commit it with your code), and
the user config file. Session tokens are kept apart from all of these, in the
system keyring or ~/.hearthkey/credentials.

A credential from outside the credential store (HEARTHKEY_TOKEN, a machine
identity, a password) is only sent to a server named by --server,
HEARTHKEY_SERVER or the user config, never one from .hearthkey.json.`,
	}

	cfgCmd.AddCommand(&cobra.Command{
		Use:   "path",
		Short: "Print where settings and credentials are stored",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := config.Path()
			if err != nil {
				return err
			}
			project := g.projectPath
			if project == "" {
				project = ui.Muted.Render("none found")
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]string{
					"config": p, "project": g.projectPath, "credentials": g.credentialsLocation(),
				})
			}
			cmd.Print(ui.KeyValues([][2]string{
				{"config", p},
				{"project", project},
				{"credentials", g.credentialsLocation()},
			}))
			return nil
		},
	})

	cfgCmd.AddCommand(&cobra.Command{
		Use:   "show",
		Short: "Print the effective configuration and where each value comes from",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			server, source := g.serverSource()
			var token string
			tokenState := "not logged in"
			switch {
			case os.Getenv("HEARTHKEY_TOKEN") != "":
				token, tokenState = "env", "set (from HEARTHKEY_TOKEN)" //nolint:gosec // a label, not a credential
			case os.Getenv("HEARTHKEY_CLIENT_ID") != "" || os.Getenv("HEARTHKEY_CLIENT_SECRET") != "":
				// Reported without logging in; show is about configuration.
				token, tokenState = "identity", "machine identity (from HEARTHKEY_CLIENT_ID and HEARTHKEY_CLIENT_SECRET)" //nolint:gosec // a label, not a credential
			default:
				stored, err := g.store.Get(server)
				if err != nil {
					return err
				}
				if stored != "" {
					token, tokenState = stored, "set"
				}
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{
					"server": server, "serverSource": source,
					"credentials": string(g.store.Backend()), "credentialsLocation": g.credentialsLocation(),
					"loggedIn": token != "", "project": g.projectPath, "hideValues": g.cfg.HideValues,
					"requireTls": g.requireTLS || g.cfg.RequireTLS,
				})
			}
			cmd.Print(ui.KeyValues([][2]string{
				{"server", server + " " + ui.Muted.Render("from "+source)},
				{"session", tokenState},
				{"credentials", string(g.store.Backend()) + " " + ui.Muted.Render(g.credentialsLocation())},
				{"hide-values", strconv.FormatBool(g.cfg.HideValues)},
				{"require-tls", strconv.FormatBool(g.requireTLS || g.cfg.RequireTLS)},
			}))
			return nil
		},
	})

	var project bool
	set := &cobra.Command{
		Use:   "set <key> <value>",
		Short: "Set a value (keys: server, credentials, hide-values, require-tls)",
		Long: `Keys:
  server       the server URL. With --project it is written to .hearthkey.json
               in the current directory (or the one already found above it).
  credentials  where session tokens are kept: auto, keyring or file.
  hide-values  true or false: leave values out of "hk secrets" listings.
  require-tls  true or false: refuse, rather than warn, to send credentials
               over plain HTTP to anything but loopback.`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			key, value := args[0], args[1]
			switch key {
			case "server":
				if project {
					path := g.projectPath
					if path == "" {
						wd, err := os.Getwd()
						if err != nil {
							return err
						}
						path = filepath.Join(wd, config.ProjectFile)
					}
					g.project.Server = value
					if err := config.SaveProject(path, g.project); err != nil {
						return err
					}
					ui.Successf(cmd.OutOrStdout(), "server set in %s", path)
					return nil
				}
				g.cfg.Server = value
			case "credentials":
				if project {
					return fmt.Errorf("credentials is a personal setting; it cannot go in %s", config.ProjectFile)
				}
				backend, err := creds.ParseBackend(value)
				if err != nil {
					return err
				}
				g.cfg.Credentials = string(backend)
			case "hide-values":
				if project {
					return fmt.Errorf("hide-values is a personal setting; it cannot go in %s", config.ProjectFile)
				}
				hide, err := strconv.ParseBool(value)
				if err != nil {
					return fmt.Errorf("hide-values must be true or false, got %q", value)
				}
				g.cfg.HideValues = hide
			case "require-tls":
				if project {
					return fmt.Errorf("require-tls is a personal setting; it cannot go in %s", config.ProjectFile)
				}
				require, err := strconv.ParseBool(value)
				if err != nil {
					return fmt.Errorf("require-tls must be true or false, got %q", value)
				}
				g.cfg.RequireTLS = require
			default:
				return fmt.Errorf("unknown key %q (expected server, credentials, hide-values or require-tls)", key)
			}
			if err := config.Save(g.cfg); err != nil {
				return err
			}
			ui.Successf(cmd.OutOrStdout(), "%s updated", key)
			return nil
		},
	}
	set.Flags().BoolVar(&project, "project", false, "write to .hearthkey.json instead of the user config")
	cfgCmd.AddCommand(set)

	return cfgCmd
}

// credentialsLocation describes where tokens live for the current backend.
func (g *globals) credentialsLocation() string {
	switch g.store.Backend() {
	case creds.Keyring:
		return "system keyring"
	case creds.File:
		return g.store.Path()
	default:
		return "system keyring, else " + g.store.Path()
	}
}
