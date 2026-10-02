package cmd

import (
	"bufio"
	"errors"
	"io"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newAccountPasswordCmd(g *globals) *cobra.Command {
	var stdin bool
	cmd := &cobra.Command{
		Use:   "password [--stdin]",
		Short: "Change your password (signs out every other session)",
		Long: `Prompts for the current password and the new one, typed twice to catch a
typo. --stdin reads both from standard input instead, one per line: current,
then new. Changing it signs out every other session and, when mail is
configured, sends a notice to the address on file.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			current, next, err := resolvePasswordChange(cmd, stdin)
			if err != nil {
				return err
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			if err := changePassword(cmd, client, current, next); err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"changed": true})
			}
			ui.Successf(cmd.OutOrStdout(), "changed your password; every other session was signed out")
			return nil
		},
	}
	cmd.Flags().BoolVar(&stdin, "stdin", false, "read the current password and then the new one from standard input, one per line")
	return cmd
}

// changePassword calls the server, stepping up once and retrying when
// asked: a password change is one of the routes that require a step-up.
func changePassword(cmd *cobra.Command, client *api.Client, current, next string) error {
	err := client.ChangePassword(cmd.Context(), current, next)
	if apiErr, ok := stepUpRequired(err); ok {
		if serr := stepUp(cmd.Context(), client, apiErr); serr != nil {
			return serr
		}
		err = client.ChangePassword(cmd.Context(), current, next)
	}
	return err
}

// resolvePasswordChange reads the current and new password from --stdin
// (one per line) or a masked form, catching a mistyped new password before
// it ever reaches the network.
func resolvePasswordChange(cmd *cobra.Command, stdin bool) (current, next string, err error) {
	if stdin {
		r := bufio.NewReader(cmd.InOrStdin())
		if current, err = readLine(r); err != nil {
			return "", "", err
		}
		if next, err = readLine(r); err != nil {
			return "", "", err
		}
		return current, next, nil
	}
	if !interactive() {
		return "", "", errors.New("no terminal to prompt on; pass --stdin")
	}
	var confirmNext string
	err = huh.NewForm(huh.NewGroup(
		huh.NewInput().Title("Current password").EchoMode(huh.EchoModePassword).Value(&current).Validate(notBlank("password")),
		huh.NewInput().Title("New password").EchoMode(huh.EchoModePassword).Value(&next).Validate(notBlank("password")),
		huh.NewInput().Title("New password again").EchoMode(huh.EchoModePassword).Value(&confirmNext).Validate(notBlank("password")),
	)).Run()
	if errors.Is(err, huh.ErrUserAborted) {
		return "", "", errors.New("cancelled")
	}
	if err != nil {
		return "", "", err
	}
	if next != confirmNext {
		return "", "", errors.New("the new password did not match")
	}
	return current, next, nil
}

// currentPassword resolves a single current-password reconfirmation, for
// commands that ask for it once rather than a full password-change form.
func currentPassword(cmd *cobra.Command, stdin bool) (string, error) {
	if stdin {
		return readLine(bufio.NewReader(cmd.InOrStdin()))
	}
	if !interactive() {
		return "", errors.New("no terminal to prompt on; pass --password-stdin")
	}
	var pw string
	err := huh.NewForm(huh.NewGroup(
		huh.NewInput().Title("Current password").EchoMode(huh.EchoModePassword).Value(&pw).Validate(notBlank("password")),
	)).Run()
	if errors.Is(err, huh.ErrUserAborted) {
		return "", errors.New("cancelled")
	}
	return pw, err
}

// readLine reads one line, trimming the trailing newline; a final line with
// no newline (a bare EOF) is not an error.
func readLine(r *bufio.Reader) (string, error) {
	line, err := r.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}
