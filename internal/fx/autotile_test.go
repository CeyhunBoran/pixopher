package fx

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// pieces is a canvas of five w x h tiles on which every pixel says which tile
// it is from and where in it.
func pieces(w, h int) Grid {
	g := Grid{W: 5 * w, H: h, Pix: make([]doc.Index, 5*w*h)}
	for i := range g.Pix {
		g.Pix[i] = doc.Index(i + 1)
	}
	return g
}

func TestAutotileMasks(t *testing.T) {
	for template, want := range map[string]int{Blob47: 47, Wang16: 16} {
		_, tiles := AutotileSheet(pieces(4, 4), template)
		if len(tiles) != want {
			t.Errorf("%s has %d tiles, want %d", template, len(tiles), want)
		}
		if !slices.IsSortedFunc(tiles, func(a, b Autotile) int { return a.Mask - b.Mask }) {
			t.Errorf("%s: the tiles are not in the order of their masks", template)
		}
		has := map[int]bool{}
		for _, tile := range tiles {
			has[tile.Mask] = true
		}
		for mask := range 256 {
			if template == Wang16 {
				mask &= 15
			} else {
				mask = BlobMask(mask)
			}
			if !has[mask] {
				t.Errorf("%s has no tile for mask %d", template, mask)
			}
		}
	}
}

// Every quarter of a tile on a map is the quarter of the piece that the three
// neighbors at that corner ask for, worked out here from the map itself.
func TestAutotileMap(t *testing.T) {
	const w, h, n = 5, 4, 24 // an odd width: the right half is the wider one
	src := pieces(w, h)
	rng := rand.New(rand.NewPCG(1, 2))
	terrain := map[[2]int]bool{}
	for y := range n {
		for x := range n {
			terrain[[2]int{x, y}] = rng.IntN(10) < 7
		}
	}
	steps := map[string][2]int{"n": {0, -1}, "ne": {1, -1}, "e": {1, 0}, "se": {1, 1}, "s": {0, 1}, "sw": {-1, 1}, "w": {-1, 0}, "nw": {-1, -1}}
	for _, template := range AutotileTemplates {
		sheet, tiles := AutotileSheet(src, template)
		for y := range n {
			for x := range n {
				mask := 0
				for bit, name := range AutotileNeighbors(template) {
					if s := steps[name]; terrain[[2]int{x + s[0], y + s[1]}] {
						mask |= 1 << bit
					}
				}
				if template == Blob47 {
					mask = BlobMask(mask)
				}
				tile := tiles[slices.IndexFunc(tiles, func(a Autotile) bool { return a.Mask == mask })]
				for py := range h {
					for px := range w {
						dx, dy := 1, 1
						if px < w/2 {
							dx = -1
						}
						if py < h/2 {
							dy = -1
						}
						beside, over := terrain[[2]int{x + dx, y}], terrain[[2]int{x, y + dy}]
						piece := 0
						switch {
						case beside && over && (template == Wang16 || terrain[[2]int{x + dx, y + dy}]):
							piece = 4
						case beside && over:
							piece = 3
						case beside:
							piece = 2
						case over:
							piece = 1
						}
						if got, want := sheet.At(tile.Rect.X+px, tile.Rect.Y+py), src.At(piece*w+px, py); got != want {
							t.Fatalf("%s: cell %d,%d pixel %d,%d is %d, want %d (tile %d)", template, x, y, px, py, got, want, piece)
						}
					}
				}
			}
		}
	}
}
