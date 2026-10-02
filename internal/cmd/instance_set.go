package cmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newInstanceSetCmd(g *globals) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "set KEY VALUE [-y]",
		Short: "Change an instance-wide setting (asks first unless --yes)",
		Long: `Keys:
  require-mfa   off, admins or everyone.
  hidden-roles  none, or a comma list of member (also developer), viewer or
                no-access; never admin. Hides built-in project roles in
                every project: they stop being offered and cannot be newly
                assigned, and whoever already holds one keeps it. A project
                can hide more with "hk roles hide" but cannot show what is
                hidden here. Replaces the whole list; "none" clears it.`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			switch args[0] {
			case "require-mfa":
				return setRequireMFA(cmd, g, client, args[1], yes)
			case "hidden-roles":
				return setHiddenRoles(cmd, g, client, args[1], yes)
			default:
				return fmt.Errorf("unknown key %q (expected require-mfa or hidden-roles)", args[0])
			}
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}

func setRequireMFA(cmd *cobra.Command, g *globals, client *api.Client, value string, yes bool) error {
	ctx := cmd.Context()
	level := api.MFAPolicy(value)
	switch level {
	case api.MFAOff, api.MFAAdmins, api.MFAEveryone:
	default:
		return fmt.Errorf("require-mfa must be off, admins or everyone, got %q", value)
	}
	if level != api.MFAOff {
		if err := describeUsersWithoutMFA(cmd, client, level); err != nil {
			return err
		}
	}
	desc := "Nobody is signed out."
	if level == api.MFAOff {
		desc = "Nobody already required to set one up loses it until they remove their last factor themselves."
	}
	if err := confirm(yes, requireMFAPrompt(level), desc); err != nil {
		return err
	}
	settings, err := client.UpdateInstanceSettings(ctx, api.UpdateInstanceSettingsRequest{RequireMFA: &level})
	if err != nil {
		return err
	}
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), settings)
	}
	ui.Successf(cmd.OutOrStdout(), "require-mfa = %s", settings.RequireMFA)
	return nil
}

func requireMFAPrompt(level api.MFAPolicy) string {
	switch level {
	case api.MFAOff:
		return "Turn off required two-step verification?"
	case api.MFAAdmins:
		return "Require two-step verification for admins?"
	default:
		return "Require two-step verification for everyone?"
	}
}

// describeUsersWithoutMFA prints, ahead of the confirmation, the count and
// names of the users it affects: the count scoped to level from the server,
// the names from the active users the CLI already has to fetch for them.
func describeUsersWithoutMFA(cmd *cobra.Command, client *api.Client, level api.MFAPolicy) error {
	ctx := cmd.Context()
	settings, err := client.InstanceSettingsFor(ctx, level)
	if err != nil {
		return err
	}
	filter := api.UserFilter{Status: api.UserActive}
	if level == api.MFAAdmins {
		filter.Role = api.InstanceAdmin
	}
	list, err := client.ListUsers(ctx, filter, api.Page{})
	if err != nil {
		return err
	}
	users := list.Items
	if settings.UsersWithoutMFA == 0 {
		return nil
	}
	var without []string
	for _, u := range users {
		if !u.MFA.HasFactor() {
			without = append(without, u.Email)
		}
	}
	out := cmd.OutOrStdout()
	_, _ = fmt.Fprintf(out, "%d of %d active users have no second step and will be asked to set one up the next time they sign in:\n", settings.UsersWithoutMFA, len(users))
	if len(without) > 0 {
		_, _ = fmt.Fprintln(out, "  "+ui.Clean(strings.Join(without, ", ")))
	}
	return nil
}

// hiddenRoleSlugs are the built-in roles that may be hidden; admin never is.
var hiddenRoleSlugs = map[string]bool{"member": true, "viewer": true, "no-access": true}

func setHiddenRoles(cmd *cobra.Command, g *globals, client *api.Client, value string, yes bool) error {
	ctx := cmd.Context()
	var roles []string
	if value != "none" {
		for _, raw := range strings.Split(value, ",") {
			role := normalizeRoleSlug(strings.TrimSpace(raw))
			if role == "admin" {
				return errors.New("admin can never be hidden")
			}
			if !hiddenRoleSlugs[role] {
				return fmt.Errorf("hidden-roles takes member (also developer), viewer or no-access, got %q", raw)
			}
			roles = append(roles, role)
		}
	}
	if roles == nil {
		roles = []string{}
	}
	settings, err := client.InstanceSettings(ctx)
	if err != nil {
		return err
	}
	title, desc := hiddenRolesConfirmation(roles, settings.HiddenRoleAssignments)
	if err := confirm(yes, title, desc); err != nil {
		return err
	}
	updated, err := client.UpdateInstanceSettings(ctx, api.UpdateInstanceSettingsRequest{HiddenBuiltInRoles: &roles})
	if err != nil {
		return err
	}
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), updated)
	}
	ui.Successf(cmd.OutOrStdout(), "hidden-roles = %s", hiddenRolesColumn(updated.HiddenBuiltInRoles))
	return nil
}

func hiddenRolesConfirmation(roles []string, counts map[string]int) (title, description string) {
	if len(roles) == 0 {
		return "Show every built-in role again?", "Every hidden role becomes offered and assignable in every project again."
	}
	names := make([]string, len(roles))
	total := 0
	for i, r := range roles {
		names[i] = roleDisplayName[r]
		total += counts[r]
	}
	description = strings.Join(names, " and ") + " will no longer be offered in any project."
	if total > 0 {
		description += " " + pluralizeCount(total, "membership") + " hold one of them and keep it."
	}
	return "Hide them everywhere?", description
}
