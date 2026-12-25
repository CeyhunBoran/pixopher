package fx

// Pattern is an ordered dither threshold matrix. Thresholds are taken at
// canvas coordinates (x mod size, y mod size), not from the corner of the
// filled area, so neighboring fills tile without seams.
type Pattern struct {
	size int
	m    []int // size*size values, each 0..size*size-1 (checker: 0..1)
	n    int   // number of threshold levels
}

// Patterns are the named dither patterns. checker has two levels; the
// bayer patterns are the standard recursive Bayer matrices.
var Patterns = map[string]Pattern{
	"checker": {size: 2, m: []int{0, 1, 1, 0}, n: 2},
	"bayer2":  bayer(1),
	"bayer4":  bayer(2),
	"bayer8":  bayer(3),
}

// PatternNames lists the pattern names in the order help shows them.
var PatternNames = []string{"checker", "bayer2", "bayer4", "bayer8"}

// bayer returns the 2^k x 2^k Bayer matrix, built from the 2x2 one: each
// step replaces every value v with the block 4v, 4v+2 / 4v+3, 4v+1.
func bayer(k int) Pattern {
	m, size := []int{0}, 1
	for range k {
		next := make([]int, 4*size*size)
		for y := range size {
			for x := range size {
				v := 4 * m[y*size+x]
				for _, d := range [][3]int{{0, 0, 0}, {1, 0, 2}, {0, 1, 3}, {1, 1, 1}} {
					next[(y+d[1]*size)*2*size+x+d[0]*size] = v + d[2]
				}
			}
		}
		m, size = next, 2*size
	}
	return Pattern{size: size, m: m, n: size * size}
}

// Size is how many pixels the pattern is wide and high.
func (p Pattern) Size() int { return p.size }

// Second reports whether the pixel at (x, y) takes the second color at
// level num/den (0 is all first color, 1 all second). The pixel's
// threshold is (t+0.5)/n for its matrix value t, and the second color
// wins when the threshold is below the level, so a level of 0.5 gives a
// checkerboard with every pattern. Coordinates must not be negative.
func (p Pattern) Second(x, y int, num, den int64) bool {
	t := int64(p.m[(y%p.size)*p.size+x%p.size])
	return (2*t+1)*den < 2*int64(p.n)*num
}
