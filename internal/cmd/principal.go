package cmd

import (
	"context"

	"github.com/spf13/pflag"

	"github.com/hearthkey/hearthkey-cli/internal/api"
)

// roleAdmin is the one built-in role a project cannot do without: creating
// projects, joining one and the last-admin guard all depend on it.
const roleAdmin = "admin"

// bindProjectOnly binds -p/--project without -e/--env, for a command group
// that acts on a project rather than inside one of its environments. It
// fills the same contextFlags the resolver reads, so the layers behave as
// they do everywhere else.
func bindProjectOnly(c *contextFlags, fs *pflag.FlagSet) {
	fs.StringVarP(&c.project, "project", "p", "", "project to act on (overrides "+envProject+", .hearthkey.json and the config file)")
}

// projectFor opens a client and resolves the project a command acts on, the
// two things every roles, members and access command starts with.
func (g *globals) projectFor(ctx context.Context, c *contextFlags) (*api.Client, projectRef, error) {
	client, err := g.client(ctx)
	if err != nil {
		return nil, projectRef{}, err
	}
	p, err := g.resolveProject(ctx, client, c)
	if err != nil {
		return nil, projectRef{}, err
	}
	return client, p, nil
}
