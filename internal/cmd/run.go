package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/export"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

var errNotLoggedIn = errors.New("not logged in; run \"hk login\", or set HEARTHKEY_CLIENT_ID and HEARTHKEY_CLIENT_SECRET for a machine identity")

func newRunCmd(g *globals) *cobra.Command {
	var prefixes []string
	var passCredentials bool
	cmd := &cobra.Command{
		Use:   "run [--prefix P]... [--pass-credentials] -- COMMAND [ARGS...]",
		Short: "Start a command with secrets in its environment",
		Long: `Fetches every readable secret under the --prefix values in one call, maps
each key to a variable name, and replaces itself with COMMAND so signals and
the exit code pass straight through. The process sees the secrets and
nothing else from the store; the variables never touch a disk. hk's own
credentials (HEARTHKEY_TOKEN, HEARTHKEY_CLIENT_ID, HEARTHKEY_CLIENT_SECRET)
are removed from the command's environment unless --pass-credentials is set,
for a command that needs to run hk itself.

A key becomes a variable by dropping the prefix that matched it and turning
any remaining / . or - into _: with --prefix jellyfin/, jellyfin/DB_PASSWORD
is DB_PASSWORD. Without a prefix it would be jellyfin_DB_PASSWORD. Two keys
that would share a name are an error, not a coin toss. A name that would
change how the command loads code (PATH, LD_*, DYLD_*, BASH_ENV, PYTHONPATH,
NODE_OPTIONS and the like) is an error too, whatever server it came from; a
name that belongs to the session (HOME, USER, TERM, SHELL, XDG_*, LC_*) is
left out with a warning and the rest are injected.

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
			env := os.Environ()
			if !passCredentials {
				env = withoutCredentials(env)
			}
			return runProcess(path, args, export.Environ(env, vars))
		},
	}
	// The first positional argument ends hk's own flags, so a "--" is not
	// required to pass flags to the command.
	cmd.Flags().SetInterspersed(false)
	cmd.Flags().StringArrayVar(&prefixes, "prefix", nil, "only keys under this prefix, which is stripped from the variable name (repeatable)")
	cmd.Flags().BoolVar(&passCredentials, "pass-credentials", false, "keep hk's own HEARTHKEY_TOKEN, HEARTHKEY_CLIENT_ID and HEARTHKEY_CLIENT_SECRET in the command's environment")
	return cmd
}

// credentialVars are hk's own credentials. They fetch the secrets; the
// command that receives the secrets has no business seeing them too.
var credentialVars = map[string]bool{
	"HEARTHKEY_TOKEN":         true,
	"HEARTHKEY_CLIENT_ID":     true,
	"HEARTHKEY_CLIENT_SECRET": true,
}

// withoutCredentials returns env without hk's credential variables.
func withoutCredentials(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if name, _, _ := strings.Cut(kv, "="); !credentialVars[name] {
			out = append(out, kv)
		}
	}
	return out
}
