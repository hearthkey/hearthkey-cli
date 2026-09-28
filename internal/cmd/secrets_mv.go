package cmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newSecretsMvCmd(g *globals, c *contextFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mv ADDRESS NEW_ADDRESS",
		Short: "Move a secret to a different folder, keeping its key",
		Long: `Moves the secret into NEW_ADDRESS's folder, in this environment only:
the other environments keep their copies where they are. The key must stay
the same: renaming a key is a delete and a set, and NEW_ADDRESS with a
different key is refused rather than doing that. mv never creates folders;
make the destination first with "hk folders create".`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			addr, err := parseAddress(args[0])
			if err != nil {
				return err
			}
			newAddr, err := parseAddress(args[1])
			if err != nil {
				return err
			}
			if newAddr.Key != addr.Key {
				return fmt.Errorf("renaming a key is delete and set, not mv: `hk secrets rm %s` then `hk secrets set %s`", addr, newAddr)
			}
			if newAddr.Path == addr.Path {
				return fmt.Errorf("nothing to move: %s is already in %s", addr, addr.Path)
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			wc, err := g.resolveContext(cmd.Context(), client, c)
			if err != nil {
				return err
			}
			moved, err := client.MoveSecrets(cmd.Context(), wc.scope, addr.Path, newAddr.Path, []string{addr.Key})
			if err != nil {
				return secretExistsHint(err, newAddr)
			}
			if moved == 0 {
				return fmt.Errorf("nothing moved: %s not found in %s:%s", addr, wc.project.label, wc.scope.Environment)
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), map[string]any{
					"path": addr.Path, "key": addr.Key, "toPath": newAddr.Path, "moved": moved,
				})
			}
			ui.Successf(cmd.OutOrStdout(), "moved %s to %s in %s:%s", addr, newAddr, wc.project.label, wc.scope.Environment)
			return nil
		},
	}
	return cmd
}

// secretExistsHint adds the next step to the server's refusal: mv never
// overwrites, so a destination that already holds a secret with this key
// needs it removed first, or a different destination.
func secretExistsHint(err error, newAddr api.Address) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) || apiErr.Code != api.ErrSecretExists {
		return err
	}
	dest := newAddr
	if p, ok := apiErr.Params["path"].(string); ok && p != "" {
		dest.Path = ui.Clean(p)
	}
	if k, ok := apiErr.Params["key"].(string); ok && k != "" {
		dest.Key = ui.Clean(k)
	}
	return withHint(err, fmt.Sprintf("The destination already has a secret with that key: remove it with `hk secrets rm %s`, or move to a different destination", dest))
}
