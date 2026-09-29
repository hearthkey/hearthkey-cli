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
	total  *int
	// offset is how many rows come before the first one shown, nil when
	// the server did not say.
	offset *int
	// prev is where the page before these rows starts, with the same
	// --limit; empty when there is none or it is not known.
	prev string
	// fromCursor is set when the rows started at --cursor, so the rows
	// before them are not known unless the server gave an offset.
	fromCursor bool
}

// endOf describes where l stops. When the server gave no total and the
// whole list arrived, the rows are the total, and they start at the first.
func endOf[T any](plural string, l api.List[T], p api.Page) listEnd {
	end := listEnd{plural: plural, shown: len(l.Items), next: l.NextCursor, total: l.TotalCount,
		offset: l.Offset, prev: l.PrevCursor, fromCursor: p.Cursor != ""}
	if end.total == nil && end.next == "" && !end.fromCursor {
		n := end.shown
		end.total = &n
	}
	if end.offset == nil && end.total != nil && end.shown == *end.total && !end.fromCursor {
		end.offset = new(int)
	}
	return end
}

// wholeList is the end of n rows a command gathered in full itself, from
// several listings, so they are every row there is.
func wholeList(plural string, n int) listEnd {
	return listEnd{plural: plural, shown: n, total: &n, offset: new(int)}
}

// envelope is what every list command prints for -o json: the rows under
// their plural, the cursor the rest start at (null when there are none),
// how many rows there are in all and how many come before these (each null
// when the server did not say), and the cursor of the page before these
// (null when there is none).
func (e listEnd) envelope(rows any) map[string]any {
	out := map[string]any{e.plural: rows, "nextCursor": nil, "totalCount": e.total, "offset": e.offset, "prevCursor": nil}
	if e.next != "" {
		out["nextCursor"] = e.next
	}
	if e.prev != "" {
		out["prevCursor"] = e.prev
	}
	return out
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
	var head string
	switch {
	case e.offset != nil && e.total != nil:
		head = fmt.Sprintf("Showing %d–%d of %d %s.", *e.offset+1, *e.offset+e.shown, *e.total, e.plural)
	case e.next == "" && e.total != nil:
		head = fmt.Sprintf("Showing the last %d of %d %s.", e.shown, *e.total, e.plural)
	case e.next == "":
		head = fmt.Sprintf("Showing the last %d %s.", e.shown, e.plural)
	case e.total != nil && !e.fromCursor && *e.total > e.shown:
		head = fmt.Sprintf("Showing %d of %d %s, %d left.", e.shown, *e.total, e.plural, *e.total-e.shown)
	case e.total != nil:
		head = fmt.Sprintf("Showing %d more of %d %s, and more are left.", e.shown, *e.total, e.plural)
	default:
		head = fmt.Sprintf("Showing %d %s, and more are left.", e.shown, e.plural)
	}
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
