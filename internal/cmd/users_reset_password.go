package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newUsersResetPasswordCmd(g *globals) *cobra.Command {
	var noMail, yes bool
	cmd := &cobra.Command{
		Use:   "reset-password USER [--no-mail] [-y]",
		Short: "Issue a password reset link (asks first unless --yes)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.principalClient(cmd)
			if err != nil {
				return err
			}
			u, err := resolveUser(cmd.Context(), client, args[0])
			if err != nil {
				return err
			}
			if err := confirm(yes, "Send a password reset link for "+u.Email+"?", "Their current password keeps working until they use it."); err != nil {
				return err
			}
			res, err := client.ResetPassword(cmd.Context(), u.ID, !noMail)
			if err != nil {
				return externalAccountHint(err, client, u)
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), res)
			}
			printLinkResult(cmd, g, "password reset", u.FirstName, u.Email, res.Link, res.LinkExpiresAt, res.MailSent, usersCommand(client, "reset-password", u.Email))
			return nil
		},
	}
	cmd.Flags().BoolVar(&noMail, "no-mail", false, "do not send mail even if SMTP is configured; only print the link")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}
