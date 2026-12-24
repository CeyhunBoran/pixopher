package fx

import "github.com/CeyhunBoran/pixopher/internal/doc"

// Autotile templates.
const (
	Blob47 = "blob47" // a tile for every way the 8 neighbors can matter
	Wang16 = "wang16" // a tile for every set of the 4 side neighbors
)

// AutotileTemplates lists the templates.
var AutotileTemplates = []string{Blob47, Wang16}

// AutotilePieces are the tiles an autotile sheet is made of, in the order they
// stand on the canvas. Each quarter of a sheet's tile is the same quarter of
// one of them.
var AutotilePieces = []string{"island", "column", "row", "cross", "fill"}

const (
	pieceIsland = iota // edges on all four sides
	pieceColumn        // the terrain goes on above and below
	pieceRow           // it goes on left and right
	pieceCross         // it goes on at all sides but not diagonally: four inner corners
	pieceFill          // it goes on everywhere
)

// Autotile is one tile of a sheet.
type Autotile struct {
	// Mask says which neighbors have the terrain too, one bit each, in the
	// order of Neighbors.
	Mask      int
	Neighbors []string
	Rect      doc.Rect // on the sheet
}

// The neighbors of the templates, in the order of the bits of a mask.
var (
	blobNeighbors = []string{"n", "ne", "e", "se", "s", "sw", "w", "nw"}
	wangNeighbors = []string{"n", "e", "s", "w"}
)

// AutotileNeighbors is the neighbors that the bits of a template's masks stand
// for, from bit 0.
func AutotileNeighbors(template string) []string {
	if template == Wang16 {
		return wangNeighbors
	}
	return blobNeighbors
}

// BlobMask clears the diagonal bits of a blob47 mask that don't matter: a
// diagonal neighbor changes a tile only when both sides next to it have the
// terrain too. That leaves 47 of the 256 masks.
func BlobMask(mask int) int {
	for k := 1; k < 8; k += 2 {
		if mask>>(k-1)&1 == 0 || mask>>((k+1)%8)&1 == 0 {
			mask &^= 1 << k
		}
	}
	return mask
}

// AutotileCols is how many tiles a row of the template's sheet has.
func AutotileCols(template string) int {
	if template == Wang16 {
		return 4
	}
	return 8
}

// AutotileSheet puts the sheet of a template together from the five pieces
// side by side on g, whose width is five tiles. The tiles are in the order of
// their masks, row by row; the cells left over at the end are empty.
func AutotileSheet(g Grid, template string) (Grid, []Autotile) {
	w, h, cols := g.W/len(AutotilePieces), g.H, AutotileCols(template)
	names := AutotileNeighbors(template)
	var tiles []Autotile
	for mask := range 1 << len(names) {
		if template == Blob47 && BlobMask(mask) != mask {
			continue
		}
		t := Autotile{Mask: mask, Neighbors: []string{}, Rect: doc.Rect{X: len(tiles) % cols * w, Y: len(tiles) / cols * h, W: w, H: h}}
		for k, name := range names {
			if mask>>k&1 == 1 {
				t.Neighbors = append(t.Neighbors, name)
			}
		}
		tiles = append(tiles, t)
	}
	rows := (len(tiles) + cols - 1) / cols
	out := Grid{W: cols * w, H: rows * h, Pix: make([]doc.Index, cols*w*rows*h)}
	for _, t := range tiles {
		for y := range h {
			for x := range w {
				p := quarterPiece(template, t.Mask, x < w/2, y < h/2)
				out.Pix[(t.Rect.Y+y)*out.W+t.Rect.X+x] = g.At(p*w+x, y)
			}
		}
	}
	return out, tiles
}

// quarterPiece is the piece that the left or right, top or bottom quarter of
// the tile for mask comes from. Only the three neighbors at that corner count.
func quarterPiece(template string, mask int, left, top bool) int {
	bit := func(k int) bool { return mask>>k&1 == 1 }
	v, side := 0, 1 // the neighbors above or below, and beside
	if !top {
		v = 2
	}
	if left {
		side = 3
	}
	diagonal := false // wang16 doesn't look at it: a path that bends has none
	if template == Blob47 {
		corner := map[[2]bool]int{{false, true}: 1, {false, false}: 3, {true, false}: 5, {true, true}: 7}
		diagonal = bit(corner[[2]bool{left, top}])
		v, side = 2*v, 2*side
	}
	switch {
	case bit(v) && bit(side) && diagonal:
		return pieceFill
	case bit(v) && bit(side):
		return pieceCross
	case bit(v):
		return pieceColumn
	case bit(side):
		return pieceRow
	}
	return pieceIsland
}
