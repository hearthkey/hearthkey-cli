// Package ui renders CLI output: styled text and tables for humans, JSON for machines.
package ui

import (
	"encoding/json"
	"fmt"
	"io"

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

// Table renders rows under headers with a rounded border.
func Table(headers []string, rows [][]string) string {
	return table.New().
		Border(lipgloss.RoundedBorder()).
		BorderStyle(lipgloss.NewStyle().Foreground(Border)).
		Headers(headers...).
		Rows(rows...).
		StyleFunc(func(row, _ int) lipgloss.Style {
			if row == table.HeaderRow {
				return Header.Padding(0, 1)
			}
			return Cell
		}).
		String()
}

// KeyValues renders aligned "key  value" lines.
func KeyValues(pairs [][2]string) string {
	width := 0
	for _, p := range pairs {
		width = max(width, lipgloss.Width(p[0]))
	}
	key := Muted.Width(width + 2)
	out := ""
	for _, p := range pairs {
		out += key.Render(p[0]) + p[1] + "\n"
	}
	return out
}

// JSON writes v as indented JSON.
func JSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// Status colors a health-like word.
func Status(s string) string {
	if s == "ok" {
		return OK.Render(s)
	}
	return Fail.Render(s)
}

// Successf prints a green check line.
func Successf(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintln(w, OK.Render("✓")+" "+fmt.Sprintf(format, args...))
}
