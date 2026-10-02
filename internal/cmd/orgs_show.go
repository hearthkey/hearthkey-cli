package cmd

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newOrgsShowCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "show ORG",
		Short: "Show one organization and your standing in it",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			o, err := client.GetOrganization(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), o)
			}
			printOrganization(cmd, o)
			return nil
		},
	}
}

// printOrganization renders an organization as key-value rows.
func printOrganization(cmd *cobra.Command, o api.Organization) {
	roles := strings.Join(o.Roles, ", ")
	if roles == "" {
		roles = ui.Dim("(none)")
	}
	projectRoles := ui.Dim("(none)")
	if len(o.ProjectRoles) > 0 {
		labels := make([]string, len(o.ProjectRoles))
		for i, r := range o.ProjectRoles {
			labels[i] = roleLabel(r)
		}
		projectRoles = strings.Join(labels, ", ")
	}
	via := strings.Join(o.ViaGroups, ", ")
	if via == "" {
		via = ui.Dim("(direct)")
	}
	pairs := [][2]string{
		{"slug", o.Slug},
		{"name", o.Name},
		{"description", orDim(o.Description)},
		{"your roles", roles},
		{"in its projects", projectRoles},
		{"via groups", via},
		{"may create", orgMayCreate(o)},
		{"owns", strconv.Itoa(o.Counts.Projects) + " projects · " + strconv.Itoa(o.Counts.Users) + " users · " +
			strconv.Itoa(o.Counts.Identities) + " identities · " + strconv.Itoa(o.Counts.Groups) + " groups"},
		{"created", o.CreatedAt.Local().Format("2006-01-02")},
	}
	if o.CreatedBy != nil {
		pairs = append(pairs, [2]string{"created by", o.CreatedBy.DisplayName()})
	}
	if o.DeletedAt != nil {
		pairs = append(pairs, [2]string{"deleted", o.DeletedAt.Local().Format("2006-01-02")})
	}
	_, _ = fmt.Fprint(cmd.OutOrStdout(), ui.KeyValues(pairs))
}

// createNouns names what a create permission's subject creates.
var createNouns = map[string]string{"project": "projects", "identity": "identities"}

// orgMayCreate reads the caller's organization privileges as what they let
// them create there, besides what their roles do.
func orgMayCreate(o api.Organization) string {
	rules, _ := api.DecodeRules(o.Privileges)
	var kinds []string
	for _, r := range rules {
		if noun, ok := createNouns[r.Subject]; ok && !r.Inverted && slices.Contains(r.Action, "create") && !slices.Contains(kinds, noun) {
			kinds = append(kinds, noun)
		}
	}
	if len(kinds) == 0 {
		return ui.Dim("nothing beyond your roles")
	}
	return strings.Join(kinds, ", ")
}
