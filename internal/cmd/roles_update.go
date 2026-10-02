package cmd

import (
	"encoding/json"
	"errors"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newRolesUpdateCmd(g *globals, c *contextFlags) *cobra.Command {
	var name, slug, description, file string
	var edit bool
	cmd := &cobra.Command{
		Use:   "update ROLE [--name NAME] [--slug NEW_SLUG] [--description TEXT] [--file FILE | --edit]",
		Short: "Change a custom role's name, slug, description or rules",
		Long: `Changes only what is named. --file replaces the rules from a JSON file
("-" for standard input); --edit opens the role's current rules in
$EDITOR and reopens them with the reason as a comment if the server
refuses them. Built-in roles cannot be changed, only hidden.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if file != "" && edit {
				return errors.New("give the rules with --file or --edit, not both")
			}
			flags := cmd.Flags()
			if !flags.Changed("name") && !flags.Changed("slug") && !flags.Changed("description") && file == "" && !edit {
				return errors.New("nothing to change: give --name, --slug, --description, --file or --edit")
			}
			ctx := cmd.Context()
			client, p, err := g.projectFor(ctx, c)
			if err != nil {
				return err
			}
			var req api.RoleRequest
			req.Slug = slug
			if flags.Changed("name") {
				req.Name = &name
			}
			if flags.Changed("description") {
				req.Description = &description
			}
			var doc json.RawMessage
			switch {
			case file != "":
				if doc, err = readDocument(cmd, file); err != nil {
					return err
				}
			case edit:
				role, err := findRole(ctx, client, p.in(), args[0])
				if err != nil {
					return err
				}
				doc = role.Permissions
			}
			role, err := saveRole(doc, edit, func(d json.RawMessage) (api.Role, error) {
				req.Permissions = d
				return client.UpdateRole(ctx, p.in(), args[0], req)
			})
			if err != nil {
				return orgRoleHint(ctx, client, p, args[0], err)
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), role)
			}
			ui.Successf(cmd.OutOrStdout(), "updated the role %s in %s", role.Slug, p.label)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "name to show the role under")
	cmd.Flags().StringVar(&slug, "slug", "", "new slug for the role")
	cmd.Flags().StringVar(&description, "description", "", "what the role is for")
	cmd.Flags().StringVar(&file, "file", "", "permissions document as JSON (\"-\" for stdin)")
	cmd.Flags().BoolVar(&edit, "edit", false, "edit the role's rules in $EDITOR")
	return cmd
}
