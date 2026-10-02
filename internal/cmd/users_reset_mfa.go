package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newUsersResetMFACmd(g *globals) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "reset-mfa USER [-y]",
		Short: "Clear a user's authenticator, passkeys and recovery codes (asks first unless --yes)",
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
			first := firstNameOr(u)
			desc := fmt.Sprintf("This removes %s's authenticator, passkeys and recovery codes and signs them out everywhere.\nOnly do this if you have confirmed, outside Hearthkey, that the person asking is %s.", u.Name, first)
			if err := confirm(yes, "Reset two-step verification for "+u.Email+"?", desc); err != nil {
				return err
			}
			if err := client.ResetMFA(cmd.Context(), u.ID); err != nil {
				return externalAccountHint(err, client, u)
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{"id": u.ID, "email": u.Email, "reset": true})
			}
			settings, sErr := client.InstanceSettings(cmd.Context())
			required := sErr == nil && (settings.RequireMFA == api.MFAEveryone || (settings.RequireMFA == api.MFAAdmins && u.InstanceRole != nil && *u.InstanceRole == api.InstanceAdmin))
			if required {
				ui.Successf(cmd.OutOrStdout(), "done. two-step verification is required on this instance, so %s will set it up again at next login", first)
			} else {
				ui.Successf(cmd.OutOrStdout(), "reset two-step verification for %s", u.Email)
			}
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}
