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
// moving in, the two steps between organizations, a group that still holds
// the organization's own people, and a move to where it already is.
func transferHint(err error, kind string) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) {
		return err
	}
	count := func(key string) int {
		n, _ := apiErr.Params[key].(float64)
		return int(n)
	}
	switch apiErr.Code {
	case api.ErrPrincipalHasOutsideAccess:
		if admin, _ := apiErr.Params["instanceAdmin"].(bool); admin {
			return withHint(err, "An instance admin stays instance-level; change their instance role first if they should move")
		}
		var parts []string
		for _, c := range []struct{ key, what string }{
			{"memberships", "membership of a project or organization outside it"},
			{"privileges", "instance privilege"},
			{"groups", "seat in a group outside it"},
			{"members", "member the organization would not take"},
		} {
			if n := count(c.key); n > 0 {
				parts = append(parts, pluralWords(n, c.what))
			}
		}
		lead := "It holds access outside the organization"
		if len(parts) > 0 {
			lead = "It holds " + strings.Join(parts, ", ")
		}
		return withHint(err, lead+"; remove that first, then transfer the "+kind)
	case api.ErrPrincipalOutOfScope:
		if n := count("members"); n > 0 {
			return withHint(err, fmt.Sprintf("The group still holds %s the organization owns, who cannot leave it; take them out with `hk groups remove` first", pluralWords(n, "member")))
		}
		return withHint(err, "Between two organizations is two transfers: --no-org first, then --org")
	case api.ErrExternalMembersNotAllowed:
		return externalMembersHint(err)
	case api.ErrNothingToChange:
		return withHint(err, "The "+kind+" is already there")
	}
	return err
}

// pluralWords is a count and a noun phrase whose first word is made plural
// past one ("2 seats in a group").
func pluralWords(n int, phrase string) string {
	if n == 1 {
		return "1 " + phrase
	}
	first, rest, _ := strings.Cut(phrase, " ")
	if rest != "" {
		rest = " " + rest
	}
	return fmt.Sprintf("%d %ss%s", n, first, rest)
}

// printTransfer reports a transfer.
func printTransfer(cmd *cobra.Command, g *globals, v any, name, where string) error {
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), v)
	}
	ui.Successf(cmd.OutOrStdout(), "moved %s to %s", name, where)
	return nil
}
