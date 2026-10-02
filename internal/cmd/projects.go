package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/config"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newProjectsCmd(g *globals) *cobra.Command {
	var flags listProjectsFlags
	cmd := &cobra.Command{
		Use:     "projects",
		Aliases: []string{"project"},
		Short:   "Manage projects (lists them when run on its own)",
		Long: `A project holds environments, folders and secrets, and the people and
machine identities who may reach them. Run without a subcommand, this lists
the ones you belong to.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return flags.run(cmd, g) },
	}
	flags.bind(cmd.Flags())
	cmd.AddCommand(
		newProjectsListCmd(g),
		newProjectsCreateCmd(g),
		newProjectsShowCmd(g),
		newProjectsUseCmd(g),
		newProjectsUpdateCmd(g),
		newProjectsLeaveCmd(g),
		newProjectsRmCmd(g),
		newProjectsJoinCmd(g),
		newProjectsRestoreCmd(g),
		newProjectsPurgeCmd(g),
	)
	return cmd
}

func newProjectsListCmd(g *globals) *cobra.Command {
	var flags listProjectsFlags
	cmd := &cobra.Command{
		Use:     "list [--all] [--search TEXT] [--limit N] [--cursor CURSOR]",
		Aliases: []string{"ls"},
		Short:   "List your projects",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return flags.run(cmd, g) },
	}
	flags.bind(cmd.Flags())
	return cmd
}

// listProjectsFlags are shared by "hk projects" and "hk projects list".
type listProjectsFlags struct {
	all    bool
	search string
	page   pageFlags
}

func (f *listProjectsFlags) bind(fs *pflag.FlagSet) {
	fs.BoolVar(&f.all, "all", false, "every project on the instance, with who is a member (instance admins only)")
	fs.StringVar(&f.search, "search", "", "only projects whose name or slug contains TEXT")
	f.page.bind(fs)
}

func (f *listProjectsFlags) run(cmd *cobra.Command, g *globals) error {
	page, err := f.page.page()
	if err != nil {
		return err
	}
	all := f.all
	ctx := cmd.Context()
	client, err := g.client(ctx)
	if err != nil {
		return err
	}
	res, err := client.ListProjects(ctx, api.ProjectFilter{All: all, Search: f.search}, page)
	if err != nil {
		return err
	}
	list, end := res.Items, endOf("projects", res)
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), end.envelope(list))
	}

	def, hasDefault := g.localProject(nil)
	headers := []string{"SLUG", "NAME", "ORG", "YOUR ROLES", "ENVIRONMENTS", "CREATED"}
	if all {
		headers = []string{"SLUG", "NAME", "ORG", "YOUR ROLES", "ENVIRONMENTS", "MEMBER", "DELETED", "CREATED"}
	}
	rows := make([][]string, 0, len(list))
	marked := false
	for _, p := range list {
		slug := p.Slug
		if hasDefault && (def.ref == p.Slug || def.ref == p.ID) {
			slug += " *"
			marked = true
		}
		roles := strings.Join(p.Roles, ", ")
		if roles == "" {
			roles = ui.Dim("(none)")
		}
		row := []string{slug, p.Name, orgCell(p.Organization), roles, strings.Join(envSlugs(p.Environments), ", ")}
		if all {
			member := "no"
			if p.IsMember {
				member = "yes"
			}
			deleted := ui.Dim("no")
			if p.DeletedAt != nil {
				deleted = p.DeletedAt.Local().Format("2006-01-02")
			}
			row = append(row, member, deleted)
		}
		row = append(row, p.CreatedAt.Local().Format("2006-01-02"))
		rows = append(rows, row)
	}
	out := cmd.OutOrStdout()
	_, _ = fmt.Fprintln(out, ui.Table(headers, rows))
	if marked {
		_, _ = fmt.Fprintln(out, "* default project")
	}
	end.hint(cmd, nil)
	return nil
}

// envSlugs is the environments column: their slugs, in position order.
func envSlugs(envs []api.Environment) []string {
	out := make([]string, len(envs))
	for i, e := range envs {
		out[i] = e.Slug
	}
	return out
}

// orDim renders a possibly-empty server string, or a muted placeholder.
func orDim(s string) string {
	if s == "" {
		return ui.Dim("(none)")
	}
	return s
}

// projectArgOrDefault is the PROJECT a command acts on: the argument when
// given, otherwise the caller's resolved default project (the same layers
// hk secrets uses, without an environment).
func (g *globals) projectArgOrDefault(ctx context.Context, client *api.Client, args []string) (string, error) {
	if len(args) == 1 {
		return args[0], nil
	}
	p, err := g.resolveProject(ctx, client, nil)
	if err != nil {
		return "", err
	}
	return p.ref, nil
}

// useProject records p as the default project, and env when it is not
// empty as the default environment, in the user config or, with local,
// .hearthkey.json. It writes no output; callers report what they did.
func (g *globals) useProject(p api.Project, env string, local bool) error {
	if local {
		g.local.Project, g.local.ProjectID = p.Slug, p.ID
		if env != "" {
			g.local.Environment = env
		}
		path, err := g.localFilePath()
		if err != nil {
			return err
		}
		return config.SaveLocal(path, g.local)
	}
	g.cfg.Project, g.cfg.ProjectID = p.Slug, p.ID
	if env != "" {
		g.cfg.Environment = env
	}
	return config.Save(g.cfg)
}

// hasEnvironment reports whether p has an environment with this slug.
func hasEnvironment(p api.Project, slug string) bool {
	for _, e := range p.Environments {
		if e.Slug == slug {
			return true
		}
	}
	return false
}
