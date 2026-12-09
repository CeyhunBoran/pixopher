package export

import (
	"fmt"
	"image"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// SVGOptions controls SVG output.
type SVGOptions struct {
	// Scale sets the size of the drawing: width and height are the canvas
	// times Scale, while the viewBox stays in art pixels. Zero means 1.
	Scale int
	// Vars, when not nil, makes the colors CSS custom properties: it maps a
	// color (alpha ignored) to the name of its property, without the
	// leading dashes. Colors it doesn't name are written as plain colors.
	Vars map[[3]uint8]string
}

type svgRect struct{ x, y, w, h int }

// SVG writes img as scalable vector graphics: one <rect> per rectangle of
// same-colored pixels, grouped in one <g> per color, with crisp edges and a
// viewBox in art pixels (D110). The rectangles are found greedily, a run of
// a color in a row, grown downward while the next row has the same run,
// which gives the fewest rects for shapes made of aligned rows and is the
// same on every run. Colors come in the order they first appear, row by
// row, and rects in each color from top to bottom, left to right.
func SVG(w io.Writer, img *image.NRGBA, opt SVGOptions) error {
	scale := max(opt.Scale, 1)
	cw, ch := img.Rect.Dx(), img.Rect.Dy()
	type key struct {
		x, w int
		c    [4]uint8
	}
	var order [][4]uint8
	rects := map[[4]uint8][]svgRect{}
	open := map[key]int{} // runs of the previous row, to the row they started on
	at := func(x, y int) [4]uint8 {
		p := img.Pix[y*img.Stride+x*4 : y*img.Stride+x*4+4]
		if p[3] == 0 {
			return [4]uint8{}
		}
		return [4]uint8{p[0], p[1], p[2], p[3]}
	}
	finish := func(k key, y0, y1 int) {
		rects[k.c] = append(rects[k.c], svgRect{k.x, y0, k.w, y1 - y0})
	}
	for y := 0; y <= ch; y++ {
		cur := map[key]int{}
		for x := 0; y < ch && x < cw; {
			c := at(x, y)
			x1 := x + 1
			for x1 < cw && at(x1, y) == c {
				x1++
			}
			if c[3] != 0 {
				k := key{x, x1 - x, c}
				if y0, ok := open[k]; ok {
					cur[k] = y0
				} else {
					cur[k] = y
				}
				if _, seen := rects[c]; !seen {
					rects[c] = nil
					order = append(order, c)
				}
			}
			x = x1
		}
		// Runs that did not continue are finished, in the order they began.
		var done []key
		for k := range open {
			if _, ok := cur[k]; !ok {
				done = append(done, k)
			}
		}
		slices.SortFunc(done, func(a, b key) int {
			if open[a] != open[b] {
				return open[a] - open[b]
			}
			return a.x - b.x
		})
		for _, k := range done {
			finish(k, open[k], y)
		}
		open = cur
	}
	var b strings.Builder
	fmt.Fprintf(&b, "<svg xmlns=\"http://www.w3.org/2000/svg\" width=\"%d\" height=\"%d\" viewBox=\"0 0 %d %d\" shape-rendering=\"crispEdges\">\n",
		cw*scale, ch*scale, cw, ch)
	if opt.Vars != nil {
		var names []string
		seen := map[string]bool{}
		for _, c := range order {
			if n, ok := opt.Vars[[3]uint8{c[0], c[1], c[2]}]; ok && !seen[n] {
				seen[n] = true
				names = append(names, fmt.Sprintf("--%s:%s", n, hex3(c)))
			}
		}
		if len(names) > 0 {
			fmt.Fprintf(&b, "<style>:root{%s}</style>\n", strings.Join(names, ";"))
		}
	}
	for _, c := range order {
		fill := hex3(c)
		if opt.Vars != nil {
			if n, ok := opt.Vars[[3]uint8{c[0], c[1], c[2]}]; ok {
				fill = "var(--" + n + ")"
			}
		}
		fmt.Fprintf(&b, "<g fill=\"%s\"", fill)
		if c[3] != 255 {
			fmt.Fprintf(&b, " fill-opacity=\"%s\"", opacity(c[3]))
		}
		b.WriteString(">\n")
		rs := rects[c]
		sortRects(rs)
		for _, r := range rs {
			fmt.Fprintf(&b, "<rect x=\"%d\" y=\"%d\" width=\"%d\" height=\"%d\"/>\n", r.x, r.y, r.w, r.h)
		}
		b.WriteString("</g>\n")
	}
	b.WriteString("</svg>\n")
	_, err := io.WriteString(w, b.String())
	return err
}

func hex3(c [4]uint8) string { return fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2]) }

// opacity formats alpha as a fraction with at most 3 decimals and no
// trailing zeros.
func opacity(a uint8) string {
	s := strconv.FormatFloat(float64(a)/255, 'f', 3, 64)
	return strings.TrimRight(strings.TrimRight(s, "0"), ".")
}

// SVGVars names the colors of d's palette as CSS custom properties for
// SVGOptions.Vars: the first entry with a color's red, green and blue gives
// its name.
func SVGVars(d *doc.Doc) map[[3]uint8]string {
	vars := map[[3]uint8]string{}
	for i, e := range d.Palette.Entries {
		if i == 0 {
			continue
		}
		k := [3]uint8{e.Color.R, e.Color.G, e.Color.B}
		if _, ok := vars[k]; !ok {
			vars[k] = e.Name
		}
	}
	return vars
}

func sortRects(rs []svgRect) {
	slices.SortFunc(rs, func(a, b svgRect) int {
		if a.y != b.y {
			return a.y - b.y
		}
		return a.x - b.x
	})
}
