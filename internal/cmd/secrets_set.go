package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newSecretsSetCmd(g *globals) *cobra.Command {
	var fromFile, comment string
	var acknowledge bool
	cmd := &cobra.Command{
		Use:   "set KEY [VALUE] [--acknowledge-warnings]",
		Short: "Create or update a secret",
		Long: `The value comes from the argument, from --from-file, from standard input
when it is not a terminal, or from a masked prompt. Setting the current value
again is a no-op; otherwise a new version is written. --comment sets the
comment; without it the existing comment is kept.

A key the server's policy flags rather than refuses (a check set to warn)
is not written on the first try: the findings are printed and the command
fails. Run it again with --acknowledge-warnings to save the key anyway.`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			key := args[0]
			value, err := readValue(cmd, args, fromFile)
			if err != nil {
				return err
			}
			var commentPtr *string
			if cmd.Flags().Changed("comment") {
				commentPtr = &comment
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			sec, created, err := client.PutSecret(cmd.Context(), key, value, commentPtr, acknowledge)
			var apiErr *api.Error
			if errors.As(err, &apiErr) && apiErr.Code == api.ErrAcknowledgementRequired {
				for _, w := range apiErr.Warnings() {
					_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "%s %s (%s)\n", ui.Fail.Render("Warning:"), ui.Clean(w.Message), ui.Clean(w.Code))
				}
				return errors.New("not saved: the key was flagged by the server's key policy; run again with --acknowledge-warnings to save it anyway")
			}
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"key": sec.Key, "version": sec.Version, "comment": sec.Comment, "created": created, "warnings": sec.Warnings})
			}
			for _, w := range sec.Warnings {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "%s %s (%s)\n", ui.Fail.Render("Warning:"), ui.Clean(w.Message), ui.Clean(w.Code))
			}
			switch {
			case created:
				ui.Successf(cmd.OutOrStdout(), "created %s (version %d)", sec.Key, sec.Version)
			default:
				ui.Successf(cmd.OutOrStdout(), "set %s (version %d)", sec.Key, sec.Version)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&fromFile, "from-file", "", "read the value from this file (\"-\" for stdin)")
	cmd.Flags().StringVar(&comment, "comment", "", "comment to store with the secret")
	cmd.Flags().BoolVar(&acknowledge, "acknowledge-warnings", false, "save a key the server's policy flagged, after a first attempt printed the findings")
	return cmd
}

// readValue resolves the value from, in order: the argument, --from-file,
// piped stdin, or a masked prompt on a terminal.
func readValue(cmd *cobra.Command, args []string, fromFile string) (string, error) {
	switch {
	case len(args) == 2 && fromFile != "":
		return "", errors.New("give the value as an argument or with --from-file, not both")
	case len(args) == 2:
		return args[1], nil
	case fromFile == "-":
		return readAll(cmd.InOrStdin())
	case fromFile != "":
		data, err := os.ReadFile(fromFile) //nolint:gosec // the path is the user's own argument
		if err != nil {
			return "", err
		}
		return string(data), nil
	}
	if f, ok := cmd.InOrStdin().(*os.File); !ok || !term.IsTerminal(f.Fd()) {
		return readAll(cmd.InOrStdin())
	}
	var value string
	err := huh.NewForm(huh.NewGroup(
		huh.NewInput().Title("Value for " + args[0]).EchoMode(huh.EchoModePassword).Value(&value),
	)).Run()
	if errors.Is(err, huh.ErrUserAborted) {
		return "", errors.New("cancelled")
	}
	return value, err
}

func readAll(r io.Reader) (string, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return "", fmt.Errorf("read value: %w", err)
	}
	return string(data), nil
}
