package cmd

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newSecretsDiffCmd(g *globals, c *contextFlags) *cobra.Command {
	var rawPath string
	var recursive bool
	cmd := &cobra.Command{
		Use:   "diff ENV ENV [--path PATH] [-r]",
		Short: "Compare which keys exist, and whether their values differ, between two environments",
		Long: `Lists every key under --path (the root folder by default, and with -r
everything beneath it) from secrets:overview, and for each says whether it
is set in both environments, missing in one, or not describable in one.
Where a key is set in both and its value can be read in both, the values
are compared locally and never printed: the command says only whether they
differ.`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("env") {
				return errors.New("diff takes its two environments as arguments, not --env")
			}
			path, err := cleanFolderPath(rawPath)
			if err != nil {
				return err
			}
			client, err := g.client(cmd.Context())
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			p, err := g.resolveProject(ctx, client, c)
			if err != nil {
				return err
			}
			envs := [2]string{args[0], args[1]}
			ov, infos, err := gatherDiffKeys(ctx, client, p.ref, path, envs, recursive)
			if err != nil {
				return err
			}
			if err := checkDiffEnvironments(ov, envs); err != nil {
				return err
			}
			sort.Slice(infos, func(i, j int) bool {
				if infos[i].path != infos[j].path {
					return infos[i].path < infos[j].path
				}
				return infos[i].key < infos[j].key
			})
			rows := make([]diffRow, len(infos))
			for i, info := range infos {
				rows[i] = buildDiffRow(ctx, client, p.ref, envs, info)
			}

			out := cmd.OutOrStdout()
			if g.json() {
				list := make([]map[string]any, 0, len(rows))
				for _, r := range rows {
					list = append(list, map[string]any{
						"path": r.path, "key": r.key, envs[0]: r.cellA, envs[1]: r.cellB, "status": r.note,
					})
				}
				return ui.JSON(out, map[string]any{"path": ov.Path, "keys": list})
			}
			headers := []string{"KEY", envs[0], envs[1], ""}
			table := make([][]string, 0, len(rows))
			for _, r := range rows {
				addr := api.Address{Path: r.path, Key: r.key}
				table = append(table, []string{addr.String(), r.cellA, r.cellB, r.note})
			}
			_, _ = fmt.Fprintln(out, ui.Table(headers, table))
			return nil
		},
	}
	cmd.Flags().StringVar(&rawPath, "path", "", "folder to compare, with or without the leading slash (the root folder by default)")
	cmd.Flags().BoolVarP(&recursive, "recursive", "r", false, "include the folders beneath --path")
	return cmd
}

// diffKeyInfo is one key found under the compared path, with whether it is
// present in each of the two named environments; nil means the caller may
// not describe it there.
type diffKeyInfo struct {
	path string
	key  string
	a, b *bool
}

// gatherDiffKeys walks secrets:overview from path down, following every
// subfolder when recursive is set, and returns the top overview (for the
// environments it lists) alongside every key found.
func gatherDiffKeys(ctx context.Context, client *api.Client, project, path string, envs [2]string, recursive bool) (api.Overview, []diffKeyInfo, error) {
	ov, err := client.SecretsOverview(ctx, project, path, api.Page{})
	if err != nil {
		return api.Overview{}, nil, err
	}
	infos := make([]diffKeyInfo, 0, len(ov.Keys))
	for _, k := range ov.Keys {
		infos = append(infos, diffKeyInfo{path: ov.Path, key: k.Key, a: k.Present[envs[0]], b: k.Present[envs[1]]})
	}
	if recursive {
		for _, f := range ov.Folders {
			_, sub, err := gatherDiffKeys(ctx, client, project, joinFolder(ov.Path, f.Name), envs, true)
			if err != nil {
				return api.Overview{}, nil, err
			}
			infos = append(infos, sub...)
		}
	}
	return ov, infos, nil
}

// joinFolder appends one folder name, from an overview's "folders" list, to
// the path it was found under.
func joinFolder(path, name string) string {
	if path == "" || path == "/" {
		return "/" + name
	}
	return path + "/" + name
}

// checkDiffEnvironments refuses before any value is fetched when either
// named environment is not one secrets:overview knows about.
func checkDiffEnvironments(ov api.Overview, envs [2]string) error {
	have := make(map[string]bool, len(ov.Environments))
	names := make([]string, 0, len(ov.Environments))
	for _, e := range ov.Environments {
		have[e.Slug] = true
		names = append(names, e.Slug)
	}
	for _, e := range envs {
		if !have[e] {
			return fmt.Errorf("no environment %q in this project; it has %s", e, strings.Join(names, ", "))
		}
	}
	return nil
}

// diffRow is one line of "secrets diff" output: the address, what each
// environment's column shows, and the note describing the comparison.
type diffRow struct {
	path, key    string
	cellA, cellB string
	note         string
}

// presentCell renders one environment's column: "set" when the key is
// there, "-" when it is missing, and "no access" when the caller cannot
// even describe it, so the two never look alike. Plain text: this also
// feeds the -o json output, which must carry no rendering marks.
func presentCell(p *bool) string {
	switch {
	case p == nil:
		return "no access"
	case *p:
		return "set"
	default:
		return "-"
	}
}

// buildDiffRow decides the note for one key: whether it is missing,
// unreadable, or, when it can be read in both environments, whether the
// values differ. Values are compared locally and never returned.
func buildDiffRow(ctx context.Context, client *api.Client, project string, envs [2]string, k diffKeyInfo) diffRow {
	row := diffRow{path: k.path, key: k.key, cellA: presentCell(k.a), cellB: presentCell(k.b)}
	addr := api.Address{Path: k.path, Key: k.key}
	switch {
	case k.a == nil && k.b == nil:
		row.note = "no access"
	case k.a == nil:
		row.note = "no access in " + envs[0]
	case k.b == nil:
		row.note = "no access in " + envs[1]
	case !*k.a && !*k.b:
		row.note = "missing in both"
	case !*k.a:
		row.note = "missing in " + envs[0]
	case !*k.b:
		row.note = "missing in " + envs[1]
	default:
		// Present in both: try to read the value in both and compare
		// locally. Without readValue in one of them, say only "present".
		va, erra := client.GetSecret(ctx, api.Scope{Project: project, Environment: envs[0]}, addr, 0)
		vb, errb := client.GetSecret(ctx, api.Scope{Project: project, Environment: envs[1]}, addr, 0)
		switch {
		case erra != nil || errb != nil || va.SecretValueHidden || vb.SecretValueHidden || va.Value == nil || vb.Value == nil:
			row.note = "present"
		case *va.Value == *vb.Value:
			row.note = "same value"
		default:
			row.note = "values differ"
		}
	}
	return row
}
