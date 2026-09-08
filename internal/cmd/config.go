package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/config"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newConfigCmd(g *globals) *cobra.Command {
	cfgCmd := &cobra.Command{
		Use:   "config",
		Short: "Read and write the CLI config file",
	}

	cfgCmd.AddCommand(&cobra.Command{
		Use:   "path",
		Short: "Print the config file location",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := config.Path()
			if err != nil {
				return err
			}
			cmd.Println(p)
			return nil
		},
	})

	cfgCmd.AddCommand(&cobra.Command{
		Use:   "show",
		Short: "Print the effective configuration",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			token := ""
			if g.cfg.Token != "" {
				token = "(set)"
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]string{"server": g.serverURL(), "token": token})
			}
			cmd.Print(ui.KeyValues([][2]string{
				{"server", g.serverURL()},
				{"token", token},
			}))
			return nil
		},
	})

	cfgCmd.AddCommand(&cobra.Command{
		Use:   "set <key> <value>",
		Short: "Set a config value (keys: server, token)",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			key, value := args[0], args[1]
			switch key {
			case "server":
				g.cfg.Server = value
			case "token":
				g.cfg.Token = value
			default:
				return fmt.Errorf("unknown key %q (expected server or token)", key)
			}
			if err := config.Save(g.cfg); err != nil {
				return err
			}
			ui.Successf(cmd.OutOrStdout(), "%s updated", key)
			return nil
		},
	})

	return cfgCmd
}
