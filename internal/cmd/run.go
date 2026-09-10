package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/export"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

var errNotLoggedIn = errors.New("not logged in; run \"hk login\", or set HEARTHKEY_CLIENT_ID and HEARTHKEY_CLIENT_SECRET for a machine identity")

func newRunCmd(g *globals) *cobra.Command {
	var prefixes []string
	cmd := &cobra.Command{
		Use:   "run [--prefix P]... -- COMMAND [ARGS...]",
		Short: "Start a command with secrets in its environment",
		Long: `Fetches every readable secret under the --prefix values in one call, maps
each key to a variable name, and replaces itself with COMMAND so signals and
the exit code pass straight through. The process sees the secrets and
nothing else from the store; the variables never touch a disk.

A key becomes a variable by dropping the prefix that matched it and turning
any remaining / . or - into _: with --prefix jellyfin/, jellyfin/DB_PASSWORD
is DB_PASSWORD. Without a prefix it would be jellyfin_DB_PASSWORD. Two keys
that would share a name are an error, not a coin toss.

In a container, set HEARTHKEY_SERVER, HEARTHKEY_CLIENT_ID and
HEARTHKEY_CLIENT_SECRET and make hk run the entrypoint:

  ENTRYPOINT ["hk", "run", "--prefix", "jellyfin/", "--prefix", "shared/", "--", "/jellyfin/jellyfin"]

On a workstation it uses your session, so it can wrap anything that reads
its environment: hk run --prefix jellyfin/ -- docker compose up -d jellyfin`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			vars, err := g.fetchVars(cmd.Context(), prefixes)
			if err != nil {
				return err
			}
			if len(vars) == 0 {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), ui.Fail.Render("Warning:")+" no secrets matched; starting the command without any")
			}
			path, err := exec.LookPath(args[0])
			if err != nil {
				return err
			}
			return runProcess(path, args, export.Environ(os.Environ(), vars))
		},
	}
	// The first positional argument ends hk's own flags, so a "--" is not
	// required to pass flags to the command.
	cmd.Flags().SetInterspersed(false)
	cmd.Flags().StringArrayVar(&prefixes, "prefix", nil, "only keys under this prefix, which is stripped from the variable name (repeatable)")
	return cmd
}
