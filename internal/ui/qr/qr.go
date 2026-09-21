// Package qr encodes short text as a QR code and draws it on a terminal
// with half-block characters. It covers exactly what this CLI needs: byte
// mode, error-correction level M, versions 1 to 10, which is room for a
// 213-byte otpauth:// URI and fits an 80-column terminal. The CLI is a
// static binary with no dependency for this (P0 rule 8), so the encoder
// lives here rather than in a library.
package qr

import (
	"errors"
	"fmt"
)

// Level M is the only error-correction level here: it is what an
// authenticator app's QR code uses, and the one the design asks for.
//
// Tables are indexed by version, 1 to 10; index 0 is unused.
var (
	// dataCodewords is how many of a version's codewords carry data at
	// level M; the rest are error correction.
	dataCodewords = [maxVersion + 1]int{0, 16, 28, 44, 64, 86, 108, 124, 154, 182, 216}
	// ecCodewords is the error-correction codewords per block at level M.
	ecCodewords = [maxVersion + 1]int{0, 10, 16, 26, 18, 24, 16, 18, 22, 22, 26}
	// blocks is how many blocks the data is split into at level M. Blocks
	// are as even as they can be: the last few hold one codeword more.
	blocks = [maxVersion + 1]int{0, 1, 1, 1, 2, 2, 4, 4, 4, 5, 5}
	// alignmentCentres are the row and column centres of the alignment
	// patterns; the three that would sit on a finder pattern are skipped.
	alignmentCentres = [maxVersion + 1][]int{
		2: {6, 18}, 3: {6, 22}, 4: {6, 26}, 5: {6, 30}, 6: {6, 34},
		7: {6, 22, 38}, 8: {6, 24, 42}, 9: {6, 26, 46}, 10: {6, 28, 50},
	}
)

const (
	minVersion = 1
	maxVersion = 10
	// formatEC is level M's two-bit code in the format information.
	formatEC = 0b00
)

// ErrTooLong is returned for text that will not fit in version 10 at level
// M, the largest symbol this encoder makes.
var ErrTooLong = errors.New("too long for a QR code of version 10")

// Code is an encoded symbol: Size by Size modules, dark where true,
// indexed by row and then column.
type Code struct {
	Version int
	Size    int
	Modules [][]bool
}

// Encode encodes text in byte mode at error-correction level M, in the
// smallest version that holds it.
func Encode(text string) (Code, error) {
	data := []byte(text)
	version, err := chooseVersion(len(data))
	if err != nil {
		return Code{}, err
	}
	codewords := addErrorCorrection(bitsFor(data, version), version)

	c := Code{Version: version, Size: 17 + 4*version}
	c.Modules = newGrid(c.Size)
	function := newGrid(c.Size)
	c.drawFunctionPatterns(function)
	c.drawCodewords(codewords, function)

	best, bestPenalty := 0, -1
	for mask := range 8 {
		c.applyMask(mask, function)
		c.drawFormat(mask, function)
		if p := c.penalty(); bestPenalty < 0 || p < bestPenalty {
			best, bestPenalty = mask, p
		}
		c.applyMask(mask, function) // masking twice undoes it
	}
	c.applyMask(best, function)
	c.drawFormat(best, function)
	return c, nil
}

// chooseVersion picks the smallest version whose data capacity holds n
// bytes in byte mode.
func chooseVersion(n int) (int, error) {
	for v := minVersion; v <= maxVersion; v++ {
		if 4+countBits(v)+8*n <= 8*dataCodewords[v] {
			return v, nil
		}
	}
	return 0, fmt.Errorf("%d bytes: %w", n, ErrTooLong)
}

// countBits is the width of the character-count indicator in byte mode,
// which grows at version 10.
func countBits(version int) int {
	if version < 10 {
		return 8
	}
	return 16
}

// bits is a bit stream, most significant bit first, as the standard writes
// one.
type bits []bool

func (b *bits) add(value, width int) {
	for i := width - 1; i >= 0; i-- {
		*b = append(*b, value&(1<<i) != 0)
	}
}

// bitsFor builds the data codewords for version: the byte-mode header, the
// text, the terminator and the padding that fills the version's capacity.
func bitsFor(data []byte, version int) []byte {
	capacity := 8 * dataCodewords[version]
	var b bits
	b.add(0b0100, 4) // byte mode
	b.add(len(data), countBits(version))
	for _, d := range data {
		b.add(int(d), 8)
	}
	b.add(0, min(4, capacity-len(b)))    // terminator
	b.add(0, (8-len(b)%8)%8)             // to the next codeword boundary
	pad := []int{0b11101100, 0b00010001} // the standard's alternating filler
	for i := 0; len(b) < capacity; i++ {
		b.add(pad[i%2], 8)
	}

	out := make([]byte, len(b)/8)
	for i, bit := range b {
		if bit {
			out[i/8] |= 1 << (7 - i%8)
		}
	}
	return out
}

// addErrorCorrection splits the data codewords into the version's blocks,
// computes each block's error correction and interleaves the result the way
// the standard reads it back.
func addErrorCorrection(data []byte, version int) []byte {
	n, ecLen := blocks[version], ecCodewords[version]
	short := len(data) / n // codewords in the shorter blocks
	long := len(data) % n  // how many blocks hold one more
	dataBlocks := make([][]byte, n)
	ecBlocks := make([][]byte, n)
	for i, off := 0, 0; i < n; i++ {
		size := short
		if i >= n-long {
			size++
		}
		dataBlocks[i] = data[off : off+size]
		ecBlocks[i] = reedSolomon(dataBlocks[i], ecLen)
		off += size
	}

	out := make([]byte, 0, len(data)+n*ecLen)
	for i := 0; i <= short; i++ { // short+1 covers the longer blocks' last codeword
		for _, block := range dataBlocks {
			if i < len(block) {
				out = append(out, block[i])
			}
		}
	}
	for i := range ecLen {
		for _, block := range ecBlocks {
			out = append(out, block[i])
		}
	}
	return out
}

func newGrid(size int) [][]bool {
	g := make([][]bool, size)
	for i := range g {
		g[i] = make([]bool, size)
	}
	return g
}

// set writes one module and marks it as part of a function pattern, which
// keeps the data and the mask off it.
func (c Code) set(function [][]bool, row, col int, dark bool) {
	if row < 0 || row >= c.Size || col < 0 || col >= c.Size {
		return
	}
	c.Modules[row][col] = dark
	function[row][col] = true
}

// drawFunctionPatterns draws everything that is not data: the three finder
// patterns and their separators, the timing patterns, the alignment
// patterns, the dark module, and the areas the format and version
// information will fill.
func (c Code) drawFunctionPatterns(function [][]bool) {
	for i := range c.Size {
		c.set(function, 6, i, i%2 == 0)
		c.set(function, i, 6, i%2 == 0)
	}
	for _, centre := range [][2]int{{3, 3}, {3, c.Size - 4}, {c.Size - 4, 3}} {
		c.drawFinder(function, centre[0], centre[1])
	}
	centres := alignmentCentres[c.Version]
	for i, row := range centres {
		for j, col := range centres {
			corner := (i == 0 && j == 0) ||
				(i == 0 && j == len(centres)-1) ||
				(i == len(centres)-1 && j == 0)
			if !corner {
				c.drawAlignment(function, row, col)
			}
		}
	}
	// The format area is reserved now and filled once a mask is chosen.
	c.drawFormat(0, function)
	c.drawVersion(function)
}

// drawFinder draws a finder pattern and its separator: rings of dark, light,
// dark around the centre, with a light ring outside.
func (c Code) drawFinder(function [][]bool, row, col int) {
	for dr := -4; dr <= 4; dr++ {
		for dc := -4; dc <= 4; dc++ {
			ring := max(abs(dr), abs(dc))
			c.set(function, row+dr, col+dc, ring != 2 && ring != 4)
		}
	}
}

// drawAlignment draws a 5 by 5 alignment pattern centred on row and col.
func (c Code) drawAlignment(function [][]bool, row, col int) {
	for dr := -2; dr <= 2; dr++ {
		for dc := -2; dc <= 2; dc++ {
			c.set(function, row+dr, col+dc, max(abs(dr), abs(dc)) != 1)
		}
	}
}

// drawFormat writes the 15 format bits (the error-correction level and the
// mask, with their BCH check bits) in both places they live.
func (c Code) drawFormat(mask int, function [][]bool) {
	data := formatEC<<3 | mask
	rem := data
	for range 10 {
		rem = (rem << 1) ^ ((rem >> 9) * 0x537)
	}
	value := ((data << 10) | rem) ^ 0x5412

	bit := func(i int) bool { return value&(1<<i) != 0 }
	for i := range 6 {
		c.set(function, i, 8, bit(i))
	}
	c.set(function, 7, 8, bit(6))
	c.set(function, 8, 8, bit(7))
	c.set(function, 8, 7, bit(8))
	for i := 9; i < 15; i++ {
		c.set(function, 8, 14-i, bit(i))
	}
	for i := range 8 {
		c.set(function, 8, c.Size-1-i, bit(i))
	}
	for i := 8; i < 15; i++ {
		c.set(function, c.Size-15+i, 8, bit(i))
	}
	c.set(function, c.Size-8, 8, true) // always dark
}

// drawVersion writes the 18 version bits, which versions 7 and up carry
// twice so a reader can tell how big the symbol is.
func (c Code) drawVersion(function [][]bool) {
	if c.Version < 7 {
		return
	}
	rem := c.Version
	for range 12 {
		rem = (rem << 1) ^ ((rem >> 11) * 0x1F25)
	}
	value := c.Version<<12 | rem
	for i := range 18 {
		dark := value&(1<<i) != 0
		a, b := c.Size-11+i%3, i/3
		c.set(function, b, a, dark)
		c.set(function, a, b, dark)
	}
}

// drawCodewords lays the final codewords into the symbol: two columns at a
// time, from the bottom right, zigzagging up and down and stepping over
// every function module. Bits past the end of the data are the version's
// remainder bits, which stay light.
func (c Code) drawCodewords(codewords []byte, function [][]bool) {
	i := 0
	upward := true
	for col := c.Size - 1; col > 0; col -= 2 {
		if col == 6 { // the vertical timing pattern is not a data column
			col--
		}
		for row := range c.Size {
			if upward {
				row = c.Size - 1 - row
			}
			for d := range 2 {
				at := col - d
				if function[row][at] {
					continue
				}
				if i < 8*len(codewords) && codewords[i/8]&(1<<(7-i%8)) != 0 {
					c.Modules[row][at] = true
				}
				i++
			}
		}
		upward = !upward
	}
}

// applyMask flips the data modules the mask names. Applying the same mask
// twice puts the symbol back as it was.
func (c Code) applyMask(mask int, function [][]bool) {
	for row := range c.Size {
		for col := range c.Size {
			if function[row][col] || !masked(mask, row, col) {
				continue
			}
			c.Modules[row][col] = !c.Modules[row][col]
		}
	}
}

// masked reports whether the mask pattern covers this module.
func masked(mask, row, col int) bool {
	switch mask {
	case 0:
		return (row+col)%2 == 0
	case 1:
		return row%2 == 0
	case 2:
		return col%3 == 0
	case 3:
		return (row+col)%3 == 0
	case 4:
		return (row/2+col/3)%2 == 0
	case 5:
		return row*col%2+row*col%3 == 0
	case 6:
		return (row*col%2+row*col%3)%2 == 0
	default:
		return ((row+col)%2+row*col%3)%2 == 0
	}
}

// penalty scores a masked symbol by the standard's four rules; the mask
// with the lowest score is the one a reader will find easiest.
func (c Code) penalty() int {
	total := 0
	dark := 0
	for i := range c.Size {
		row := make([]bool, c.Size)
		col := make([]bool, c.Size)
		for j := range c.Size {
			row[j] = c.Modules[i][j]
			col[j] = c.Modules[j][i]
			if row[j] {
				dark++
			}
		}
		total += runPenalty(row) + runPenalty(col)
		total += finderLikePenalty(row) + finderLikePenalty(col)
	}
	// Rule 2: every two by two block of one colour.
	for row := range c.Size - 1 {
		for col := range c.Size - 1 {
			m := c.Modules[row][col]
			if m == c.Modules[row][col+1] && m == c.Modules[row+1][col] && m == c.Modules[row+1][col+1] {
				total += 3
			}
		}
	}
	// Rule 4: every 5% the proportion of dark modules strays from half.
	size := c.Size * c.Size
	total += 10 * (abs(20*dark-10*size) / size)
	return total
}

// runPenalty is rule 1: five modules of one colour in a row cost 3, and
// every further one costs 1 more.
func runPenalty(line []bool) int {
	total, run := 0, 1
	for i := 1; i < len(line); i++ {
		if line[i] == line[i-1] {
			run++
			continue
		}
		if run >= 5 {
			total += run - 2
		}
		run = 1
	}
	if run >= 5 {
		total += run - 2
	}
	return total
}

// finderLikePenalty is rule 3: a dark-light-dark-dark-dark-light-dark run
// with four light modules on either side reads like a finder pattern and
// costs 40.
func finderLikePenalty(line []bool) int {
	pattern := []bool{true, false, true, true, true, false, true}
	light4 := []bool{false, false, false, false}
	total := 0
	for i := range line {
		if !hasAt(line, i, pattern) {
			continue
		}
		if hasAt(line, i-4, light4) || hasAt(line, i+len(pattern), light4) {
			total += 40
		}
	}
	return total
}

// hasAt reports whether want sits in line at index i, entirely inside it.
func hasAt(line []bool, i int, want []bool) bool {
	if i < 0 || i+len(want) > len(line) {
		return false
	}
	for j, w := range want {
		if line[i+j] != w {
			return false
		}
	}
	return true
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
