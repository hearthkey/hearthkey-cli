package cmd

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newEnvsCmd(g *globals) *cobra.Command {
	c := &contextFlags{}
	cmd := &cobra.Command{
		Use:     "envs",
		Aliases: []string{"environments", "env"},
		Short:   "Manage a project's environments (lists them when run on its own)",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return listEnvs(cmd, g, c) },
	}
	c.bindProject(cmd.PersistentFlags())
	cmd.AddCommand(
		newEnvsListCmd(g, c),
		newEnvsCreateCmd(g, c),
		newEnvsUpdateCmd(g, c),
		newEnvsMoveCmd(g, c),
		newEnvsRmCmd(g, c),
	)
	return cmd
}

func newEnvsListCmd(g *globals, c *contextFlags) *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List a project's environments, in position order",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return listEnvs(cmd, g, c) },
	}
}

// envRow is one environment plus the secret total only the CLI computes:
// the Environment shape does not carry it, so this walks each environment's
// whole tree with the secret listing that already exists rather than asking
// the contract to grow a field for a listing this small. There is no folder
// total, since the folders are the project's and the same in every
// environment ("hk folders" lists them).
type envRow struct {
	api.Environment
	Secrets int `json:"secrets"`
}

func listEnvs(cmd *cobra.Command, g *globals, c *contextFlags) error {
	ctx := cmd.Context()
	client, err := g.client(ctx)
	if err != nil {
		return err
	}
	p, err := g.resolveProject(ctx, client, c)
	if err != nil {
		return err
	}
	envs, err := client.ListEnvironments(ctx, p.ref)
	if err != nil {
		return err
	}
	rows := make([]envRow, len(envs))
	for i, e := range envs {
		secrets, err := client.ListSecrets(ctx, api.Scope{Project: p.ref, Environment: e.Slug}, api.SecretsQuery{Path: "/", Recursive: true}, api.Page{})
		if err != nil {
			return err
		}
		rows[i] = envRow{Environment: e, Secrets: len(secrets.Items)}
	}
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), map[string]any{"environments": rows})
	}
	table := make([][]string, len(rows))
	for i, r := range rows {
		table[i] = []string{strconv.Itoa(r.Position), r.Slug, r.Name, strconv.Itoa(r.Secrets)}
	}
	_, _ = fmt.Fprintln(cmd.OutOrStdout(), ui.Table([]string{"#", "SLUG", "NAME", "SECRETS"}, table))
	return nil
}
