package cmd

import (
	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newUsersResendInviteCmd(g *globals) *cobra.Command {
	var noMail bool
	cmd := &cobra.Command{
		Use:   "resend-invite USER [--no-mail]",
		Short: "Issue a new invite link for someone still invited",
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
			res, err := client.ResendInvite(cmd.Context(), u.ID, !noMail)
			if err != nil {
				return externalAccountHint(err, client, u)
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), res)
			}
			printLinkResult(cmd, g, "invite", u.FirstName, u.Email, res.Link, res.LinkExpiresAt, res.MailSent, usersCommand(client, "resend-invite", u.Email))
			return nil
		},
	}
	cmd.Flags().BoolVar(&noMail, "no-mail", false, "do not send mail even if SMTP is configured; only print the link")
	return cmd
}
