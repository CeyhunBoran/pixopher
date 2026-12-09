package ops

import (
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/render"
)

func init() {
	for _, op := range []Op{showOp{}, getOp{}, statsOp{}} {
		Default.Register(op)
	}
}

const (
	// ShowCropOver is the canvas side above which show crops to the content
	// bbox unless --full is given (D55).
	ShowCropOver = 64
	// ShowTileWidth is the most pixels per printed row of show; wider
	// output is printed in tiles of this many columns (D55).
	ShowTileWidth = 128
	// ShowMaxZoom is the largest --zoom of show --ansi (D93).
	ShowMaxZoom = 8
)

// pixelAt reads pix (from targetPixels) at (x, y), which must be on the
// canvas.
func pixelAt(d *doc.Doc, pix []doc.Index, x, y int) doc.Index {
	if pix == nil {
		return doc.Transparent
	}
	return pix[y*d.W+x]
}

// contentBBox returns the bbox of the non-transparent pixels of pix, and
// false when there are none.
func contentBBox(d *doc.Doc, pix []doc.Index) (doc.Rect, bool) {
	x0, y0, x1, y1 := d.W, d.H, -1, -1
	for i, v := range pix {
		if v == doc.Transparent {
			continue
		}
		x, y := i%d.W, i/d.W
		x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
	}
	if x1 < 0 {
		return doc.Rect{}, false
	}
	return doc.Rect{X: x0, Y: y0, W: x1 - x0 + 1, H: y1 - y0 + 1}, true
}

type showOp struct{}

func (showOp) Spec() Spec {
	return Spec{
		Name: "show", Group: "observe",
		Summary: "Print the canvas as a grid of palette keys, or with --ansi as color",
		Args: append([]ArgSpec{
			{Name: "grid", Kind: KindBool, Flag: true, Help: "print palette keys, one per pixel (the default)"},
			{Name: "rulers", Kind: KindBool, Flag: true, Help: "number the columns and rows"},
			{Name: "legend", Kind: KindBool, Flag: true, Help: "end with the name and color of each key shown"},
			{Name: "full", Kind: KindBool, Flag: true, Help: fmt.Sprintf("don't crop canvases over %d px to their content", ShowCropOver)},
			{Name: "region", Kind: KindRect, Flag: true, Help: "show only this rect or %region, clipped to the canvas"},
			{Name: "ansi", Kind: KindBool, Flag: true, Help: "print the composite as truecolor half-block text instead of keys, for logs and agents that read color"},
			{Name: "bg", Kind: KindEnum, Flag: true, Enum: []string{"checker", "dark", "light"}, Help: "with --ansi: what shows through transparent pixels (default checker)"},
			{Name: "zoom", Kind: KindInt, Flag: true, Help: fmt.Sprintf("with --ansi: screen columns per pixel, 1..%d (default 1)", ShowMaxZoom)},
		}, viewArgs...),
		Examples: []string{"show --rulers --legend", "show --composite --legend", "show --layer shine --frame 2", "show --json", "show --region %head --rulers", "show --ansi --bg dark"},
	}
}

// ShowReport is the result of show. Its JSON form is the --json output of
// `pxo show` (docs/cli.md#observation-non-mutating, D55). --rulers and
// --legend only change the human form.
type ShowReport struct {
	Origin [2]int                 `json:"origin"` // canvas position of the first key of rows[0]
	Rows   []string               `json:"rows"`   // one string of keys per row, top first
	Legend map[string]LegendEntry `json:"legend"` // every key in rows

	keyWidth       int
	rulers, legend bool
	order          []string // legend keys in palette order
}

// LegendEntry is the name and color of one key of a ShowReport.
type LegendEntry struct {
	Name  string `json:"name"`
	Color string `json:"color,omitempty"` // #rrggbb, or #rrggbbaa when not opaque; none for blended (D57)
}

// Observe prints the target cel. Canvases with a side over ShowCropOver
// are cropped to their content unless --full is given; an empty one is
// shown whole.
func (showOp) Observe(d *doc.Doc, args Args) (Report, error) {
	if err := checkShowFlags(args); err != nil {
		return nil, err
	}
	v, err := readView(d, args)
	if err != nil {
		return nil, err
	}
	pix := v.pix
	area := doc.Rect{W: d.W, H: d.H}
	if args.Has("region") {
		r := args.Rect("region")
		var ok bool
		if area, ok = clipTo(d, r); !ok {
			return nil, errs.New(errs.OutOfBounds, "rect %d,%d %d,%d is off the canvas", r.X, r.Y, r.W, r.H).
				WithHint("canvas is %dx%d", d.W, d.H).WithArg("region")
		}
	} else if !args.Bool("full") && (d.W > ShowCropOver || d.H > ShowCropOver) {
		if bb, ok := contentBBox(d, pix); ok {
			area = bb
		}
	}
	if args.Bool("ansi") {
		return showANSI(d, v, area, args), nil
	}
	r := ShowReport{
		Origin: [2]int{area.X, area.Y}, Rows: make([]string, area.H), Legend: map[string]LegendEntry{},
		keyWidth: d.KeyWidth, rulers: args.Bool("rulers"), legend: args.Bool("legend"),
	}
	used := make([]bool, d.Palette.Len())
	blended := strings.Repeat("+", d.KeyWidth)
	haveBlended := false
	var b strings.Builder
	for y := range area.H {
		b.Reset()
		for x := range area.W {
			p := pixelAt(d, pix, area.X+x, area.Y+y)
			if p == blendedIndex {
				haveBlended = true
				b.WriteString(blended)
				continue
			}
			used[p] = true
			b.WriteString(d.Palette.Entries[p].Key)
		}
		r.Rows[y] = b.String()
	}
	for i, ok := range used {
		if ok {
			e := d.Palette.Entries[i]
			r.Legend[e.Key] = LegendEntry{Name: e.Name, Color: color.Hex(e.Color)}
			r.order = append(r.order, e.Key)
		}
	}
	if haveBlended {
		r.Legend[blended] = LegendEntry{Name: "blended"}
		r.order = append(r.order, blended)
	}
	return &r, nil
}

// checkShowFlags rejects flags that don't go together: --ansi has no keys to
// number or name, and --bg and --zoom only mean something with --ansi.
func checkShowFlags(args Args) error {
	if args.Bool("ansi") {
		for _, f := range []string{"grid", "rulers", "legend"} {
			if args.Bool(f) {
				return errs.New(errs.Usage, "--ansi and --%s can't be combined", f).
					WithHint("--ansi draws color instead of palette keys; drop one of them").WithArg("ansi")
			}
		}
		if args.Has("zoom") {
			if z := args.Int("zoom"); z < 1 || z > ShowMaxZoom {
				return errs.New(errs.Usage, "--zoom %d is out of range", z).
					WithHint("use a zoom from 1 to %d", ShowMaxZoom).WithArg("zoom")
			}
		}
		return nil
	}
	for _, f := range []string{"bg", "zoom"} {
		if args.Has(f) {
			return errs.New(errs.Usage, "--%s only applies with --ansi", f).
				WithHint("add --ansi to draw the canvas in color").WithArg(f)
		}
	}
	return nil
}

// ShowANSIReport is the result of show --ansi. Its JSON form is the --json
// output of `pxo show --ansi` (D93).
type ShowANSIReport struct {
	Origin [2]int   `json:"origin"` // canvas position of the first pixel drawn
	Size   [2]int   `json:"size"`   // pixels drawn, wide and high
	Zoom   int      `json:"zoom"`   // screen columns per pixel
	ANSI   []string `json:"ansi"`   // one string per cell row, top first, each ending with a reset
}

// showANSI draws area of the composite of the target frame as halfblock
// text, with the encoder `watch` uses (D91). It always writes truecolor:
// asking for --ansi is the request for color, so NO_COLOR does not apply.
func showANSI(d *doc.Doc, v *view, area doc.Rect, args Args) *ShowANSIReport {
	img := v.img
	switch {
	case v.solo:
		img = render.CompositeWith(d, v.frame, render.Options{Layers: []int{v.layer}, IncludeHidden: true})
	case img == nil:
		img = render.Composite(d, v.frame)
	}
	zoom := 1
	if args.Has("zoom") {
		zoom = args.Int("zoom")
	}
	bg := render.BgChecker
	switch args.String("bg") {
	case "dark":
		bg = render.BgDark
	case "light":
		bg = render.BgLight
	}
	rows := render.ANSI(img, image.Rect(area.X, area.Y, area.X+area.W, area.Y+area.H), zoom, bg)
	if rows == nil {
		rows = []string{}
	}
	return &ShowANSIReport{Origin: [2]int{area.X, area.Y}, Size: [2]int{area.W, area.H}, Zoom: zoom, ANSI: rows}
}

// Text is the rows, one per line.
func (r *ShowANSIReport) Text() string {
	if len(r.ANSI) == 0 {
		return ""
	}
	return strings.Join(r.ANSI, "\n") + "\n"
}

// Text is the human form: the rows, in tiles of ShowTileWidth columns
// separated by a blank line, then the legend. With --rulers, each tile
// starts with one line per digit of the largest x shown (a digit where
// it changes, and at the tile's first column), and each row with its y:
//
//	           1
//	   0123456789012345
//	 0 ....oooo........
//	legend: . transparent  o ink #1a1c2c
func (r *ShowReport) Text() string {
	var b strings.Builder
	h := len(r.Rows)
	w := 0
	if h > 0 {
		w = len(r.Rows[0]) / r.keyWidth
	}
	x0, y0 := r.Origin[0], r.Origin[1]
	gutter := len(strconv.Itoa(y0 + h - 1))
	for t := 0; t < w; t += ShowTileWidth {
		end := min(t+ShowTileWidth, w)
		if t > 0 {
			b.WriteByte('\n')
		}
		if r.rulers {
			digits := len(strconv.Itoa(x0 + w - 1))
			for k, p := digits-1, int(math.Pow10(digits-1)); k >= 0; k, p = k-1, p/10 {
				var line strings.Builder
				line.WriteString(strings.Repeat(" ", gutter+2))
				for x := x0 + t; x < x0+end; x++ {
					line.WriteString(strings.Repeat(" ", r.keyWidth-1))
					if k == 0 || x%p == 0 || x == x0+t {
						line.WriteByte(byte('0' + x/p%10))
					} else {
						line.WriteByte(' ')
					}
				}
				b.WriteString(strings.TrimRight(line.String(), " ") + "\n")
			}
		}
		for y, row := range r.Rows {
			if r.rulers {
				fmt.Fprintf(&b, "%*d  ", gutter, y0+y)
			}
			b.WriteString(row[t*r.keyWidth:end*r.keyWidth] + "\n")
		}
	}
	if r.legend {
		parts := make([]string, len(r.order))
		for i, k := range r.order {
			e := r.Legend[k]
			if e.Name == doc.TransparentName || e.Color == "" {
				parts[i] = k + " " + e.Name
			} else {
				parts[i] = k + " " + e.Name + " " + e.Color
			}
		}
		b.WriteString("legend: " + strings.Join(parts, "  ") + "\n")
	}
	return b.String()
}

type getOp struct{}

func (getOp) Spec() Spec {
	return Spec{
		Name: "get", Group: "observe",
		Summary: "Print the key, color and name at one pixel",
		Args: append([]ArgSpec{
			{Name: "at", Kind: KindPoint, Required: true, Help: "the pixel"},
		}, viewArgs...),
		Examples: []string{"get 5,3", "get 5,3 --json", "get 5,3 --composite"},
	}
}

// GetReport is the result of get. Its JSON form is the --json output of
// `pxo get` (docs/cli.md#observation-non-mutating, D55).
type GetReport struct {
	At    [2]int `json:"at"`
	Key   string `json:"key,omitempty"`  // none for a blended composite pixel (D57)
	Name  string `json:"name,omitempty"` // none for a blended composite pixel
	Color string `json:"color"`          // #rrggbb, or #rrggbbaa when not opaque
}

// Observe reads one pixel of the target cel.
func (getOp) Observe(d *doc.Doc, args Args) (Report, error) {
	p := args.Point("at")
	if err := inCanvas(d, "at", p); err != nil {
		return nil, err
	}
	v, err := readView(d, args)
	if err != nil {
		return nil, err
	}
	idx := v.at(d, p.X, p.Y)
	if idx == blendedIndex {
		px := v.img.NRGBAAt(p.X, p.Y)
		return &GetReport{At: [2]int{p.X, p.Y}, Color: color.Hex(doc.RGBA{R: px.R, G: px.G, B: px.B, A: px.A})}, nil
	}
	e := d.Palette.Entries[idx]
	return &GetReport{At: [2]int{p.X, p.Y}, Key: e.Key, Name: e.Name, Color: color.Hex(e.Color)}, nil
}

// Text is the human form, like a line of palette list: `o  #1a1c2c  ink`.
func (r *GetReport) Text() string {
	if r.Key == "" {
		return "+  " + r.Color + "  blended\n"
	}
	return r.Key + "  " + r.Color + "  " + r.Name + "\n"
}

type statsOp struct{}

func (statsOp) Spec() Spec {
	return Spec{
		Name: "stats", Group: "observe",
		Summary:  "Print the filled pixel count, coverage, content bbox and the count of each color",
		Args:     viewArgs,
		Examples: []string{"stats", "stats --json", "stats --composite"},
	}
}

// StatsReport is the result of stats. Its JSON form is the --json output
// of `pxo stats` (docs/cli.md#observation-non-mutating, D55).
type StatsReport struct {
	Size     [2]int       `json:"size"`
	Filled   int          `json:"filled"`            // non-transparent pixels
	Blended  int          `json:"blended,omitempty"` // composite pixels that are no palette color; part of filled (D57)
	Coverage float64      `json:"coverage"`          // filled / (w*h), rounded to 4 decimals
	BBox     *[4]int      `json:"bbox,omitempty"`    // [x, y, w, h] of the filled pixels; omitted when none
	Colors   []StatsColor `json:"colors"`            // used entries in palette order, without transparent
}

// StatsColor is one used palette entry of a StatsReport.
type StatsColor struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Color string `json:"color"`
	Count int    `json:"count"`
}

// Observe counts the target cel's pixels.
func (statsOp) Observe(d *doc.Doc, args Args) (Report, error) {
	view, err := readView(d, args)
	if err != nil {
		return nil, err
	}
	pix := view.pix
	counts := make([]int, d.Palette.Len())
	blended := 0
	for _, v := range pix {
		if v == blendedIndex {
			blended++
			continue
		}
		counts[v]++
	}
	r := StatsReport{Size: [2]int{d.W, d.H}, Colors: []StatsColor{}, Blended: blended, Filled: blended}
	for i := 1; i < len(counts); i++ {
		if counts[i] > 0 {
			e := d.Palette.Entries[i]
			r.Colors = append(r.Colors, StatsColor{Key: e.Key, Name: e.Name, Color: color.Hex(e.Color), Count: counts[i]})
			r.Filled += counts[i]
		}
	}
	r.Coverage = math.Round(float64(r.Filled)/float64(d.W*d.H)*1e4) / 1e4
	if bb, ok := contentBBox(d, pix); ok {
		r.BBox = &[4]int{bb.X, bb.Y, bb.W, bb.H}
	}
	return &r, nil
}

// Text is the human form: labelled lines, then one line per color with
// its count.
//
//	size     16x16
//	filled   30 of 256 px (11.72%)
//	bbox     4,0 8,5
//	colors   2
//	  20  o  #1a1c2c  ink
//	  10  g  #38b764  glass
func (r *StatsReport) Text() string {
	var b strings.Builder
	line := func(label, value string) { fmt.Fprintf(&b, "%-8s %s\n", label, value) }
	line("size", fmt.Sprintf("%dx%d", r.Size[0], r.Size[1]))
	line("filled", fmt.Sprintf("%d of %d px (%.2f%%)", r.Filled, r.Size[0]*r.Size[1], r.Coverage*100))
	bbox := "none"
	if r.BBox != nil {
		bbox = fmt.Sprintf("%d,%d %d,%d", r.BBox[0], r.BBox[1], r.BBox[2], r.BBox[3])
	}
	line("bbox", bbox)
	if r.Blended > 0 {
		line("blended", fmt.Sprintf("%d px", r.Blended))
	}
	line("colors", strconv.Itoa(len(r.Colors)))
	nw, cw := 0, 0
	for _, c := range r.Colors {
		nw, cw = max(nw, len(strconv.Itoa(c.Count))), max(cw, len(c.Color))
	}
	for _, c := range r.Colors {
		fmt.Fprintf(&b, "  %*d  %s  %-*s  %s\n", nw, c.Count, c.Key, cw, c.Color, c.Name)
	}
	return b.String()
}
