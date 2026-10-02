package cmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

// transferLong is what the three transfer commands say about moving a
// principal between the instance and an organization.
const transferLong = `Moves it into the organization --org names, or with --no-org out to the
instance (instance admins only). Moving in is refused while it holds
access outside that organization, which the refusal counts; moving out
keeps its memberships there as an external member, which the
organization's policy must allow. Between two organizations is two
transfers: out, then in.`

// transferTarget reads --org or --no-org as the organization id a transfer
// sends (nil for the instance) and the words for where it went.
func transferTarget(cmd *cobra.Command, client *api.Client, noOrg bool) (*string, string, error) {
	org := orgGiven(cmd)
	switch {
	case org != "" && noOrg:
		return nil, "", errors.New("give --org or --no-org, not both")
	case noOrg:
		return nil, "the instance", nil
	case org == "":
		return nil, "", errors.New("say where to: --org ORG, or --no-org for the instance")
	}
	o, err := client.GetOrganization(cmd.Context(), org)
	if err != nil {
		return nil, "", err
	}
	return &o.ID, "the organization " + o.Slug, nil
}

// transferHint words a transfer's refusals: what stands in the way of
// moving in, and the two steps between organizations.
func transferHint(err error, kind string) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) {
		return err
	}
	switch apiErr.Code {
	case api.ErrPrincipalHasOutsideAccess:
		if admin, _ := apiErr.Params["instanceAdmin"].(bool); admin {
			return withHint(err, "An instance admin stays instance-level; change their instance role first if they should move")
		}
		var parts []string
		for _, key := range []string{"memberships", "privileges", "groups", "members"} {
			if n, ok := apiErr.Params[key].(float64); ok && n > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", int(n), key))
			}
		}
		lead := "It holds access outside the organization"
		if len(parts) > 0 {
			lead += " (" + strings.Join(parts, ", ") + ")"
		}
		return withHint(err, lead+"; remove that first, then transfer the "+kind)
	case api.ErrPrincipalOutOfScope:
		return withHint(err, "Between two organizations is two transfers: --no-org first, then --org")
	case api.ErrExternalMembersNotAllowed:
		return externalMembersHint(err)
	}
	return err
}

// printTransfer reports a transfer.
func printTransfer(cmd *cobra.Command, g *globals, v any, name, where string) error {
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), v)
	}
	ui.Successf(cmd.OutOrStdout(), "moved %s to %s", name, where)
	return nil
}
