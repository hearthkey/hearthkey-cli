package cmd

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newSecretsCmd(g *globals) *cobra.Command {
	ctxFlags := &contextFlags{}
	var flags listFlags
	cmd := &cobra.Command{
		Use:     "secrets",
		Aliases: []string{"secret"},
		Short:   "Read and write secrets (lists them when run on its own)",
		Long: `A secret lives in one environment of a project, in a folder of the
project's tree, which every environment shares. An address is a folder path
and a key, with or without the leading slash: jellyfin/DB_PASSWORD,
/jellyfin/db/PASSWORD, or TZ for the root folder.
Every write is a new version and history is kept. Run without a subcommand,
this lists them.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return flags.run(cmd, g) },
	}
	ctxFlags.bind(cmd.PersistentFlags())
	flags.bind(ctxFlags, cmd.Flags())
	cmd.AddCommand(
		newSecretsListCmd(g, ctxFlags),
		newSecretsGetCmd(g, ctxFlags),
		newSecretsSetCmd(g, ctxFlags),
		newSecretsRmCmd(g, ctxFlags),
		newSecretsHistoryCmd(g, ctxFlags),
		newSecretsMvCmd(g, ctxFlags),
		newSecretsDiffCmd(g, ctxFlags),
	)
	return cmd
}

// listFlags are shared by "hk secrets" and "hk secrets list".
type listFlags struct {
	ctx        *contextFlags
	sel        pathFlags
	hideValues bool
	search     searchPageFlags
	flagSet    *pflag.FlagSet
}

func (f *listFlags) bind(c *contextFlags, fs *pflag.FlagSet) {
	f.ctx, f.flagSet = c, fs
	f.sel.bind(fs)
	fs.BoolVar(&f.hideValues, "hide-values", false, "leave values out (also: hk config set hide-values true)")
	f.search.bind(fs, "only secrets whose key contains TEXT")
}

// hide resolves the flag over the config file: an explicit flag wins either
// way, so --hide-values=false shows values even when the config hides them.
func (f *listFlags) hide(g *globals) bool {
	if f.flagSet != nil && f.flagSet.Changed("hide-values") {
		return f.hideValues
	}
	return g.cfg.HideValues
}

func newSecretsListCmd(g *globals, c *contextFlags) *cobra.Command {
	var flags listFlags
	cmd := &cobra.Command{
		Use:     "list [--path PATH]... [-r] [--search TEXT] [--limit N] [--cursor CURSOR]",
		Aliases: []string{"ls"},
		Short:   "List secrets with their version, comment and value",
		Long: `Shows every readable secret in the --path folders, and with -r the folders
beneath them; without --path, the root folder. Values are included unless
--hide-values is given or the config sets hide-values; then only keys,
versions and comments are fetched and the server never sends a value.
--limit and --cursor page one folder's listing, so they take a single --path.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return flags.run(cmd, g) },
	}
	flags.bind(c, cmd.Flags())
	return cmd
}

// listRow is one table row; Value is unset when values are hidden.
type listRow struct {
	Path      string    `json:"path"`
	Key       string    `json:"key"`
	Version   int       `json:"version"`
	Comment   string    `json:"comment"`
	UpdatedAt time.Time `json:"updatedAt"`
	Hidden    bool      `json:"secretValueHidden"`
	Value     *string   `json:"value,omitempty"`
}

func (f *listFlags) run(cmd *cobra.Command, g *globals) error {
	page, err := f.search.page.page()
	if err != nil {
		return err
	}
	paths, err := f.sel.selected()
	if err != nil {
		return err
	}
	if len(paths) > 1 && page != (api.Page{}) {
		return errors.New("--limit and --cursor page one folder's listing, so give a single --path")
	}
	ctx := cmd.Context()
	client, err := g.client(ctx)
	if err != nil {
		return err
	}
	wc, err := g.resolveContext(ctx, client, f.ctx)
	if err != nil {
		return err
	}
	hide := f.hide(g)

	// The listing carries the version, comment and who touched it last; the
	// export call carries the values. With --hide-values only the first is
	// made, so no value crosses the wire.
	rows := []listRow{}
	seen := map[api.Address]int{}
	var end listEnd
	for _, path := range paths {
		secrets, err := client.ListSecrets(ctx, wc.scope, api.SecretsQuery{Path: path, Recursive: f.sel.recursive, Search: f.search.search}, page)
		if err != nil {
			return err
		}
		end = endOf("secrets", secrets, page)
		for _, s := range secrets.Items {
			if _, dup := seen[s.Address()]; dup {
				continue // two --path values that overlap under -r
			}
			seen[s.Address()] = len(rows)
			rows = append(rows, listRow{
				Path: s.Path, Key: s.Key, Comment: s.Comment, Version: s.Version,
				UpdatedAt: s.UpdatedAt, Hidden: s.SecretValueHidden,
			})
		}
	}
	if len(paths) > 1 {
		// Several listings merged, overlaps dropped: every row is here, and
		// the rows are the total.
		n := len(rows)
		end = listEnd{plural: "secrets", shown: n, total: &n}
	}
	// A page's values come from the export of its whole folder, the one
	// call that fetches values, and only the page's rows take theirs.
	if !hide {
		values, err := client.ExportSecrets(ctx, wc.scope, paths, f.sel.recursive)
		if err != nil {
			return err
		}
		for _, s := range values {
			if i, ok := seen[api.Address{Path: s.Path, Key: s.Key}]; ok {
				rows[i].Value = &s.Value
			}
		}
	}
	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), end.envelope(rows))
	}
	out := cmd.OutOrStdout()
	// Column order: the address first, then the value beside it when shown,
	// and the bookkeeping columns after.
	headers := []string{"PATH", "KEY", "COMMENT", "VERSION", "UPDATED"}
	if !hide {
		headers = []string{"PATH", "KEY", "VALUE", "COMMENT", "VERSION", "UPDATED"}
	}
	table := make([][]string, 0, len(rows))
	for _, r := range rows {
		row := []string{r.Path, r.Key}
		if !hide {
			row = append(row, listValue(r))
		}
		row = append(row, r.Comment, strconv.Itoa(r.Version), relativeTime(r.UpdatedAt))
		table = append(table, row)
	}
	_, _ = fmt.Fprintln(out, ui.Table(headers, table))
	end.hint(cmd, nil)
	return nil
}

// listValue is the value cell: what the export returned, or a note that the
// caller may see the secret but not read it.
func listValue(r listRow) string {
	if r.Value == nil {
		return ui.Dim("(hidden)")
	}
	return displayValue(*r.Value)
}

// maxValueWidth keeps the value column readable; "hk secrets get" prints it whole.
const maxValueWidth = 48

// displayValue fits a value on one table line.
func displayValue(v string) string {
	if v == "" {
		return ui.Dim("(empty)")
	}
	v = strings.NewReplacer("\r\n", "⏎", "\n", "⏎", "\t", "  ").Replace(v)
	if r := []rune(v); len(r) > maxValueWidth {
		return string(r[:maxValueWidth-1]) + "…"
	}
	return v
}

// relativeTime renders a timestamp as an age for tables.
func relativeTime(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
	return t.Local().Format("2006-01-02")
}
