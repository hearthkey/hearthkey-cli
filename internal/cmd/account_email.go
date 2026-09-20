package cmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newAccountEmailCmd(g *globals) *cobra.Command {
	var passwordStdin, cancel bool
	cmd := &cobra.Command{
		Use:   "email NEW_EMAIL [--password-stdin] | email --cancel",
		Short: "Change your email, or withdraw a pending change with --cancel",
		Long: `Sends a confirmation link to NEW_EMAIL; your email stays the current one
until that link is opened. Asks for the current password, or reads it from
standard input with --password-stdin. --cancel withdraws a pending change.`,
		Args: func(_ *cobra.Command, args []string) error {
			switch {
			case cancel && len(args) != 0:
				return errors.New("give NEW_EMAIL or --cancel, not both")
			case !cancel && len(args) != 1:
				return errors.New("give the new email address, or --cancel to withdraw a pending change")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			if cancel {
				return cancelEmailChange(cmd, g, client)
			}
			return requestEmailChange(cmd, g, client, args[0], passwordStdin)
		},
	}
	cmd.Flags().BoolVar(&passwordStdin, "password-stdin", false, "read the current password from standard input instead of prompting")
	cmd.Flags().BoolVar(&cancel, "cancel", false, "withdraw a pending email change")
	return cmd
}

func cancelEmailChange(cmd *cobra.Command, g *globals, client *api.Client) error {
	if err := client.CancelEmailChange(cmd.Context()); err != nil {
		return err
	}
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), map[string]any{"cancelled": true})
	}
	ui.Successf(cmd.OutOrStdout(), "withdrew the pending email change")
	return nil
}

func requestEmailChange(cmd *cobra.Command, g *globals, client *api.Client, newEmail string, passwordStdin bool) error {
	password, err := currentPassword(cmd, passwordStdin)
	if err != nil {
		return err
	}
	pending, err := changeEmail(cmd, client, newEmail, password)
	if err != nil {
		return mailNotConfiguredHint(err)
	}
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), map[string]any{"pendingEmail": pending})
	}
	acct, err := client.GetAccount(cmd.Context())
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	_, _ = fmt.Fprintf(out, "A confirmation link was sent to %s. Your email stays %s until you open it.\n",
		ui.Clean(pending.Email), ui.Clean(acct.User.Email))
	_, _ = fmt.Fprintf(out, "It expires in %s. `hk account email --cancel` withdraws it.\n", hoursUntil(pending.ExpiresAt))
	return nil
}

// mailNotConfiguredHint adds why the change cannot be proved: with no SMTP
// host, an administrator is the only way to change the address (D05).
func mailNotConfiguredHint(err error) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) || apiErr.Code != api.ErrMailNotConfigured {
		return err
	}
	return fmt.Errorf("%w\n  This server has no mail set up to confirm a new address with; ask an administrator to change it for you", err)
}

// changeEmail calls the server, stepping up once and retrying when asked:
// an email change is one of the routes section 06 protects.
func changeEmail(cmd *cobra.Command, client *api.Client, newEmail, password string) (api.PendingEmail, error) {
	pending, err := client.RequestEmailChange(cmd.Context(), newEmail, password)
	if apiErr, ok := stepUpRequired(err); ok {
		if serr := stepUp(cmd.Context(), client, apiErr); serr != nil {
			return api.PendingEmail{}, serr
		}
		pending, err = client.RequestEmailChange(cmd.Context(), newEmail, password)
	}
	return pending, err
}
