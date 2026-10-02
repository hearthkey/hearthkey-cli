package cmd

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newUsersUpdateCmd(g *globals) *cobra.Command {
	var role, firstName, lastName, email string
	cmd := &cobra.Command{
		Use:   "update USER [--role admin|member] [--first-name NAME] [--last-name NAME] [--email EMAIL]",
		Short: "Change a user's instance role, name or login email",
		Long:  `--email changes the login address directly, for installs with no SMTP; it revokes the user's sessions.`,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var req api.UpdateUserRequest
			if cmd.Flags().Changed("role") {
				r := api.InstanceRole(role)
				req.InstanceRole = &r
			}
			if cmd.Flags().Changed("first-name") {
				req.FirstName = &firstName
			}
			if cmd.Flags().Changed("last-name") {
				req.LastName = &lastName
			}
			if cmd.Flags().Changed("email") {
				req.Email = &email
			}
			if req == (api.UpdateUserRequest{}) {
				return errors.New("give at least one of --role, --first-name, --last-name or --email")
			}
			client, err := g.principalClient(cmd)
			if err != nil {
				return err
			}
			if req.InstanceRole != nil && client.Organization() != "" {
				return errors.New("a user an organization manages holds no instance role; change their organization role with `hk members set-roles --org " + client.Organization() + " --user USER --role ROLE`")
			}
			u, err := resolveUser(cmd.Context(), client, args[0])
			if err != nil {
				return err
			}
			updated, err := client.UpdateUser(cmd.Context(), u.ID, req)
			if err != nil {
				return externalAccountHint(err, client, u)
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), updated)
			}
			ui.Successf(cmd.OutOrStdout(), "updated %s", updated.Name)
			return nil
		},
	}
	cmd.Flags().StringVar(&role, "role", "", "instance role: admin or member")
	cmd.Flags().StringVar(&firstName, "first-name", "", "first name")
	cmd.Flags().StringVar(&lastName, "last-name", "", "last name")
	cmd.Flags().StringVar(&email, "email", "", "new login email; revokes the user's sessions")
	return cmd
}
