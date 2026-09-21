package qr

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// quiet is the light margin the standard requires around a symbol; without
// it a reader may not find the code at all.
const quiet = 4

// paper draws the symbol as ink on paper whatever the terminal's own
// colours are, since a code drawn light on dark is one many phone cameras
// will not read. A terminal with no colour (NO_COLOR, --no-color, a pipe)
// gets the block characters alone, which reads on a light terminal.
var paper = lipgloss.NewStyle().Foreground(lipgloss.Color("0")).Background(lipgloss.Color("15"))

// String draws the code with half-block characters, two module rows to a
// line, so the symbol stays roughly square on a terminal and a version 10
// symbol still fits in 80 columns. Dark modules are the ink.
func (c Code) String() string {
	width := c.Size + 2*quiet
	var b strings.Builder
	for row := -quiet; row < c.Size+quiet; row += 2 {
		var line strings.Builder
		for col := -quiet; col < c.Size+quiet; col++ {
			switch top, bottom := c.dark(row, col), c.dark(row+1, col); {
			case top && bottom:
				line.WriteRune('█')
			case top:
				line.WriteRune('▀')
			case bottom:
				line.WriteRune('▄')
			default:
				line.WriteRune(' ')
			}
		}
		b.WriteString(paper.Width(width).Render(line.String()))
		b.WriteByte('\n')
	}
	return b.String()
}

// dark reports whether a module is dark; anything outside the symbol is the
// quiet zone, which is light.
func (c Code) dark(row, col int) bool {
	if row < 0 || row >= c.Size || col < 0 || col >= c.Size {
		return false
	}
	return c.Modules[row][col]
}
