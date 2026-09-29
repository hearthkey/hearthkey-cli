package cmd

import (
	"fmt"
	"os"

	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newSecretsGetCmd(g *globals, c *contextFlags) *cobra.Command {
	var version int
	cmd := &cobra.Command{
		Use:   "get ADDRESS",
		Short: "Print a secret's value and nothing else",
		Long: `Prints the value exactly, so it composes in shell: PASS=$(hk secrets get db/PASSWORD).
On a terminal a trailing newline is added and control characters are shown
as escapes such as \x1b, so a value cannot act on the terminal; piped or
redirected output is byte-exact. -o json prints the whole record including
who wrote the version and when.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			addr, err := parseAddress(args[0])
			if err != nil {
				return err
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			wc, err := g.resolveContext(cmd.Context(), client, c)
			if err != nil {
				return err
			}
			v, err := client.GetSecret(cmd.Context(), wc.scope, addr, version)
			if err != nil {
				return err
			}
			// A value the caller may not read is left out of the response;
			// printing nothing would look like an empty secret.
			if v.SecretValueHidden || v.Value == nil {
				return fmt.Errorf("you may see that %s exists but not read its value", addr)
			}
			out := cmd.OutOrStdout()
			if g.json() {
				return ui.JSON(out, v)
			}
			if f, ok := out.(*os.File); ok && term.IsTerminal(f.Fd()) {
				_, _ = fmt.Fprintln(out, ui.Escape(*v.Value))
			} else {
				_, _ = fmt.Fprint(out, *v.Value)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&version, "version", 0, "read this version instead of the current one")
	return cmd
}
