package cmd

import (
	"errors"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/hearthkey/hearthkey-cli/internal/api"
)

// orgFlag is --org on "hk users", "hk identities" and "hk groups": the
// organization whose people, identities or groups to act on.
const orgFlag = "org"

// bindPrincipalOrg binds --org on a group whose commands act on the
// instance's principals or an organization's.
func bindPrincipalOrg(fs *pflag.FlagSet) {
	fs.String(orgFlag, "", "act on this organization's own (by slug or id) instead of the instance's; yours by default when an organization owns you")
}

// orgGiven is the --org the person typed on this command or a parent, or "".
func orgGiven(cmd *cobra.Command) string {
	if f := cmd.Flag(orgFlag); f != nil {
		return f.Value.String()
	}
	return ""
}

// principalClient opens a client for a users, identities or groups command:
// scoped to --org when given, otherwise to the organization that owns the
// caller (as /auth/me says), otherwise the instance's own routes. There is
// no saved organization to fall back on.
func (g *globals) principalClient(cmd *cobra.Command) (*api.Client, error) {
	client, err := g.client(cmd.Context())
	if err != nil {
		return nil, err
	}
	org := orgGiven(cmd)
	if org == "" {
		me, err := client.Me(cmd.Context())
		if err != nil {
			return nil, err
		}
		if me.Organization != nil {
			org = me.Organization.Slug
		}
	}
	if org == "" {
		return client, nil
	}
	return client.ForOrganization(org), nil
}

// instanceOnly refuses --org on a command that only ever acts on the
// instance's routes.
func instanceOnly(cmd *cobra.Command, what string) error {
	if orgGiven(cmd) != "" {
		return errors.New(what + " is not done through an organization; drop --org")
	}
	return nil
}
