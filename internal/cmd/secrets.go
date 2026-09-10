package cmd

import (
	"fmt"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

func newSecretsCmd(g *globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "secrets",
		Short: "Read and write secrets",
		Long: `Secrets are a flat namespace of keys; "/" is a separator by convention
(jellyfin/DB_PASSWORD). Every write is a new version and history is kept.`,
	}
	cmd.AddCommand(
		newSecretsListCmd(g),
		newSecretsGetCmd(g),
		newSecretsSetCmd(g),
		newSecretsRmCmd(g),
		newSecretsHistoryCmd(g),
	)
	return cmd
}

func newSecretsListCmd(g *globals) *cobra.Command {
	var prefix string
	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List keys with their version and comment, never values",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := g.client()
			if err != nil {
				return err
			}
			list, err := client.ListSecrets(cmd.Context(), prefix)
			if err != nil {
				return err
			}
			if g.json() {
				return ui.JSON(cmd.OutOrStdout(), list)
			}
			out := cmd.OutOrStdout()
			if len(list.Secrets) == 0 {
				_, _ = fmt.Fprintln(out, ui.Muted.Render("no secrets"))
				return nil
			}
			rows := make([][]string, 0, len(list.Secrets))
			for _, s := range list.Secrets {
				rows = append(rows, []string{s.Key, strconv.Itoa(s.Version), relativeTime(s.UpdatedAt), s.Comment})
			}
			_, _ = fmt.Fprintln(out, ui.Table([]string{"KEY", "VERSION", "UPDATED", "COMMENT"}, rows))
			if list.Truncated {
				_, _ = fmt.Fprintln(out, ui.Muted.Render(fmt.Sprintf("showing the first %d; narrow with --prefix", list.Limit)))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&prefix, "prefix", "", "only keys starting with this prefix")
	return cmd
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
