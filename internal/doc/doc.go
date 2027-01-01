// Package doc is the document model: Doc, Palette, Ramp, Layer, Frame, Cel, Region,
// Anchor and Part.
//
// Pixels are stored as palette indices. Index 0 is always the transparent
// entry ".", so the zero value of a pixel buffer is an empty canvas. Keys are
// a file-format concern: they only matter when a document is parsed or
// serialized, which is why changing key_width never touches pixel data.
package doc

import (
	"time"

	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// Format and size limits.
const (
	FormatVersion = 1    // the `pixopher = N` header this build reads and writes
	MaxSize       = 1024 // maximum canvas width and height

	DefaultLayerName  = "main"
	DefaultDurationMS = 100
	DefaultOpacity    = 255
	DefaultBlend      = "normal"
	DefaultDirection  = "forward"
)

// Symmetry modes.
const (
	SymOff = "off"
	SymX   = "x"
	SymY   = "y"
	SymXY  = "xy"
)

// Tag directions.
const (
	DirForward  = "forward"
	DirReverse  = "reverse"
	DirPingpong = "pingpong"
)

// RGBA is a non-premultiplied 8-bit color.
type RGBA struct{ R, G, B, A uint8 }

// Index is a position in the palette. Pixels store indices.
type Index uint16

// Transparent is the index of the reserved "." entry.
const Transparent Index = 0

// Point is a pixel coordinate.
type Point struct{ X, Y int }

// Rect is a rectangle given by its top-left corner and size, as in the file
// format's [x, y, w, h].
type Rect struct{ X, Y, W, H int }

// In reports whether r lies entirely inside a w x h canvas.
func (r Rect) In(w, h int) bool {
	return r.W >= 1 && r.H >= 1 && r.X >= 0 && r.Y >= 0 && r.X+r.W <= w && r.Y+r.H <= h
}

// Doc is one pixopher document.
type Doc struct {
	Version  int // format version; FormatVersion for documents this build writes
	W, H     int
	Rev      int
	KeyWidth int // characters per pixel in grids: 1 or 2

	Meta     Meta
	Palette  Palette
	Ramps    map[string]Ramp
	Symmetry Symmetry
	Layers   []Layer
	Frames   []Frame
	Tags     []Tag
	Regions  map[string]Rect
	Anchors  map[string]Point // default positions; frames may override
	Variants map[string]Variant
	Lint     LintConfig
	Parts    map[string]Part
	Data     map[string]map[string]any // free values for the program that uses an export, see data.go
	Cels     map[CelKey]*Cel
}

// Meta is free-form document metadata.
type Meta struct {
	Title   string
	Created time.Time // zero when unset

	// ActiveLayer is the name of the layer that commands draw on when they
	// are not told otherwise. It is empty for the bottom layer, so a
	// document has one form for each state. Use ActiveLayer and
	// SetActiveLayer instead of reading it.
	ActiveLayer string

	// ActiveFrame is the index of the frame commands act on when they are
	// not told otherwise. 0 is the default.
	ActiveFrame int

	// SoloLayer is the name of the layer the viewer shows alone, or "" for
	// all of them. Only watch reads it.
	SoloLayer string

	// OnionBefore and OnionAfter are how many frames before and after the
	// shown one the viewer draws as a tinted ghost. 0 and 0 is off.
	OnionBefore, OnionAfter int

	// Light is the side the document is lit from, in the canonical form of
	// ParseLight, or "" when no op has lit it yet. The ops that light pixels
	// store the direction they used, and the light-inconsistency lint rule
	// reads it.
	Light string

	// RegionLights are the regions lit from another side than Light, as
	// shade --region-light was given them. The first whose region holds a
	// pixel lights it, so the order matters. Nil when there are none.
	RegionLights []RegionLight

	// Tile is the directions the canvas repeats in: TileX, TileY, TileXY, or
	// "" when it doesn't. Drawing then wraps around those edges.
	Tile string
}

// The directions a tile repeats in: beside itself, above and below itself,
// or both.
const (
	TileX  = "x"
	TileY  = "y"
	TileXY = "xy"
)

// Tiles reports whether the canvas repeats left to right and top to bottom.
func (d *Doc) Tiles() (x, y bool) {
	return d.Meta.Tile == TileX || d.Meta.Tile == TileXY, d.Meta.Tile == TileY || d.Meta.Tile == TileXY
}

// RegionLight is the light of one region.
type RegionLight struct {
	Region string // a name in Doc.Regions; one entry per region
	Light  string // canonical (ParseLight)
}

// BlendModes are the ways a layer can be combined with the ones below it.
var BlendModes = []string{DefaultBlend, "multiply", "add", "screen"}

// MaxOnion is the most frames of onion skin on each side.
const MaxOnion = 8

// View is the part of the header that only says where drawing goes by default
// and what a viewer shows: the active layer and frame, the solo layer and the
// onion skin. Undo and redo leave it alone.
type View struct {
	ActiveLayer             string
	ActiveFrame             int
	SoloLayer               string
	OnionBefore, OnionAfter int
}

// View returns the view settings of d.
func (d *Doc) View() View {
	m := d.Meta
	return View{m.ActiveLayer, m.ActiveFrame, m.SoloLayer, m.OnionBefore, m.OnionAfter}
}

// SetView replaces the view settings of d. It doesn't check them against the
// layers and frames.
func (d *Doc) SetView(v View) {
	d.Meta.ActiveLayer, d.Meta.ActiveFrame, d.Meta.SoloLayer = v.ActiveLayer, v.ActiveFrame, v.SoloLayer
	d.Meta.OnionBefore, d.Meta.OnionAfter = v.OnionBefore, v.OnionAfter
}

// WithoutView returns the header of d with the default view settings, to
// compare what is not view state.
func (d *Doc) WithoutView() *Doc {
	h := d.Header()
	h.SetView(View{})
	return h
}

// Ramp is an ordered list of palette entries, dark to light.
type Ramp struct {
	Steps []Index
	Base  int // step used for the bare ramp name and for relative steps
}

// DefaultBase is the base step of an n-step ramp when none is given: the
// middle step, rounding toward the dark end for even lengths.
func DefaultBase(n int) int { return (n - 1) / 2 }

// Symmetry is the document's drawing symmetry.
type Symmetry struct {
	Mode  string  // SymOff, SymX, SymY or SymXY
	AxisX float64 // vertical mirror axis; multiples of 0.5
	AxisY float64 // horizontal mirror axis; multiples of 0.5
}

// Reflections returns the mirror maps of the symmetry, in the order drawing
// applies them: across x, then y, then both for mode xy; none when it is
// off. Axes are doubled so the math stays in integers: pixel x spans x..x+1,
// so across the axis a it lands on 2a-1-x. The result may be off the canvas.
func (s Symmetry) Reflections() []func(Point) Point {
	ax, ay := int(s.AxisX*2), int(s.AxisY*2)
	mx := func(p Point) Point { return Point{X: ax - 1 - p.X, Y: p.Y} }
	my := func(p Point) Point { return Point{X: p.X, Y: ay - 1 - p.Y} }
	switch s.Mode {
	case SymX:
		return []func(Point) Point{mx}
	case SymY:
		return []func(Point) Point{my}
	case SymXY:
		return []func(Point) Point{mx, my, func(p Point) Point { return mx(my(p)) }}
	}
	return nil
}

// DefaultSymmetry is symmetry off with both axes on the canvas center.
func DefaultSymmetry(w, h int) Symmetry {
	return Symmetry{Mode: SymOff, AxisX: float64(w) / 2, AxisY: float64(h) / 2}
}

// Layer is one layer. Its index in Doc.Layers is its stacking order, bottom
// first.
type Layer struct {
	Name    string
	Visible bool
	Locked  bool
	Opacity uint8
	Blend   string

	// Reference marks a picture to draw over. Viewers show it, but it is not
	// part of the art: exports, lint and the composite ops read leave it out.
	Reference bool
}

// Art reports whether the layer is a visible part of the art: not hidden, and
// not a reference.
func (l Layer) Art() bool { return l.Visible && !l.Reference }

// NewLayer returns a visible, unlocked, opaque layer with normal blending.
func NewLayer(name string) Layer {
	return Layer{Name: name, Visible: true, Opacity: DefaultOpacity, Blend: DefaultBlend}
}

// Frame is one animation frame.
type Frame struct {
	DurationMS int
	Anchors    map[string]Point // per-frame anchor overrides; nil when none
}

// Tag is a named range of frames (0-based, inclusive).
type Tag struct {
	Name      string
	From, To  int
	Direction string
}

// Sequence is the frames of the tag in the order they play: From to To
// forward, To to From in reverse, and From up to To and back down for
// pingpong, which doesn't show either end frame twice in a row.
func (t Tag) Sequence() []int {
	var seq []int
	up := func() {
		for f := t.From; f <= t.To; f++ {
			seq = append(seq, f)
		}
	}
	switch t.Direction {
	case DirReverse:
		for f := t.To; f >= t.From; f-- {
			seq = append(seq, f)
		}
	case DirPingpong:
		up()
		for f := t.To - 1; f > t.From; f-- {
			seq = append(seq, f)
		}
	default:
		up()
	}
	return seq
}

// Variant is a named set of palette overrides.
type Variant struct {
	Ramps   map[string][]RGBA // ramp name to new colors, one per step
	Entries map[string]RGBA   // palette entry name to new color
}

// LintConfig is the [lint] section.
type LintConfig struct {
	MaxColors int      // 0 means no limit
	Disable   []string // rule names, sorted; nil when empty

	// AllowAlpha lists the palette entries stray-alpha leaves alone, sorted.
	// They are indices, so renaming an entry keeps its permission; the file
	// names them. Nil when empty.
	AllowAlpha []Index

	// Thresholds of the rules that have one. Zero means the
	// default, which lives in package lint, so a document that sets none of
	// them is unchanged. The ΔE limits are in OKLab distance times 100.
	NearDuplicateDE float64 // near-duplicate-color flags a pair closer than this
	LowContrastDE   float64 // low-contrast-ramp flags neighbor steps closer than this
	JaggyTolerance  int     // jaggy-line allows a step to differ from its neighbors by this many pixels
	FrameJitterPx   int     // frame-jitter flags a silhouette that jumps by more than this many pixels
}

// Limits of the lint thresholds, checked by Validate.
const (
	MaxLintDE         = 100.0
	MaxJaggyTolerance = 64
	MaxFrameJitterPx  = 1024
)

// Part is a reusable stamp with its own grid, using the document palette.
type Part struct {
	W, H int
	Pix  []Index // row-major, len W*H

	// Anchors are named points from the part's top-left pixel, for the program
	// that uses it. They may lie outside the part. Nil when there are none.
	Anchors map[string]Point

	// From says which part of which document this one was copied from,
	// "house.pxo:door", without the folder (see PartFrom), or is "". Only part
	// sync reads it: the document never needs the other file.
	From string
}

// CelKey identifies a cel by layer and frame index.
type CelKey struct{ Layer, Frame int }

// Cel holds the pixels of one (layer, frame). In memory a cel always covers
// the whole canvas; writers crop it to its content.
type Cel struct {
	Pix []Index // row-major, len Doc.W*Doc.H; nil when Linked

	// Linked means "same pixels as this layer's cel in frame LinkFrame".
	Linked    bool
	LinkFrame int
}

// New returns an empty w x h document: one layer named "main", one frame of
// 100 ms, a palette holding only ".", key width 1 and rev 0. Meta.Created is
// left unset; callers that create files set it from their own clock.
func New(w, h int) (*Doc, error) {
	if err := checkSize(w, h); err != nil {
		return nil, err
	}
	return &Doc{
		Version:  FormatVersion,
		W:        w,
		H:        h,
		KeyWidth: 1,
		Palette:  NewPalette(1),
		Ramps:    map[string]Ramp{},
		Symmetry: DefaultSymmetry(w, h),
		Layers:   []Layer{NewLayer(DefaultLayerName)},
		Frames:   []Frame{{DurationMS: DefaultDurationMS}},
		Regions:  map[string]Rect{},
		Anchors:  map[string]Point{},
		Data:     map[string]map[string]any{},
		Variants: map[string]Variant{},
		Parts:    map[string]Part{},
		Cels:     map[CelKey]*Cel{},
	}, nil
}

// CheckSize fails when a canvas can't be w x h: too_large above MaxSize,
// out_of_bounds below 1.
func CheckSize(w, h int) error { return checkSize(w, h) }

func checkSize(w, h int) error {
	if w > MaxSize || h > MaxSize {
		return errs.New(errs.TooLarge, "size %dx%d is too large", w, h).
			WithHint("the maximum canvas is %dx%d", MaxSize, MaxSize).WithArg("size")
	}
	if w < 1 || h < 1 {
		return errs.New(errs.OutOfBounds, "size %dx%d is empty", w, h).
			WithHint("width and height must be 1..%d", MaxSize).WithArg("size")
	}
	return nil
}

// Resize gives the canvas the size w x h and lays every cel out again,
// keeping each pixel at its coordinates: pixels beyond the new canvas are
// dropped and new ones are transparent. Nothing else changes, so the caller
// sees to the regions, anchors and symmetry axes.
func (d *Doc) Resize(w, h int) {
	if w == d.W && h == d.H {
		return
	}
	for _, c := range d.Cels {
		if c.Linked {
			continue
		}
		pix := make([]Index, w*h)
		for y := range min(h, d.H) {
			copy(pix[y*w:y*w+min(w, d.W)], c.Pix[y*d.W:])
		}
		c.Pix = pix
	}
	d.W, d.H = w, h
}

// LayerIndex returns the index of the layer called name, or -1.
func (d *Doc) LayerIndex(name string) int {
	for i, l := range d.Layers {
		if l.Name == name {
			return i
		}
	}
	return -1
}

// ActiveLayer returns the index of the active layer: the layer Meta.ActiveLayer
// names, or the bottom layer when it is empty or names no layer.
func (d *Doc) ActiveLayer() int {
	if d.Meta.ActiveLayer == "" {
		return 0
	}
	return max(d.LayerIndex(d.Meta.ActiveLayer), 0)
}

// SetActiveLayer makes layer i the active layer. The bottom layer is stored
// as the empty name, which keeps one form for each state.
func (d *Doc) SetActiveLayer(i int) {
	if i <= 0 || i >= len(d.Layers) {
		d.Meta.ActiveLayer = ""
		return
	}
	d.Meta.ActiveLayer = d.Layers[i].Name
}

// ActiveFrame returns the index of the active frame, or 0 when
// Meta.ActiveFrame is outside the document's frames.
func (d *Doc) ActiveFrame() int {
	if f := d.Meta.ActiveFrame; f > 0 && f < len(d.Frames) {
		return f
	}
	return 0
}

// SetActiveFrame makes frame f the active frame.
func (d *Doc) SetActiveFrame(f int) {
	if f <= 0 || f >= len(d.Frames) {
		f = 0
	}
	d.Meta.ActiveFrame = f
}

// Pixels returns the pixels of (layer, frame), following a link, or nil if
// the cel is empty.
func (d *Doc) Pixels(layer, frame int) []Index {
	c := d.Cels[CelKey{layer, frame}]
	if c != nil && c.Linked {
		c = d.Cels[CelKey{layer, c.LinkFrame}]
	}
	if c == nil || c.Linked {
		return nil
	}
	return c.Pix
}

// Empty reports whether the cel has no visible content of its own. A linked
// cel is never empty by itself; see Doc.PruneEmptyCels.
func (c *Cel) Empty() bool {
	if c.Linked {
		return false
	}
	for _, p := range c.Pix {
		if p != Transparent {
			return false
		}
	}
	return true
}

// DeadLinks returns the linked cels whose link shows nothing, because the
// cel it points at is empty, missing or itself linked, sorted by layer and
// frame.
func (d *Doc) DeadLinks() []CelKey {
	var out []CelKey
	for _, k := range d.CelKeys() {
		if c := d.Cels[k]; c.Linked {
			if t := d.Cels[CelKey{k.Layer, c.LinkFrame}]; t == nil || t.Linked || t.Empty() {
				out = append(out, k)
			}
		}
	}
	return out
}

// PruneEmptyCels removes cels without content, and the links to them. A
// missing cel already means "empty", so this never changes what the document
// looks like. It records nothing: a step records the links it takes away
// itself.
func (d *Doc) PruneEmptyCels() {
	for _, k := range d.DeadLinks() {
		delete(d.Cels, k)
	}
	for k, c := range d.Cels {
		if c.Empty() {
			delete(d.Cels, k)
		}
	}
}

// TrimCels removes the cels of layers and frames the document no longer has.
// Undoing or redoing a step that adds or removes layers writes empty cels
// beyond the new header before it is restored; this clears them.
func (d *Doc) TrimCels() {
	for k := range d.Cels {
		if k.Layer >= len(d.Layers) || k.Frame >= len(d.Frames) {
			delete(d.Cels, k)
		}
	}
}
