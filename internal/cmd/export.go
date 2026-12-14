package cmd

import (
	"bytes"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/atomicfile"
	"github.com/hearthkey/hearthkey-cli/internal/export"
)

func newExportCmd(g *globals) *cobra.Command {
	var ctxFlags contextFlags
	var sel pathFlags
	var format, output string
	cmd := &cobra.Command{
		Use:   "export [--path PATH]... [-r] [--format F] [--output FILE]",
		Short: "Write secrets as a dotenv, json, yaml, ini or shell file",
		Long: `The same fetch and variable naming as "hk run", written out for tools that
read a file instead of their environment, and the same folders: the --path
values, else "paths" in .hearthkey.json, else the root folder. A variable is named by the key
alone, whichever folder it came from, with any . or - turned into _.

Formats: dotenv (compose env_file and most frameworks), shell (for
eval "$(hk export --format shell)"), json, yaml, and ini (bare NAME = value
lines). Without --output the file goes to standard output; with it the file
is created with mode 0600 and replaced atomically, so a service never reads
a half-written one. Keep such files on tmpfs and rewrite them at every start.

Here --output names the file; the format comes from --format.`,
		Example: `  hk export --path /jellyfin --path /shared --output /run/hearthkey/jellyfin.env
  eval "$(hk export --path /dev -r --format shell)"`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			format = strings.ToLower(format)
			var buf bytes.Buffer
			if err := export.Write(&buf, format, nil); err != nil {
				return err // an unknown format fails before any fetch
			}
			buf.Reset()
			vars, err := g.fetchVars(cmd.Context(), &ctxFlags, &sel)
			if err != nil {
				return err
			}
			if err := export.Write(&buf, format, vars); err != nil {
				return err
			}
			if output == "" || output == "-" {
				_, err := cmd.OutOrStdout().Write(buf.Bytes())
				return err
			}
			return atomicfile.Write(output, buf.Bytes(), 0o600)
		},
	}
	ctxFlags.bind(cmd.Flags())
	sel.bindDefault(cmd.Flags(), "the paths in .hearthkey.json, else the root folder")
	cmd.Flags().StringVar(&format, "format", "dotenv", "output format: "+strings.Join(export.Formats, ", "))
	// Shadows the global --output/-o (text|json) on purpose: for export,
	// the output is a file and --format picks the format.
	cmd.Flags().StringVarP(&output, "output", "o", "", "write to this file (mode 0600, replaced atomically) instead of standard output")
	return cmd
}

// writeFileAtomic writes data to a temporary file beside path with mode 0600
// and renames it into place, so readers see the old file or the new one.
