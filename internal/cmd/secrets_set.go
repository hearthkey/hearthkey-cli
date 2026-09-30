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

func newSecretsSetCmd(g *globals, c *contextFlags) *cobra.Command {
	var fromFile, comment string
	var acknowledge, createFolders, add bool
	cmd := &cobra.Command{
		Use:   "set ADDRESS [VALUE] [--add] [--acknowledge-warnings] [--create-folders]",
		Short: "Create or update a secret",
		Long: `The value comes from the argument, from --from-file, from standard input
when it is not a terminal, or from a masked prompt. Setting the current value
again is a no-op; otherwise a new version is written. --comment sets the
comment; without it the existing comment is kept.

The address is written into a folder that exists. A missing folder fails
with folder_not_found and names the first level that is missing, because a
missing folder is more often a typo than an intention; --create-folders
makes the levels on the way instead, which needs create on secret-folders
for each of them.

A key the server's policy flags rather than refuses (a check set to warn)
is not written on the first try: the findings are printed and the command
fails. Run it again with --acknowledge-warnings to save the key anyway.

Without --add, set is an upsert. With it, the write means to add the key,
as the web UI's Add secret does, and a key that is already there gets the
project's secret-overwrite answer ("hk projects update --secret-overwrite"):
error refuses with secret_exists, warn flags it like a policy finding, and
overwrite writes a new version.`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			addr, err := parseAddress(args[0])
			if err != nil {
				return err
			}
			value, err := readValue(cmd, args, fromFile)
			if err != nil {
				return err
			}
			req := api.PutSecretRequest{Value: value, AcknowledgeWarnings: acknowledge, CreateFolders: createFolders, Add: add}
			if cmd.Flags().Changed("comment") {
				req.Comment = &comment
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			wc, err := g.resolveContext(cmd.Context(), client, c)
			if err != nil {
				return err
			}
			sec, created, err := client.PutSecret(cmd.Context(), wc.scope, addr, req)
			var apiErr *api.Error
			if errors.As(err, &apiErr) && apiErr.Code == api.ErrAcknowledgementRequired {
				for _, w := range apiErr.Warnings() {
					_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "%s %s (%s)\n", ui.Fail.Render("Warning:"), ui.Clean(w.Message), ui.Clean(w.Code))
				}
				return errors.New("not saved: the server flagged this write; run again with --acknowledge-warnings to save it anyway")
			}
			if errors.As(err, &apiErr) && apiErr.Code == api.ErrSecretExists {
				return withHint(err, "The project refuses to overwrite a key with --add; drop --add to update it")
			}
			if err != nil {
				return missingFolderHint(err, addr)
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{
					"path": sec.Path, "key": sec.Key, "version": sec.Version, "comment": sec.Comment,
					"created": created, "warnings": sec.Warnings, "createdFolders": sec.CreatedFolders,
				})
			}
			for _, w := range sec.Warnings {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "%s %s (%s)\n", ui.Fail.Render("Warning:"), ui.Clean(w.Message), ui.Clean(w.Code))
			}
			out := cmd.OutOrStdout()
			for _, folder := range sec.CreatedFolders {
				ui.Successf(out, "created folder %s", folder)
			}
			where := fmt.Sprintf("%s in %s:%s (version %d)", sec.Address(), wc.project.label, wc.scope.Environment, sec.Version)
			if created {
				ui.Successf(out, "created %s", where)
			} else {
				ui.Successf(out, "set %s", where)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&fromFile, "from-file", "", "read the value from this file (\"-\" for stdin)")
	cmd.Flags().StringVar(&comment, "comment", "", "comment to store with the secret")
	cmd.Flags().BoolVar(&acknowledge, "acknowledge-warnings", false, "save a key the server's policy flagged, after a first attempt printed the findings")
	cmd.Flags().BoolVar(&add, "add", false, "mean to add the key: one already there gets the project's secret-overwrite answer")
	cmd.Flags().BoolVar(&createFolders, "create-folders", false, "create the folders in the address that do not exist yet")
	return cmd
}

// missingFolderHint adds the two ways forward to the server's refusal: make
// the folder first, or make it on the way.
func missingFolderHint(err error, addr api.Address) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) || apiErr.Code != api.ErrFolderNotFound {
		return err
	}
	missing := addr.Path
	if p, ok := apiErr.Params["path"].(string); ok && p != "" {
		missing = ui.Clean(p)
	}
	return withHint(err, fmt.Sprintf("Create it with `hk folders create %s`, or repeat with --create-folders", missing))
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
