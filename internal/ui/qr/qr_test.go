package qr

import (
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// goldenURI is the otpauth URI P2 gives as an example, with the secret from
// C06's sample; goldenMatrix is what this encoder makes of it at level M.
// The matrix is a known answer twice over: it is module for module what
// python-qrcode 8.2 encodes the same URI to in byte mode at level M, and
// zxing-cpp reads it back as exactly goldenURI, at level M. A change that
// moves a single module here is a change a reader will notice.
const goldenURI = "otpauth://totp/Hearthkey:erik%40example.com?secret=JBSWY3DPEHPK3PXP6QTM2ZLA7RNCVX4E&issuer=Hearthkey"

var goldenMatrix = []string{
	"#######.####.##.#.#.###...#...#.#.#######",
	"#.....#.####.#####..#.##..#..##.#.#.....#",
	"#.###.#..##.#.#.#.#....#.##.#.##..#.###.#",
	"#.###.#.####..#.#.#.#.#.####.#....#.###.#",
	"#.###.#..#..##.##.###.#.#..##.##..#.###.#",
	"#.....#....###..#..#.##.##..#####.#.....#",
	"#######.#.#.#.#.#.#.#.#.#.#.#.#.#.#######",
	"........#....#..###.......#####.#........",
	"#.##.###..###.##.#.###..#..#.#.#..#..#.##",
	".#........##.#..##.#####....####...####.#",
	"....#.###.######.##...#####..##.#.##.#...",
	".#...#..##.#..##..###....##...#..###....#",
	"##.#.###..#....##.....#.####.#.#...#.####",
	"#...##.#...#.#.#.....#..#.###.##.###...#.",
	".##.####.##..######..##.#.#..#.####....##",
	"#....#.##....#....####.##..##...#..###..#",
	".#..####...###..####..#.#...#....#..#....",
	"#..##...####...#.#.#####.##...####.#.....",
	"...#.#####....##.#..##...#.#.##..#.####..",
	"#.#.##.#.#...#.#...#..###.#..#..#..#.##.#",
	"#.#.#.###....#..#.###.###.####...##.#...#",
	"####.#.....##..#.#####.#.##..#.#######.##",
	"..###.###.#.##........####..#.#.#..##.##.",
	".#..##.#######.##..##.#####...##..##....#",
	"......#.#.#####.##....###.####.##...#....",
	"##..#...#..#.#..#..#....#########....###.",
	".#...###...##....#.####.#.#....#..####.##",
	"##.#...#...#.##...##.##...#.#.#...#.##.##",
	".#...##...#..##..###.###.#.#..##.#..##.#.",
	".##..#.#.##.#..#...#.#.###.#....##...####",
	"#.###.#..#..#######.###.#..#.##.#..####..",
	"...###..#....##..##.#..#.....####.....#.#",
	".#....#.#.##.#.##.###..#.###..#########.#",
	"........##.#..#....#......####..#...#.#.#",
	"#######.##...#.###...###.....##.#.#.####.",
	"#.....#.##.##..#..##.##.##..#.#.#...##.##",
	"#.###.#...######..#..##..###....#######..",
	"#.###.#.#.#..#.##.##.#...#####.###.####.#",
	"#.###.#.#.#..##.#.##..#.##..#.#....#...##",
	"#.....#..#####..##.#.#.....##.###...#..#.",
	"#######.#.##.....##.###..#.#..####.#...#.",
}

func TestEncodeMatchesGolden(t *testing.T) {
	c, err := Encode(goldenURI)
	if err != nil {
		t.Fatal(err)
	}
	if c.Version != 6 || c.Size != 41 {
		t.Fatalf("version %d size %d, want version 6 size 41", c.Version, c.Size)
	}
	for row, want := range goldenMatrix {
		got := render(c.Modules[row])
		if got != want {
			t.Errorf("row %d\n got %s\nwant %s", row, got, want)
		}
	}
}

func render(row []bool) string {
	var b strings.Builder
	for _, dark := range row {
		if dark {
			b.WriteByte('#')
			continue
		}
		b.WriteByte('.')
	}
	return b.String()
}

// The smallest version that holds the data is the one used, and nothing
// past version 10 is encoded at all.
func TestEncodeChoosesVersion(t *testing.T) {
	for _, tc := range []struct {
		length, version int
	}{{1, 1}, {14, 1}, {15, 2}, {26, 2}, {27, 3}, {180, 9}, {181, 10}, {213, 10}} {
		c, err := Encode(strings.Repeat("a", tc.length))
		if err != nil {
			t.Fatalf("%d bytes: %v", tc.length, err)
		}
		if c.Version != tc.version {
			t.Errorf("%d bytes: version %d, want %d", tc.length, c.Version, tc.version)
		}
		if c.Size != 17+4*tc.version {
			t.Errorf("%d bytes: size %d for version %d", tc.length, c.Size, c.Version)
		}
	}
	if _, err := Encode(strings.Repeat("a", 214)); !errors.Is(err, ErrTooLong) {
		t.Fatalf("214 bytes: %v, want ErrTooLong", err)
	}
}

// Both copies of the format information say level M and the same mask, and
// the mask is one of the eight; a reader takes whichever copy it can see.
func TestFormatInformation(t *testing.T) {
	for _, text := range []string{"A", goldenURI, strings.Repeat("a", 213)} {
		c, err := Encode(text)
		if err != nil {
			t.Fatal(err)
		}
		first, second := c.formatCopies()
		if first != second {
			t.Errorf("%d bytes: format copies %05b and %05b differ", len(text), first, second)
		}
		if level, mask := first>>3, first&7; level != formatEC || mask > 7 {
			t.Errorf("%d bytes: level %02b mask %d, want level 00 (M)", len(text), level, mask)
		}
	}
}

// formatCopies reads the five format bits (the error-correction level and
// the mask) back out of the symbol, from each of the two places they are
// written.
func (c Code) formatCopies() (first, second int) {
	read := func(bits []bool) int {
		v := 0
		for i, dark := range bits {
			if dark {
				v |= 1 << i
			}
		}
		return (v ^ 0x5412) >> 10
	}
	a := make([]bool, 0, 15)
	for i := range 6 {
		a = append(a, c.Modules[i][8])
	}
	a = append(a, c.Modules[7][8], c.Modules[8][8], c.Modules[8][7])
	for i := 9; i < 15; i++ {
		a = append(a, c.Modules[8][14-i])
	}
	b := make([]bool, 0, 15)
	for i := range 8 {
		b = append(b, c.Modules[8][c.Size-1-i])
	}
	for i := 8; i < 15; i++ {
		b = append(b, c.Modules[c.Size-15+i][8])
	}
	return read(a), read(b)
}

// Every version carries the patterns a reader looks for first: three finder
// patterns, the two timing lines, and the module that is always dark.
func TestFunctionPatterns(t *testing.T) {
	for version := minVersion; version <= maxVersion; version++ {
		c, err := Encode(strings.Repeat("a", dataCodewords[version]-3))
		if err != nil {
			t.Fatal(err)
		}
		if c.Version != version {
			t.Fatalf("version %d, want %d", c.Version, version)
		}
		for _, corner := range [][2]int{{0, 0}, {0, c.Size - 7}, {c.Size - 7, 0}} {
			for dr := range 7 {
				for dc := range 7 {
					ring := max(abs(dr-3), abs(dc-3))
					want := ring != 2
					if got := c.Modules[corner[0]+dr][corner[1]+dc]; got != want {
						t.Fatalf("version %d: finder at %v module (%d,%d) = %v", version, corner, dr, dc, got)
					}
				}
			}
		}
		for i := 8; i < c.Size-8; i++ {
			if c.Modules[6][i] != (i%2 == 0) || c.Modules[i][6] != (i%2 == 0) {
				t.Fatalf("version %d: timing pattern at %d", version, i)
			}
		}
		if !c.Modules[c.Size-8][8] {
			t.Fatalf("version %d: the always-dark module is light", version)
		}
	}
}

// The drawing is half-block characters: two module rows to a line, with the
// four-module quiet zone a reader needs around the symbol.
func TestString(t *testing.T) {
	lipgloss.SetColorProfile(termenv.Ascii)
	c := Code{Version: 1, Size: 4, Modules: [][]bool{
		{true, false, false, false},
		{false, true, false, false},
		{true, true, false, false},
		{false, false, false, false},
	}}
	lines := strings.Split(strings.TrimRight(c.String(), "\n"), "\n")
	want := []string{
		"            ", // the quiet zone above the symbol
		"            ",
		"    ▀▄      ", // module rows 0 and 1
		"    ▀▀      ", // rows 2 and 3, whose light row below leaves half blocks
		"            ",
		"            ",
	}
	if len(lines) != len(want) {
		t.Fatalf("%d lines, want %d:\n%s", len(lines), len(want), strings.Join(lines, "\n"))
	}
	for i, w := range want {
		if lines[i] != w {
			t.Errorf("line %d = %q, want %q", i, lines[i], w)
		}
	}
}

// A real code is drawn inside 80 columns even at its largest, which is what
// the half blocks are for.
func TestStringFitsATerminal(t *testing.T) {
	lipgloss.SetColorProfile(termenv.Ascii)
	c, err := Encode(strings.Repeat("a", 213))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimRight(c.String(), "\n"), "\n") {
		if w := len([]rune(line)); w != c.Size+2*quiet || w > 80 {
			t.Fatalf("line of %d columns for a version %d symbol", w, c.Version)
		}
	}
}
