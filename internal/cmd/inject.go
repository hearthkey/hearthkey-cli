package cmd

import (
	"context"
	"fmt"

	"github.com/hearthkey/hearthkey-cli/internal/export"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

// fetchVars is the one call hk run and hk export make: every readable
// secret under the selected folders, mapped to environment variable names.
// The listing is followed to its last page, because a service started with
// some of its secrets is worse than one that does not start. A secret whose
// name belongs to the session (HOME, TERM, ...) is left out with a warning
// on stderr, as is one whose name a later --path took; one that would
// change how the command loads code is an error.
func (g *globals) fetchVars(ctx context.Context, c *contextFlags, sel *pathFlags) ([]export.Var, error) {
	client, err := g.client(ctx)
	if err != nil {
		return nil, err
	}
	if client.Token == "" {
		return nil, errNotLoggedIn
	}
	var fallback []string
	if len(sel.paths) == 0 {
		if fallback, err = g.localPaths(); err != nil {
			return nil, err
		}
	}
	paths, err := sel.selected(fallback)
	if err != nil {
		return nil, err
	}
	wc, err := g.resolveContext(ctx, client, c)
	if err != nil {
		return nil, err
	}
	rows, err := client.ExportSecrets(ctx, wc.scope, paths, sel.recursive)
	if err != nil {
		return nil, err
	}
	secrets := make([]export.Secret, 0, len(rows))
	for _, s := range rows {
		secrets = append(secrets, export.Secret{Path: s.Path, Key: s.Key, Value: s.Value})
	}
	vars, dropped, shadowed, err := export.Map(secrets, paths)
	if err != nil {
		return nil, err
	}
	for _, d := range dropped {
		_, _ = fmt.Fprintf(g.errOut, "%s %s not injected: %s belongs to the session, not the command\n", ui.Fail.Render("Warning:"), ui.Clean(d.Address()), ui.Clean(d.Name))
	}
	for _, s := range shadowed {
		_, _ = fmt.Fprintf(g.errOut, "%s %s not injected: %s takes the name %s\n", ui.Fail.Render("Warning:"), ui.Clean(s.Var.Address()), ui.Clean(s.By.Address()), ui.Clean(s.Var.Name))
	}
	return vars, nil
}
