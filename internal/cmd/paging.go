package cmd

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/hearthkey/hearthkey-cli/internal/api"
	"github.com/hearthkey/hearthkey-cli/internal/ui"
)

// pageFlags are --limit and --cursor, which every list command takes. A
// list prints every row by default; --limit stops after N of them, across
// as many server pages as that takes, and --cursor starts where an earlier
// run stopped.
type pageFlags struct {
	limit  limitValue
	cursor string
}

func (f *pageFlags) bind(fs *pflag.FlagSet) {
	fs.Var(&f.limit, "limit", "stop after N rows (every row by default)")
	fs.StringVar(&f.cursor, "cursor", "", "start at CURSOR, as printed by an earlier run that stopped with rows left")
}

// page checks --limit and turns both flags into the api.Page they select.
// Callers ask for it before anything goes over the wire.
func (f *pageFlags) page() (api.Page, error) {
	p := api.Page{Cursor: f.cursor}
	if f.limit.set {
		n, err := strconv.Atoi(f.limit.raw)
		if err != nil || n < 1 {
			return api.Page{}, fmt.Errorf("the --limit flag takes a positive whole number, not %q", f.limit.raw)
		}
		p.Limit = n
	}
	return p, nil
}

// limitValue holds --limit as typed, so page can word its own refusal
// rather than pflag's parse error.
type limitValue struct {
	raw string
	set bool
}

func (l *limitValue) String() string     { return l.raw }
func (l *limitValue) Set(s string) error { l.raw, l.set = s, true; return nil }
func (l *limitValue) Type() string       { return "int" }

// listEnd is where a list command's rows stop: what it printed, where they
// sit in the list, where the rest start and how many there are in all.
type listEnd struct {
	// plural names the rows, and is the JSON envelope's key for them.
	plural string
	shown  int
	next   string
	total  int
	// offset is how many rows come before the first one shown.
	offset int
	// prev is where the page before these rows starts, with the same
	// --limit; empty when there is none or it is not known.
	prev string
}

// endOf describes where l stops.
func endOf[T any](plural string, l api.List[T]) listEnd {
	return listEnd{plural: plural, shown: len(l.Items), next: l.NextCursor, total: l.TotalCount,
		offset: l.Offset, prev: l.PrevCursor}
}

// wholeList is the end of n rows a command gathered in full itself, from
// several listings, so they are every row there is.
func wholeList(plural string, n int) listEnd {
	return listEnd{plural: plural, shown: n, total: n}
}

// pageInfo is where the rows sit, in the shape a list response gives it:
// the cursor the rest start at and the cursor of the page before these
// (each null when there is none), how many rows there are in all, and how
// many come before these.
func (e listEnd) pageInfo() api.PageInfo {
	info := api.PageInfo{TotalCount: e.total, Offset: e.offset}
	if e.next != "" {
		info.NextCursor = &e.next
	}
	if e.prev != "" {
		info.PrevCursor = &e.prev
	}
	return info
}

// envelope is what every list command prints for -o json: the rows under
// their plural, beside pageInfo's fields.
func (e listEnd) envelope(rows any) map[string]any {
	info := e.pageInfo()
	return map[string]any{e.plural: rows, "nextCursor": info.NextCursor, "totalCount": info.TotalCount,
		"offset": info.Offset, "prevCursor": info.PrevCursor}
}

// hint tells a person reading text output which rows these are and the
// commands that print the pages beside them: this one again, with the
// arguments and flags it was given and --cursor. It goes to standard
// error, so standard output is only ever the table. It prints nothing when
// there is no page before or after.
func (e listEnd) hint(cmd *cobra.Command, args []string) {
	if e.next == "" && e.prev == "" {
		return
	}
	head := fmt.Sprintf("Showing %d–%d of %d %s.", e.offset+1, e.offset+e.shown, e.total, e.plural)
	w := cmd.ErrOrStderr()
	label := head + " "
	for _, page := range []struct{ name, cursor string }{{"Previous page:", e.prev}, {"Next page:", e.next}} {
		if page.cursor == "" {
			continue
		}
		_, _ = fmt.Fprintln(w, ui.Muted.Render(label+page.name))
		_, _ = fmt.Fprintln(w, "  "+pageCommand(cmd, args, page.cursor))
		label = ""
	}
}

// pageCommand is cmd as it was run, with args and every flag that was set
// except --cursor, and then --cursor cursor. Everything is quoted for a
// POSIX shell, and the cursor, which the server chose, is cleaned first.
func pageCommand(cmd *cobra.Command, args []string, cursor string) string {
	parts := append([]string{"hk"}, strings.Fields(cmd.CommandPath())[1:]...)
	for _, a := range args {
		parts = append(parts, shellQuote(a))
	}
	cmd.Flags().Visit(func(f *pflag.Flag) {
		switch {
		case f.Name == "cursor":
		case f.Value.Type() == "bool":
			if f.Value.String() == "true" {
				parts = append(parts, "--"+f.Name)
			} else {
				parts = append(parts, "--"+f.Name+"=false")
			}
		default:
			values := []string{f.Value.String()}
			if s, ok := f.Value.(pflag.SliceValue); ok {
				values = s.GetSlice()
			}
			for _, v := range values {
				parts = append(parts, "--"+f.Name, shellQuote(v))
			}
		}
	})
	return strings.Join(append(parts, "--cursor", shellQuote(ui.Clean(cursor))), " ")
}

// shellQuote leaves a word made of characters no shell treats specially as
// it is, and wraps anything else in single quotes.
func shellQuote(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./:=@%+,") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// searchPageFlags are --search beside --limit and --cursor, for the list
// commands whose route takes a search and nothing else.
type searchPageFlags struct {
	search string
	page   pageFlags
}

// bind adds the three flags; usage is --search's own, saying what it is
// matched against.
func (f *searchPageFlags) bind(fs *pflag.FlagSet, usage string) {
	fs.StringVar(&f.search, "search", "", usage)
	f.page.bind(fs)
}
