package cmd

import (
	"bufio"
	"errors"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newInstanceLicenseSetCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "set (KEY | -)",
		Short: "Install a licence key; the server checks it in at once",
		Long: `Installs the key and checks it in with the licence service straight away,
which binds it to this instance. "-" reads the key from standard input,
which keeps it out of the process list and shell history.`,
		Example: `  hk instance license set - < hearthkey.license`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			key := args[0]
			if key == "-" {
				line, err := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
				if err != nil && line == "" {
					return errors.New("no key on standard input")
				}
				key = line
			}
			key = strings.TrimSpace(key)
			if key == "" {
				return errors.New("the licence key is empty")
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			l, err := client.SetLicense(cmd.Context(), key)
			if err != nil {
				return licenseHint(err)
			}
			if !g.json() {
				ui.Successf(cmd.OutOrStdout(), "installed the licence")
			}
			return printLicense(cmd, g, l)
		},
	}
}
