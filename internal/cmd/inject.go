package cmd

import (
	"context"
	"fmt"

	"github.com/hearthkey/hearthkey-cli/internal/export"
)

// fetchVars is the one call hk run and hk export make: every readable
// secret under the prefixes, mapped to environment variable names. Hitting
// the server's row cap is an error, because a service started with some of
// its secrets is worse than one that does not start.
func (g *globals) fetchVars(ctx context.Context, prefixes []string) ([]export.Var, error) {
	client, err := g.client(ctx)
	if err != nil {
		return nil, err
	}
	if client.Token == "" {
		return nil, errNotLoggedIn
	}
	exp, err := client.ExportSecrets(ctx, prefixes)
	if err != nil {
		return nil, err
	}
	if exp.Truncated {
		return nil, fmt.Errorf("more than %d secrets match; narrow the selection with --prefix", exp.Limit)
	}
	secrets := make([]export.Secret, 0, len(exp.Secrets))
	for _, s := range exp.Secrets {
		secrets = append(secrets, export.Secret{Key: s.Key, Value: s.Value})
	}
	return export.Map(secrets, prefixes)
}
