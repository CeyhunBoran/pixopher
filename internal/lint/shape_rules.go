package lint

import (
	"fmt"
	"slices"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// occupied reports whether x,y is on the canvas and holds a pixel. A Blended
// pixel is occupied: coverage is all these rules look at, so they can read a
// composite without caring what color it blended to.
func (v lineView) occupied(x, y int) bool {
	return x >= 0 && y >= 0 && x < v.w && y < v.h && v.pix[y*v.w+x] != doc.Transparent
}

// empty reports whether x,y is on the canvas and transparent. Off the
// canvas is neither empty nor occupied: a shape cut by the edge of the
// canvas is not known to end there.
func (v lineView) empty(x, y int) bool {
	return x >= 0 && y >= 0 && x < v.w && y < v.h && v.pix[y*v.w+x] == doc.Transparent
}

// bump describes one way a pixel can stick out of a flat edge: the side it
// faces and the offsets of the cells around it.
type bump struct {
	side  string
	out   [5][2]int // the cells on and beside its outward side, which must be empty
	behin [5][2]int // the row behind it, which must be solid
}

// bumps are the four directions a one-pixel bump can face. The five empty
// cells are the three in front of the pixel and the two beside it; the five
// solid cells are the row behind, two on each side of the pixel's own. A
// bump needs the body behind it to be at least five wide, so the tip of a
// thin ellipse or the end of a 1-px line is not one.
var bumps = []bump{
	{"top", [5][2]int{{-1, -1}, {0, -1}, {1, -1}, {-1, 0}, {1, 0}}, [5][2]int{{-2, 1}, {-1, 1}, {0, 1}, {1, 1}, {2, 1}}},
	{"bottom", [5][2]int{{-1, 1}, {0, 1}, {1, 1}, {-1, 0}, {1, 0}}, [5][2]int{{-2, -1}, {-1, -1}, {0, -1}, {1, -1}, {2, -1}}},
	{"left", [5][2]int{{-1, -1}, {-1, 0}, {-1, 1}, {0, -1}, {0, 1}}, [5][2]int{{1, -2}, {1, -1}, {1, 0}, {1, 1}, {1, 2}}},
	{"right", [5][2]int{{1, -1}, {1, 0}, {1, 1}, {0, -1}, {0, 1}}, [5][2]int{{-1, -2}, {-1, -1}, {-1, 0}, {-1, 1}, {-1, 2}}},
}

// silhouetteNoise: the shape at 1x, ignoring colors, has a single-pixel
// bump on a flat edge, or a single-pixel hole in its middle. Both read as
// noise at the size the sprite is seen at.
//
//   - A bump is a pixel with empty cells all around its outer side and a
//     solid row at least five wide behind it. The end of a 1-px line, the
//     tip of a narrow ellipse and a lone floating pixel are not bumps (a
//     star is drawn that way, D111, so floating pixels are left alone).
//   - A hole is an empty pixel whose eight neighbors are all solid, in a
//     body deep enough around it: at least holeSolid of the 24 pixels of
//     the 5x5 around it are solid. The hole of a small ring is the ring's
//     whole inside and is left alone.
//
// A pixel on the edge of the canvas has no full neighborhood and is skipped.
// Deliberate ones (a horn, a ring, an eyelet) are why this is info. At
// most symmetryListed are listed; more are summed up in a finding without a
// position, which comes first among the rule's findings.
func silhouetteNoise(in *Input) []Finding {
	d := in.Doc
	v := lineView{w: d.W, h: d.H, pix: in.Pix}
	var out []Finding
	total := 0
	add := func(x, y int, msg, hint string) {
		total++
		if total <= symmetryListed {
			out = append(out, Finding{At: &[2]int{x, y}, Message: msg, Hint: hint})
		}
	}
	for y := 1; y < d.H-1; y++ {
		for x := 1; x < d.W-1; x++ {
			if !in.Inside(x, y) {
				continue
			}
			if v.empty(x, y) {
				if hole(v, x, y) {
					add(x, y, "single-pixel hole in the silhouette",
						"fill it to make the shape solid, or leave it if it is a deliberate gap such as an eyelet or the hole of a ring")
				}
				continue
			}
			for _, b := range bumps {
				if bumpFacing(v, x, y, b) {
					add(x, y, fmt.Sprintf("single-pixel bump on the %s edge of the silhouette", b.side),
						"clear it to make the edge clean, or leave it if it is a deliberate detail such as a horn or an antenna")
					break
				}
			}
		}
	}
	if total > symmetryListed {
		out = append([]Finding{{
			Message: fmt.Sprintf("%d single-pixel bumps and holes in the silhouette; the first %d are listed", total, symmetryListed),
			Hint:    "look at the shape with `look` at 1x, or put silhouette-noise in the [lint] disable list if the edge is meant to be rough",
		}}, out...)
	}
	return out
}

// holeSolid is how many of the 24 pixels around a hole, in the 5x5 centered
// on it, must be solid for it to count (the eight next to it always must).
const holeSolid = 18

// hole reports whether the empty pixel at x,y has solid pixels all around.
func hole(v lineView, x, y int) bool {
	solid := 0
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			if dx == 0 && dy == 0 {
				continue
			}
			if v.occupied(x+dx, y+dy) {
				solid++
			} else if abs(dx) <= 1 && abs(dy) <= 1 {
				return false
			}
		}
	}
	return solid >= holeSolid
}

// bumpFacing reports whether the solid pixel at x,y is a one-pixel bump on
// the side b describes.
func bumpFacing(v lineView, x, y int, b bump) bool {
	for _, o := range b.out {
		if !v.empty(x+o[0], y+o[1]) {
			return false
		}
	}
	for _, o := range b.behin {
		if !v.occupied(x+o[0], y+o[1]) {
			return false
		}
	}
	return true
}

// Thresholds of outline-gap (D114).
const (
	outlineShare   = 80 // percent of the exposed pixels one color must make up to count as the outline
	outlineExposed = 70 // percent of all the outline color's pixels that must be exposed
	outlineMin     = 8  // fewest exposed pixels of the outline color: a few pixels are not an outline
	outlineGapMax  = 3  // longest break, in pixels, that is a gap; a longer open edge is deliberate
	outlineGapNear = 2  // how far from the break an outline pixel on each side must be
)

// outlineGap: a break in an outline that otherwise encloses the shape.
//
// An exposed pixel is a solid one with an empty 4-neighbor on the canvas, so
// a shape cut by the canvas edge is not open there. The outline color is
// the most common color among them, and only when it makes up at least 80%
// of them (and 8 pixels), and at least 70% of that color's pixels are
// exposed: a sprite without an outline, or with a selective one, has none,
// and a fill that mostly touches the edge is not an outline. A gap is a run of at most three exposed pixels of
// another color, 8-connected, with outline-colored exposed pixels near it on
// two sides that don't touch each other: the outline stops, shows the
// fill, and starts again. A longer open edge, such as the bottom of a
// sprite standing on the ground, is not a gap. A run next to a Blended
// pixel is skipped, since its color can't be compared, and so is the lit part
// of a selective outline (see selout). Each gap is one finding, at its first
// pixel.
func outlineGap(in *Input) []Finding {
	d := in.Doc
	v := lineView{w: d.W, h: d.H, pix: in.Pix}
	exposed := make([]bool, d.W*d.H)
	counts := map[doc.Index]int{} // exposed pixels of each color
	all := map[doc.Index]int{}    // every pixel of each color
	n := 0
	for _, p := range in.Pix {
		all[p]++
	}
	for y := range d.H {
		for x := range d.W {
			if !v.occupied(x, y) || !v.empty(x-1, y) && !v.empty(x+1, y) && !v.empty(x, y-1) && !v.empty(x, y+1) {
				continue
			}
			exposed[y*d.W+x] = true
			if p := in.Pix[y*d.W+x]; p != Blended {
				counts[p]++
				n++
			}
		}
	}
	var o doc.Index
	best := 0
	for c, k := range counts {
		if k > best || k == best && c < o {
			o, best = c, k
		}
	}
	// The outline color must be mostly edge: a color that fills the inside
	// of the shape is a fill, and a stray pixel on its edge is no gap.
	if best < outlineMin || best*100 < outlineShare*n || best*100 < outlineExposed*all[o] {
		return nil
	}
	isExp := func(x, y int) bool { return x >= 0 && y >= 0 && x < d.W && y < d.H && exposed[y*d.W+x] }
	isO := func(x, y int) bool { return isExp(x, y) && in.Pix[y*d.W+x] == o }

	pos := d.RampPositions()
	seen := make([]bool, d.W*d.H)
	var out []Finding
	for y := range d.H {
		for x := range d.W {
			i := y*d.W + x
			if seen[i] || !exposed[i] || in.Pix[i] == o || in.Pix[i] == Blended {
				continue
			}
			// Collect the run: exposed pixels of colors that are not the outline.
			run := [][2]int{{x, y}}
			seen[i] = true
			blended := false
			for k := 0; k < len(run); k++ {
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						px, py := run[k][0]+dx, run[k][1]+dy
						if !isExp(px, py) || isO(px, py) || seen[py*d.W+px] {
							continue
						}
						if in.Pix[py*d.W+px] == Blended {
							blended = true
							continue
						}
						seen[py*d.W+px] = true
						run = append(run, [2]int{px, py})
					}
				}
			}
			if blended || len(run) > outlineGapMax || !flanked(run, isO) || selout(in, run, pos, o, exposed) || !in.Inside(x, y) {
				continue
			}
			pix, verb := "pixels", "touch"
			if len(run) == 1 {
				pix, verb = "pixel", "touches"
			}
			oe, fe := d.Palette.Entries[o], d.Palette.Entries[in.Pix[i]]
			out = append(out, Finding{
				At:      &[2]int{x, y},
				Message: fmt.Sprintf("gap in the %q outline: %d %s of %q %s the background", oe.Name, len(run), pix, fe.Name, verb),
				Hint:    fmt.Sprintf("paint it %s to close the outline, or leave it if the opening is deliberate", oe.Name),
			})
		}
	}
	return out
}

// selout reports whether every pixel of run is a lighter part of an outline
// in color o and not a hole in it: it is in o's ramp, and a pixel of that
// ramp inside the shape next to it is lighter still. A real gap shows the
// fill, so it is no darker than what is behind it.
func selout(in *Input, run [][2]int, pos map[doc.Index]doc.RampPos, o doc.Index, exposed []bool) bool {
	d := in.Doc
	line, ok := pos[o]
	if !ok {
		return false
	}
	for _, p := range run {
		at, ok := pos[in.Pix[p[1]*d.W+p[0]]]
		if !ok || at.Name != line.Name {
			return false
		}
		lighter := false
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				x, y := p[0]+dx, p[1]+dy
				if x < 0 || y < 0 || x >= d.W || y >= d.H || exposed[y*d.W+x] {
					continue
				}
				n, ok := pos[in.Pix[y*d.W+x]]
				lighter = lighter || ok && n.Name == at.Name && n.Step > at.Step
			}
		}
		if !lighter {
			return false
		}
	}
	return true
}

// flanked reports whether the outline-colored exposed pixels within
// outlineGapNear of the run fall into at least two groups that don't touch:
// the outline is there on both sides of the break.
func flanked(run [][2]int, isO func(x, y int) bool) bool {
	var near [][2]int
	for _, p := range run {
		for dy := -outlineGapNear; dy <= outlineGapNear; dy++ {
			for dx := -outlineGapNear; dx <= outlineGapNear; dx++ {
				q := [2]int{p[0] + dx, p[1] + dy}
				if isO(q[0], q[1]) && !slices.Contains(near, q) {
					near = append(near, q)
				}
			}
		}
	}
	groups := 0
	done := make([]bool, len(near))
	for i := range near {
		if done[i] {
			continue
		}
		groups++
		done[i] = true
		stack := []int{i}
		for len(stack) > 0 {
			a := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for b := range near {
				if !done[b] && abs(near[a][0]-near[b][0]) <= 1 && abs(near[a][1]-near[b][1]) <= 1 {
					done[b] = true
					stack = append(stack, b)
				}
			}
		}
	}
	return groups >= 2
}
