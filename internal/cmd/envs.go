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

// envRow is one environment plus the folder and secret totals only the CLI
// computes: the Environment shape carries neither, so this walks each
// environment's whole tree with the folder and secret listings that already
// exist rather than asking the contract to grow new fields for a listing
// this small.
type envRow struct {
	api.Environment
	Folders int `json:"folders"`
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
		scope := api.Scope{Project: p.ref, Environment: e.Slug}
		folders, err := client.ListFolders(ctx, scope, "/", true)
		if err != nil {
			return err
		}
		secrets, err := client.ListSecrets(ctx, scope, "/", true)
		if err != nil {
			return err
		}
		rows[i] = envRow{Environment: e, Folders: len(folders), Secrets: len(secrets)}
	}
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), map[string]any{"environments": rows})
	}
	table := make([][]string, len(rows))
	for i, r := range rows {
		table[i] = []string{strconv.Itoa(r.Position), r.Slug, r.Name, strconv.Itoa(r.Folders), strconv.Itoa(r.Secrets)}
	}
	_, _ = fmt.Fprintln(cmd.OutOrStdout(), ui.Table([]string{"#", "SLUG", "NAME", "FOLDERS", "SECRETS"}, table))
	return nil
}
