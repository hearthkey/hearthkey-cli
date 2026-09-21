package qr

// Reed-Solomon error correction over GF(256), with the field the QR
// standard names: the primitive polynomial x^8 + x^4 + x^3 + x^2 + 1
// (0x11d) and 2 as the generator.

var (
	gfExp [512]byte // gfExp[i] is 2^i, doubled in length so a sum of logs needs no wrapping
	gfLog [256]byte
)

func init() {
	x := 1
	for i := range 255 {
		gfExp[i] = byte(x)
		gfLog[x] = byte(i)
		x <<= 1
		if x&0x100 != 0 {
			x ^= 0x11d
		}
	}
	for i := 255; i < len(gfExp); i++ {
		gfExp[i] = gfExp[i-255]
	}
}

// gfMul multiplies two field elements.
func gfMul(a, b byte) byte {
	if a == 0 || b == 0 {
		return 0
	}
	return gfExp[int(gfLog[a])+int(gfLog[b])]
}

// generator is the polynomial whose roots are 2^0 to 2^(n-1), highest
// degree first; dividing a block by it leaves the error-correction
// codewords.
func generator(n int) []byte {
	g := []byte{1}
	for i := range n {
		next := make([]byte, len(g)+1)
		copy(next, g) // multiply by x
		for j, c := range g {
			next[j+1] ^= gfMul(c, gfExp[i])
		}
		g = next
	}
	return g
}

// reedSolomon returns the n error-correction codewords for one block.
func reedSolomon(data []byte, n int) []byte {
	g := generator(n)
	rem := make([]byte, n)
	for _, d := range data {
		factor := d ^ rem[0]
		copy(rem, rem[1:])
		rem[n-1] = 0
		for i, c := range g[1:] {
			rem[i] ^= gfMul(c, factor)
		}
	}
	return rem
}
