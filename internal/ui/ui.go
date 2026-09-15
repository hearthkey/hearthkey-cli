// Package ui renders CLI output: styled text and tables for humans, JSON for machines.
package ui

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"
	"github.com/muesli/termenv"
)

// Palette: ember tones on a neutral base.
var (
	Ember  = lipgloss.AdaptiveColor{Light: "#B8461B", Dark: "#F28C4C"}
	Ash    = lipgloss.AdaptiveColor{Light: "#6B6B6B", Dark: "#9A9A9A"}
	Good   = lipgloss.AdaptiveColor{Light: "#1F7A4D", Dark: "#4CC38A"}
	Bad    = lipgloss.AdaptiveColor{Light: "#B42318", Dark: "#F97066"}
	Border = lipgloss.AdaptiveColor{Light: "#D0D0D0", Dark: "#3A3A3A"}

	Title  = lipgloss.NewStyle().Bold(true).Foreground(Ember)
	Muted  = lipgloss.NewStyle().Foreground(Ash)
	OK     = lipgloss.NewStyle().Foreground(Good)
	Fail   = lipgloss.NewStyle().Foreground(Bad)
	Header = lipgloss.NewStyle().Bold(true).Foreground(Ember)
	Cell   = lipgloss.NewStyle().Padding(0, 1)
)

// DisableColor forces plain output (also honored automatically for NO_COLOR and non-TTYs).
func DisableColor() { lipgloss.SetColorProfile(termenv.Ascii) }

// control reports a rune the terminal would act on rather than show: the
// C0 range apart from tab and newline, DEL and the C1 range, which escape
// sequences, cursor movement and OSC title or clipboard writes are built
// from.
func control(r rune) bool {
	return (r < 0x20 && r != '\t' && r != '\n') || r == 0x7f || (0x80 <= r && r <= 0x9f)
}

// Clean drops control characters from text that came from the server, so a
// key, comment or name cannot rewrite what the terminal shows; bytes that
// are not valid UTF-8 become U+FFFD, as they would on screen. Table,
// KeyValues and Successf clean every cell themselves; call Clean where a
// server string is printed some other way. Styles are applied after
// cleaning, never before, since Clean removes them too.
func Clean(s string) string {
	return strings.Map(func(r rune) rune {
		if control(r) {
			return -1
		}
		return r
	}, s)
}

// Escape shows control characters as Go escapes (\x1b, \r) instead of
// dropping them, for a value printed whole on a terminal. Bytes that are not
// valid UTF-8 are escaped too (\x9b), since a terminal may still read a
// bare C1 byte as a control; everything else passes through unchanged.
func Escape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && n == 1:
			fmt.Fprintf(&b, "\\x%02x", s[i])
		case control(r):
			q := strconv.QuoteRune(r)
			b.WriteString(q[1 : len(q)-1])
		default:
			b.WriteString(s[i : i+n])
		}
		i += n
	}
	return b.String()
}

// Cells that carry no server data, such as "(empty)" or "never", and status
// words are marked so the renderers can style them after cleaning. The
// marks are control bytes: Clean strips them from anything the server
// sent, and a server string that starts with one is at worst shown in that
// style, cleaned like any other.
const (
	markDim  = "\x00"
	markGood = "\x01"
	markBad  = "\x02"
)

// Dim marks a placeholder cell for Table or KeyValues to render muted.
func Dim(s string) string { return markDim + s }

// cell cleans one cell or value and applies the style its mark asks for.
func cell(s string) string {
	switch {
	case strings.HasPrefix(s, markDim):
		return Muted.Render(Clean(s))
	case strings.HasPrefix(s, markGood):
		return OK.Render(Clean(s))
	case strings.HasPrefix(s, markBad):
		return Fail.Render(Clean(s))
	}
	return Clean(s)
}

// Table renders rows under headers with a rounded border. Every cell is
// cleaned of control characters first.
func Table(headers []string, rows [][]string) string {
	clean := make([][]string, len(rows))
	for i, row := range rows {
		clean[i] = make([]string, len(row))
		for j, c := range row {
			clean[i][j] = cell(c)
		}
	}
	return table.New().
		Border(lipgloss.RoundedBorder()).
		BorderStyle(lipgloss.NewStyle().Foreground(Border)).
		Headers(headers...).
		Rows(clean...).
		StyleFunc(func(row, _ int) lipgloss.Style {
			if row == table.HeaderRow {
				return Header.Padding(0, 1)
			}
			return Cell
		}).
		String()
}

// KeyValues renders aligned "key  value" lines. Every value is cleaned of
// control characters first.
func KeyValues(pairs [][2]string) string {
	width := 0
	for _, p := range pairs {
		width = max(width, lipgloss.Width(p[0]))
	}
	key := Muted.Width(width + 2)
	out := ""
	for _, p := range pairs {
		out += key.Render(p[0]) + cell(p[1]) + "\n"
	}
	return out
}

// JSON writes v as indented JSON.
func JSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// Status marks a health-like word for KeyValues to color green or red.
func Status(s string) string {
	if s == "ok" {
		return markGood + s
	}
	return markBad + s
}

// Successf prints a green check line; the message is cleaned of control
// characters.
func Successf(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintln(w, OK.Render("✓")+" "+Clean(fmt.Sprintf(format, args...)))
}
