package lint

import (
	"fmt"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// Thresholds of seam.
const (
	seamStrong  = 150.0 // percent of the strongest change inside the tile at which the whole edge stands out
	seamMinDE   = 4.0   // the least average change along the edge for that, so that a faint one isn't judged
	seamRun     = 3     // pixels that both colors must run on, away from the edge, to be a line or an area cut there
	seamLikeDiv = 3     // a break is like one inside when their lengths differ by no more than a third
	seamClear   = 100.0 // the change between a color and transparent, as ΔE
)

// seamSide is the canvas seen across one pair of edges: lines run across the
// edge, and pos is the place along a line.
type seamSide struct {
	in           *Input
	lines, n     int
	vertical     bool // the edges are the top and the bottom
	around       bool // the document repeats across the lines too, so the last one is beside the first
	first, last  string
	line, repeat string
}

func (s seamSide) xy(line, pos int) (x, y int) {
	if s.vertical {
		return line, pos
	}
	return pos, line
}

// at reads around the edge.
func (s seamSide) at(line, pos int) doc.Index {
	x, y := s.xy(line, (pos+s.n)%s.n)
	return s.in.Pix[y*s.in.Doc.W+x]
}

// change is how different the pixels before and after a border are, as ΔE.
func (s seamSide) change(a, b doc.Index) float64 {
	if a == b || a == Blended || b == Blended {
		return 0
	}
	ca, cb := s.in.Doc.Palette.Entries[a].Color, s.in.Doc.Palette.Entries[b].Color
	switch {
	case ca.A == 0 && cb.A == 0:
		return 0
	case ca.A == 0 || cb.A == 0:
		return seamClear
	}
	return color.DeltaE(ca, cb)
}

// seamBreak is a stretch of lines on which the same two colors meet at a border.
type seamBreak struct {
	from, n int
	a, b    doc.Index
}

// breaks lists the stretches at the border between pos and pos+1. One that runs
// on over the other pair of edges is a single stretch when they repeat too.
func (s seamSide) breaks(pos int) []seamBreak {
	var out []seamBreak
	for l := range s.lines {
		a, b := s.at(l, pos), s.at(l, pos+1)
		if s.change(a, b) == 0 {
			continue
		}
		if k := len(out) - 1; k >= 0 && out[k].from+out[k].n == l && out[k].a == a && out[k].b == b {
			out[k].n++
			continue
		}
		out = append(out, seamBreak{from: l, n: 1, a: a, b: b})
	}
	if k := len(out) - 1; s.around && k > 0 {
		first, last := out[0], out[k]
		if first.from == 0 && last.from+last.n == s.lines && first.a == last.a && first.b == last.b {
			last.n += first.n
			out = append(out[1:k], last)
		}
	}
	return out
}

// cut reports whether b, at the seam, looks like something cut off: both colors
// run on away from the edge, or it is a good part of the edge.
func (s seamSide) cut(b seamBreak) bool {
	if b.n >= seamRun && 4*b.n >= s.lines {
		return true
	}
	for k := range min(seamRun, s.n/2) {
		if s.at(b.from, s.n-1-k) != b.a || s.at(b.from, k) != b.b {
			return false
		}
	}
	return true
}

// seam: in tile mode, a canvas edge shows when the tile is repeated.
//
// Neighboring pixels differ in good art too, so the edge is compared with the
// inside of the tile, along each direction the document repeats in:
//
//   - The whole edge stands out when the colors on its two sides differ, in
//     sum, by half again as much as at any border between two columns (or
//     rows) inside the tile. That is a gradient that doesn't come back to its
//     start, or a shape cut off by the edge.
//   - Otherwise a stretch of the edge is a break when the same two colors meet
//     along it, something there looks cut off (see cut), and the two colors
//     meet nowhere inside along a stretch of about that length. That is a line
//     that comes back a few pixels higher.
//
// A line that steps by one pixel right at the edge looks the same as one that
// is drawn that way, so it is a break only when no such step is inside.
func seam(in *Input) []Finding {
	d := in.Doc
	tx, ty := d.Tiles()
	var out []Finding
	if tx && d.W > 1 {
		out = append(out, seamSide{in: in, lines: d.H, n: d.W, around: ty, first: "left", last: "right", line: "row", repeat: "left to right"}.check()...)
	}
	if ty && d.H > 1 {
		out = append(out, seamSide{in: in, lines: d.W, n: d.H, vertical: true, around: tx, first: "top", last: "bottom", line: "column", repeat: "top to bottom"}.check()...)
	}
	return out
}

func (s seamSide) check() []Finding {
	d := s.in.Doc
	seam := s.breaks(s.n - 1)
	if len(seam) == 0 {
		return nil
	}
	sum := func(bs []seamBreak) (t float64) {
		for _, b := range bs {
			t += float64(b.n) * s.change(b.a, b.b)
		}
		return t
	}
	pair := func(b seamBreak) [2]doc.Index { return [2]doc.Index{min(b.a, b.b), max(b.a, b.b)} }
	strongest := 0.0
	inside := map[[2]doc.Index]map[int]bool{} // the lengths of the stretches on which two colors meet
	for pos := range s.n - 1 {
		bs := s.breaks(pos)
		strongest = max(strongest, sum(bs))
		for _, b := range bs {
			if inside[pair(b)] == nil {
				inside[pair(b)] = map[int]bool{}
			}
			inside[pair(b)][b.n] = true
		}
	}

	by, off := fmt.Sprintf("%d,0", d.W/2), "tile y"
	if s.vertical {
		by, off = fmt.Sprintf("0,%d", d.H/2), "tile x"
	}
	if d.Meta.Tile != doc.TileXY {
		off = "tile off"
	}
	hint := fmt.Sprintf("scroll the edge into the middle with `shift %s --wrap --all`, repair it there and scroll back; or `%s` if the art doesn't repeat %s", by, off, s.repeat)
	at := func(line int) (*[2]int, bool) {
		x, y := s.xy(line, s.n-1)
		return &[2]int{x, y}, s.in.Inside(x, y)
	}

	if t := sum(seam); t*100 > strongest*seamStrong && t >= seamMinDE*float64(s.lines) {
		n := 0
		for _, b := range seam {
			n += b.n
		}
		p, ok := at(seam[0].from)
		if !ok {
			return nil
		}
		return []Finding{{
			At: p,
			Message: fmt.Sprintf("the %s edge doesn't go on at the %s edge: %d of %d %ss change color there, more strongly than anywhere inside",
				s.last, s.first, n, s.lines, s.line),
			Hint: hint,
		}}
	}
	var out []Finding
	total := 0
	for _, b := range seam {
		like := false
		for n := range inside[pair(b)] {
			like = like || abs(n-b.n) <= b.n/seamLikeDiv
		}
		p, ok := at(b.from)
		if like || !ok || !s.cut(b) {
			continue
		}
		if total++; total > symmetryListed {
			continue
		}
		where := fmt.Sprintf("in %s %d", s.line, b.from)
		if b.n > 1 {
			where = fmt.Sprintf("in %ss %d-%d", s.line, b.from, (b.from+b.n-1)%s.lines)
		}
		out = append(out, Finding{
			At:      p,
			Message: fmt.Sprintf("%s at the %s edge meets %s at the %s edge %s, as nowhere inside", colorName(d, b.a), s.last, colorName(d, b.b), s.first, where),
			Hint:    hint,
		})
	}
	if total > symmetryListed {
		out = append([]Finding{{
			Message: fmt.Sprintf("%d breaks between the %s and the %s edge; only the first %d get a finding", total, s.last, s.first, symmetryListed),
			Hint:    hint,
		}}, out...)
	}
	return out
}

// colorName is how a message calls the color p.
func colorName(d *doc.Doc, p doc.Index) string {
	if p == doc.Transparent {
		return "empty"
	}
	return fmt.Sprintf("%q", d.Palette.Entries[p].Name)
}
