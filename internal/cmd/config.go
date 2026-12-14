package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/config"
	"github.com/hearthkey/hearthkey-cli/internal/creds"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newConfigCmd(g *globals) *cobra.Command {
	cfgCmd := &cobra.Command{
		Use:   "config",
		Short: "Read and write the config files",
		Long: `Settings come from, in order: flags, HEARTHKEY_* variables, the .hearthkey.json
files in the working directory and its parents (commit them with your code),
and the user config file. Every .hearthkey.json found is read and a nearer
one wins, so a file in a subdirectory names only what differs there.
Credentials are kept apart from all of these, in the system keyring or
~/.hearthkey/credentials.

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
			files := g.localFrom.Files
			local := strings.Join(files, ", ")
			if local == "" {
				local = ui.Dim("none found")
			}
			if g.json() {
				if files == nil {
					files = []string{}
				}
				return ui.JSON(cmd.OutOrStdout(), map[string]any{
					"config": p, "localFile": g.localFrom.Nearest(), "localFiles": files, "credentials": g.credentialsLocation(),
				})
			}
			label := "local file"
			if len(files) > 1 {
				label = "local files"
			}
			cmd.Print(ui.KeyValues([][2]string{
				{"config", p},
				{label, local},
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
					break
				}
				id, ok, err := g.store.GetIdentity(server)
				if err != nil {
					return err
				}
				if ok {
					token, tokenState = "identity", "machine identity "+id.ClientID+" (stored)" //nolint:gosec // a label, not a credential
				}
			}
			paths := g.local.Paths
			if paths == nil {
				paths = []string{}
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
					"loggedIn": token != "", "localFile": g.localFrom.Nearest(), "hideValues": g.cfg.HideValues,
					"requireTls":  g.requireTLS || g.cfg.RequireTLS,
					"environment": environment, "environmentSource": envSource,
					"paths": paths, "pathsSource": g.localFrom.Paths, "localFiles": g.localFrom.Files,
				}
				if g.localFrom.Files == nil {
					out["localFiles"] = []string{}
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
				{"paths", withSource(strings.Join(paths, " "), g.localFrom.Paths)},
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
		Short: "Set a value (keys: server, project, environment, paths, credentials, hide-values, require-tls)",
		Long: `Keys:
  server       the server URL.
  project      the project commands act in, a slug or an id.
  environment  the environment slug commands act in.
  paths        the folders "hk run" and "hk export" read when given no
               --path, one or more values, later ones winning a name;
               {host} stands for the machine's short hostname. --local only.
  credentials  where credentials are kept: auto, keyring or file.
  hide-values  true or false: leave values out of "hk secrets" listings.
  require-tls  true or false: refuse, rather than warn, to send credentials
               over plain HTTP to anything but loopback.

server, project, environment and paths take --local, which writes them to
the nearest .hearthkey.json (or a new one in the current directory) so they
travel with the code; the rest are personal and always go in the user
config.

  hk config set paths /smtp /mealie '/mealie/{host}' --local`,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 && args[0] == "paths" {
				return cobra.MinimumNArgs(2)(cmd, args)
			}
			return cobra.ExactArgs(2)(cmd, args)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			key, value := args[0], args[1]
			personal := func() error {
				if local {
					return fmt.Errorf("a personal setting like %s cannot go in %s", key, config.LocalFile)
				}
				return nil
			}
			switch key {
			case "server":
				if local {
					return g.setLocal(cmd, key, func(l *config.Local) { l.Server = value })
				}
				g.cfg.Server = value
			case "project":
				if local {
					// The id is the file's way of surviving a rename; it
					// belongs to whichever project the slug named, so a new
					// slug clears it.
					return g.setLocal(cmd, key, func(l *config.Local) { l.Project, l.ProjectID = value, "" })
				}
				// A plain slug entered by hand does not carry an id; a stale
				// one from an earlier "hk projects use" would otherwise win
				// resolution (localProject prefers an id when one is set).
				g.cfg.Project, g.cfg.ProjectID = value, ""
			case "environment":
				if local {
					return g.setLocal(cmd, key, func(l *config.Local) { l.Environment = value })
				}
				g.cfg.Environment = value
			case "paths":
				if !local {
					return fmt.Errorf("paths belong with the code: add --local to write them to %s", config.LocalFile)
				}
				paths := make([]string, 0, len(args)-1)
				for _, raw := range args[1:] {
					path, err := cleanFolderPath(raw)
					if err != nil {
						return err
					}
					paths = append(paths, path)
				}
				return g.setLocal(cmd, key, func(l *config.Local) { l.Paths = paths })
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
				return fmt.Errorf("unknown key %q (expected server, project, environment, paths, credentials, hide-values or require-tls)", key)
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

// localFilePath is where a setting written with --local goes: the nearest
// .hearthkey.json found, or a new one in the working directory when the
// search upwards found none.
func (g *globals) localFilePath() (string, error) {
	if p := g.localFrom.Nearest(); p != "" {
		return p, nil
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return filepath.Join(wd, config.LocalFile), nil
}

// updateLocal applies change to the file localFilePath names. It reads that
// file on its own rather than writing the merged settings back, so nothing
// from the files above it is copied down into it.
func (g *globals) updateLocal(change func(*config.Local)) (string, error) {
	path, err := g.localFilePath()
	if err != nil {
		return "", err
	}
	local, err := config.LoadLocal(path)
	if err != nil {
		return "", err
	}
	change(&local)
	return path, config.SaveLocal(path, local)
}

// setLocal is updateLocal for "hk config set --local", which says where the
// key went.
func (g *globals) setLocal(cmd *cobra.Command, key string, change func(*config.Local)) error {
	path, err := g.updateLocal(change)
	if err != nil {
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
