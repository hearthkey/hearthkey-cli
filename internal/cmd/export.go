package cmd

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/export"
)

func newExportCmd(g *globals) *cobra.Command {
	var prefixes []string
	var format, output string
	cmd := &cobra.Command{
		Use:   "export [--prefix P]... [--format F] [--output FILE]",
		Short: "Write secrets as a dotenv, json, yaml, ini or shell file",
		Long: `The same fetch and variable naming as "hk run", written out for tools that
read a file instead of their environment. Keys become variable names the
same way: the matching --prefix is dropped and / . - become _.

Formats: dotenv (compose env_file and most frameworks), shell (for
eval "$(hk export --format shell)"), json, yaml, and ini (bare NAME = value
lines). Without --output the file goes to standard output; with it the file
is created with mode 0600 and replaced atomically, so a service never reads
a half-written one. Keep such files on tmpfs and rewrite them at every start.

Here --output names the file; the format comes from --format.`,
		Example: `  hk export --prefix jellyfin/ --prefix shared/ --output /run/hearthkey/jellyfin.env
  eval "$(hk export --prefix dev/ --format shell)"`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			format = strings.ToLower(format)
			var buf bytes.Buffer
			if err := export.Write(&buf, format, nil); err != nil {
				return err // an unknown format fails before any fetch
			}
			buf.Reset()
			vars, err := g.fetchVars(cmd.Context(), prefixes)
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
			return writeFileAtomic(output, buf.Bytes())
		},
	}
	cmd.Flags().StringArrayVar(&prefixes, "prefix", nil, "only keys under this prefix, which is stripped from the variable name (repeatable)")
	cmd.Flags().StringVar(&format, "format", "dotenv", "output format: "+strings.Join(export.Formats, ", "))
	// Shadows the global --output/-o (text|json) on purpose: for export,
	// the output is a file and --format picks the format.
	cmd.Flags().StringVarP(&output, "output", "o", "", "write to this file (mode 0600, replaced atomically) instead of standard output")
	return cmd
}

// writeFileAtomic writes data to a temporary file beside path with mode 0600
// and renames it into place, so readers see the old file or the new one.
func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*")
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}
