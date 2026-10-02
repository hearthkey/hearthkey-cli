package cmd

import (
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newInstanceCmd(g *globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "instance",
		Short: "Settings and permissions for the whole instance (admins only)",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(
		newInstanceShowCmd(g),
		newInstanceSetCmd(g),
		newInstanceGrantCmd(g),
		newInstancePrivilegesCmd(g),
		newInstanceRevokeCmd(g),
		newInstanceLicenseCmd(g),
	)
	return cmd
}

// pluralizeCount renders a count with its noun, pluralized past one.
func pluralizeCount(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// untilClause is the "until <when> (<range>)" suffix a temporary grant adds
// to a sentence, or "" for a permanent one.
func untilClause(p api.InstancePrivilege) string {
	if !p.IsTemporary || p.TemporaryAccessEndTime == nil {
		return ""
	}
	return fmt.Sprintf(" until %s (%s)", p.TemporaryAccessEndTime.Local().Format("2006-01-02 15:04"), p.TemporaryRange)
}

// mayCreateColumn is "hk instance show"'s summary of who besides admins
// holds one instance permission: every group by name, then a count of
// users.
func mayCreateColumn(privileges []api.InstancePrivilege, permission string) string {
	parts := []string{"admins"}
	users := 0
	for _, p := range privileges {
		if p.Expired || !slices.Contains(grantPermissions(p), permission) {
			continue
		}
		switch {
		case p.Group != nil:
			parts = append(parts, "group "+p.Group.Slug)
		case p.User != nil:
			users++
		}
	}
	if users > 0 {
		parts = append(parts, pluralizeCount(users, "user"))
	}
	return strings.Join(parts, " · ")
}

// userCountsColumn is "hk instance show"'s user summary by status.
func userCountsColumn(users []api.AdminUser) string {
	var active, invited, disabled int
	for _, u := range users {
		switch u.Status {
		case api.UserActive:
			active++
		case api.UserInvited:
			invited++
		case api.UserDisabled:
			disabled++
		}
	}
	return fmt.Sprintf("%d active · %d invited · %d disabled", active, invited, disabled)
}

// hiddenRolesColumn joins hidden built-in role slugs the way a "KEY = VALUE"
// echo does: no spaces, so it can be pasted back into "hk instance set".
func hiddenRolesColumn(roles []string) string {
	if len(roles) == 0 {
		return "none"
	}
	return strings.Join(roles, ",")
}

// roleDisplayName is a built-in role's name the way the web UI shows it;
// "member" is "Developer" there.
var roleDisplayName = map[string]string{
	"member":    "Developer",
	"viewer":    "Viewer",
	"no-access": "No access",
}

// grantPermissions is what an instance grant carries, as subject:action.
func grantPermissions(p api.InstancePrivilege) []string {
	var out []string
	for _, r := range p.Permissions {
		for _, action := range r.Action {
			out = append(out, r.Subject+":"+action)
		}
	}
	return out
}

// licenseColumn says where the licence stands, from the status every
// caller can read.
func licenseColumn(st api.Status) string {
	if st.Licensed {
		return "in force (hk instance license show)"
	}
	return ui.Dim("none in force (hk instance license show)")
}

func mailColumn(st api.Status) string {
	if st.MailConfigured {
		return "configured"
	}
	return "not configured"
}

func passkeysColumn(st api.Status) string {
	if st.PasskeysAvailable {
		return "available"
	}
	return "not available"
}

func publicURLColumn(st api.Status) string {
	if st.PublicURL == "" {
		return ui.Dim("not set")
	}
	return st.PublicURL
}
