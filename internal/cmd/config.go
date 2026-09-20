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
			local := g.localPath
			if local == "" {
				local = ui.Dim("none found")
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]string{
					"config": p, "localFile": g.localPath, "credentials": g.credentialsLocation(),
				})
			}
			cmd.Print(ui.KeyValues([][2]string{
				{"config", p},
				{"local file", local},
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
			// The project and environment are shown as the layers below the
			// flags answer them; the single-membership fallback is not used
			// here, since "config show" describes settings and makes no
			// request of its own.
			project, hasProject := g.localProject(nil)
			environment, envSource := g.localEnvironment(nil)
			if g.json() {
				out := map[string]any{
					"server": server, "serverSource": source,
					"credentials": string(g.store.Backend()), "credentialsLocation": g.credentialsLocation(),
					"loggedIn": token != "", "localFile": g.localPath, "hideValues": g.cfg.HideValues,
					"requireTls":  g.requireTLS || g.cfg.RequireTLS,
					"environment": environment, "environmentSource": envSource,
				}
				if hasProject {
					out["project"], out["projectSource"] = project.label, project.source
				} else {
					out["project"], out["projectSource"] = "", ""
				}
				return ui.JSON(cmd.OutOrStdout(), out)
			}
			cmd.Print(ui.KeyValues([][2]string{
				{"server", server + " (from " + source + ")"},
				{"session", tokenState},
				{"project", withSource(project.label, project.source)},
				{"environment", withSource(environment, envSource)},
				{"credentials", string(g.store.Backend()) + " (" + g.credentialsLocation() + ")"},
				{"hide-values", strconv.FormatBool(g.cfg.HideValues)},
				{"require-tls", strconv.FormatBool(g.requireTLS || g.cfg.RequireTLS)},
			}))
			return nil
		},
	})

	var local bool
	set := &cobra.Command{
		Use:   "set <key> <value>",
		Short: "Set a value (keys: server, project, environment, credentials, hide-values, require-tls)",
		Long: `Keys:
  server       the server URL.
  project      the project commands act in, a slug or an id.
  environment  the environment slug commands act in.
  credentials  where session tokens are kept: auto, keyring or file.
  hide-values  true or false: leave values out of "hk secrets" listings.
  require-tls  true or false: refuse, rather than warn, to send credentials
               over plain HTTP to anything but loopback.

server, project and environment take --local, which writes them to
.hearthkey.json in the current directory (or the one already found above it)
so they travel with the code; the rest are personal and always go in the
user config.`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			key, value := args[0], args[1]
			personal := func() error {
				if local {
					return fmt.Errorf("%s is a personal setting; it cannot go in %s", key, config.LocalFile)
				}
				return nil
			}
			switch key {
			case "server":
				if local {
					g.local.Server = value
					return g.saveLocal(cmd, key)
				}
				g.cfg.Server = value
			case "project":
				if local {
					// The id is the file's way of surviving a rename; it
					// belongs to whichever project the slug named, so a new
					// slug clears it.
					g.local.Project, g.local.ProjectID = value, ""
					return g.saveLocal(cmd, key)
				}
				// A plain slug entered by hand does not carry an id; a stale
				// one from an earlier "hk projects use" would otherwise win
				// resolution (localProject prefers an id when one is set).
				g.cfg.Project, g.cfg.ProjectID = value, ""
			case "environment":
				if local {
					g.local.Environment = value
					return g.saveLocal(cmd, key)
				}
				g.cfg.Environment = value
			case "credentials":
				if err := personal(); err != nil {
					return err
				}
				backend, err := creds.ParseBackend(value)
				if err != nil {
					return err
				}
				g.cfg.Credentials = string(backend)
			case "hide-values":
				if err := personal(); err != nil {
					return err
				}
				hide, err := strconv.ParseBool(value)
				if err != nil {
					return fmt.Errorf("hide-values must be true or false, got %q", value)
				}
				g.cfg.HideValues = hide
			case "require-tls":
				if err := personal(); err != nil {
					return err
				}
				require, err := strconv.ParseBool(value)
				if err != nil {
					return fmt.Errorf("require-tls must be true or false, got %q", value)
				}
				g.cfg.RequireTLS = require
			default:
				return fmt.Errorf("unknown key %q (expected server, project, environment, credentials, hide-values or require-tls)", key)
			}
			if err := config.Save(g.cfg); err != nil {
				return err
			}
			ui.Successf(cmd.OutOrStdout(), "%s updated", key)
			return nil
		},
	}
	set.Flags().BoolVar(&local, "local", false, "write to .hearthkey.json instead of the user config")
	cfgCmd.AddCommand(set)

	return cfgCmd
}

// localFilePath is where .hearthkey.json belongs: the one already found
// above the working directory, or a new one in the working directory itself.
func (g *globals) localFilePath() (string, error) {
	if g.localPath != "" {
		return g.localPath, nil
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return filepath.Join(wd, config.LocalFile), nil
}

// saveLocal writes .hearthkey.json, creating it in the working directory
// when the search upwards found none.
func (g *globals) saveLocal(cmd *cobra.Command, key string) error {
	path, err := g.localFilePath()
	if err != nil {
		return err
	}
	if err := config.SaveLocal(path, g.local); err != nil {
		return err
	}
	ui.Successf(cmd.OutOrStdout(), "%s set in %s", key, path)
	return nil
}

// withSource renders a resolved value with the layer that answered, or a
// muted placeholder when no layer did.
func withSource(value, source string) string {
	if value == "" {
		return ui.Dim("not set")
	}
	return value + " (from " + source + ")"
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
