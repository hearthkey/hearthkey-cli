package cmd

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newSecretsCmd(g *globals) *cobra.Command {
	var flags listFlags
	cmd := &cobra.Command{
		Use:   "secrets",
		Short: "Read and write secrets (lists them when run on its own)",
		Long: `Secrets are a flat namespace of keys; "/" is a separator by convention
(jellyfin/DB_PASSWORD). Every write is a new version and history is kept.
Run without a subcommand, this lists them.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return flags.run(cmd, g) },
	}
	flags.bind(cmd.Flags())
	cmd.AddCommand(
		newSecretsListCmd(g),
		newSecretsGetCmd(g),
		newSecretsSetCmd(g),
		newSecretsRmCmd(g),
		newSecretsHistoryCmd(g),
	)
	return cmd
}

// listFlags are shared by "hk secrets" and "hk secrets list".
type listFlags struct {
	prefix     string
	hideValues bool
	flagSet    *pflag.FlagSet
}

func (f *listFlags) bind(fs *pflag.FlagSet) {
	f.flagSet = fs
	fs.StringVar(&f.prefix, "prefix", "", "only keys starting with this prefix")
	fs.BoolVar(&f.hideValues, "hide-values", false, "leave values out (also: hk config set hide-values true)")
}

// hide resolves the flag over the config file: an explicit flag wins either
// way, so --hide-values=false shows values even when the config hides them.
func (f *listFlags) hide(g *globals) bool {
	if f.flagSet != nil && f.flagSet.Changed("hide-values") {
		return f.hideValues
	}
	return g.cfg.HideValues
}

func newSecretsListCmd(g *globals) *cobra.Command {
	var flags listFlags
	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List secrets with their version, comment and value",
		Long: `Shows every readable secret. Values are included unless --hide-values is
given or the config sets hide-values; then only keys, versions and comments
are fetched and the server never sends a value.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return flags.run(cmd, g) },
	}
	flags.bind(cmd.Flags())
	return cmd
}

// listRow is one table row; Value is unset when values are hidden.
type listRow struct {
	Key       string    `json:"key"`
	Version   int       `json:"version"`
	Comment   string    `json:"comment"`
	UpdatedAt time.Time `json:"updatedAt"`
	Value     *string   `json:"value,omitempty"`
}

func (f *listFlags) run(cmd *cobra.Command, g *globals) error {
	client, err := g.client(cmd.Context())
	if err != nil {
		return err
	}
	hide := f.hide(g)

	var rows []listRow
	var limit int
	var truncated bool
	if hide {
		list, err := client.ListSecrets(cmd.Context(), f.prefix)
		if err != nil {
			return err
		}
		limit, truncated = list.Limit, list.Truncated
		for _, s := range list.Secrets {
			rows = append(rows, listRow{Key: s.Key, Comment: s.Comment, Version: s.Version, UpdatedAt: s.UpdatedAt})
		}
	} else {
		// Values come from the export call, which returns everything the
		// table needs in one round trip and applies the same read scope.
		var prefixes []string
		if f.prefix != "" {
			prefixes = []string{f.prefix}
		}
		exp, err := client.ExportSecrets(cmd.Context(), prefixes)
		if err != nil {
			return err
		}
		limit, truncated = exp.Limit, exp.Truncated
		for _, s := range exp.Secrets {
			v := s.Value
			rows = append(rows, listRow{Key: s.Key, Value: &v, Comment: s.Comment, Version: s.CurrentVersion, UpdatedAt: s.UpdatedAt})
		}
	}
	if rows == nil {
		rows = []listRow{}
	}

	if g.json() {
		return ui.JSON(cmd.OutOrStdout(), map[string]any{"secrets": rows, "limit": limit, "truncated": truncated})
	}
	out := cmd.OutOrStdout()
	// Column order: the value sits next to the key when shown; the
	// bookkeeping columns follow.
	headers := []string{"KEY", "COMMENT", "VERSION", "UPDATED"}
	if !hide {
		headers = []string{"KEY", "VALUE", "COMMENT", "VERSION", "UPDATED"}
	}
	table := make([][]string, 0, len(rows))
	for _, r := range rows {
		row := []string{r.Key}
		if !hide {
			row = append(row, displayValue(*r.Value))
		}
		row = append(row, r.Comment, strconv.Itoa(r.Version), relativeTime(r.UpdatedAt))
		table = append(table, row)
	}
	_, _ = fmt.Fprintln(out, ui.Table(headers, table))
	if truncated {
		_, _ = fmt.Fprintln(out, ui.Muted.Render(fmt.Sprintf("showing the first %d; narrow with --prefix", limit)))
	}
	return nil
}

// maxValueWidth keeps the value column readable; "hk secrets get" prints it whole.
const maxValueWidth = 48

// displayValue fits a value on one table line.
func displayValue(v string) string {
	if v == "" {
		return ui.Muted.Render("(empty)")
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
