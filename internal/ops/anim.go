package ops

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// The animation helpers (docs/drawing.md#animation-helpers-done). They change
// a layer in some frames and leave its other frames as they look, also where
// frames share a cel.

func init() {
	for _, op := range []Op{frameShiftLayerOp{}, tweenOp{}, animBobOp{}, animBreatheOp{}, animBlinkOp{}} {
		Default.Register(op)
	}
}

var (
	layersArgSpec = ArgSpec{Name: "layer", Kind: KindString, Required: true, Repeat: true, Help: "layer name or index; several move together"}
	animFramesArg = ArgSpec{Name: "frames", Kind: KindString, Flag: true, Default: "all", Help: "a range <from>-<to>, a frame, tag:<name> for all frames of a tag, or all"}
)

// animFrames resolves --frames, whose default is all. The frames must exist:
// the helpers add none.
func animFrames(d *doc.Doc, a Args) ([]int, error) {
	v := "all"
	if a.Has("frames") {
		v = a.String("frames")
	}
	frames, err := celFrames(d, "frames", v)
	if e, ok := errors.AsType[*errs.Error](err); ok && e.Code == errs.UnknownFrame && !validTag(v) {
		last, _ := strconv.Atoi(v[strings.LastIndex(v, "-")+1:])
		return nil, e.WithHint("frames are 0..%d; add the missing ones first with frame add --dup, %s", len(d.Frames)-1, times(last-len(d.Frames)+1))
	}
	return frames, err
}

func times(n int) string {
	if n == 1 {
		return "once"
	}
	return fmt.Sprintf("%d times", n)
}

// motionFrames is animFrames for a motion, which takes two frames.
func motionFrames(d *doc.Doc, a Args) ([]int, error) {
	frames, err := animFrames(d, a)
	if err != nil || len(frames) > 1 {
		return frames, err
	}
	e := errs.New(errs.Usage, "a motion needs at least 2 frames").WithArg("frames")
	if len(d.Frames) == 1 {
		return nil, e.WithHint("the document has 1 frame; copy it first with frame add --dup, 3 times for a loop of 4")
	}
	return nil, e.WithHint("give a range, such as --frames 0-%d", len(d.Frames)-1)
}

// openLayers resolves the layers a helper redraws, each once, and fails when
// one is locked.
func openLayers(d *doc.Doc, names []string) ([]int, error) {
	var out []int
	for _, name := range names {
		l, err := layerArg(d, "layer", name)
		if err != nil {
			return nil, err
		}
		if d.Layers[l].Locked {
			return nil, errs.New(errs.LayerLocked, "layer %q is locked", d.Layers[l].Name).
				WithHint("unlock it first with layer unlock %s", d.Layers[l].Name).WithArg("layer")
		}
		if !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	return out, nil
}

// redraw gives layer the pixels want in those frames, and no other look in any
// other frame. A frame that looks right already is left alone, link included.
// Frames that share a cel keep sharing it when all of them are to look the
// same; otherwise those that change, and those that showed a changed cel, get
// pixels of their own.
func (c *Ctx) redraw(layer int, want map[int][]doc.Index) {
	d := c.Doc
	blank := make([]doc.Index, d.W*d.H)
	look := func(f int) []doc.Index {
		if p := d.Pixels(layer, f); p != nil {
			return p
		}
		return blank
	}
	change := map[int][]doc.Index{}
	for f, pix := range want {
		if !slices.Equal(look(f), pix) {
			change[f] = pix
		}
	}
	for _, root := range slices.Sorted(maps.Keys(change)) {
		if d.LinkOf(layer, root) >= 0 {
			continue
		}
		var users []int
		together := true
		for u := range d.Frames {
			if d.LinkOf(layer, u) == root {
				users = append(users, u)
				together = together && slices.Equal(change[u], change[root])
			}
		}
		for _, u := range users {
			if together {
				delete(change, u) // it follows its root
			} else {
				c.unlinkCel(layer, u)
			}
		}
	}
	for _, f := range slices.Sorted(maps.Keys(change)) {
		c.unlinkCel(layer, f)
		pix := look(f)
		for p, v := range change[f] {
			if pix[p] != v {
				c.SetAt(layer, f, p%d.W, p/d.W, v)
			}
		}
	}
}

// moved returns src, a cel of d, moved by dx,dy, and how many of its pixels
// left the canvas.
func moved(d *doc.Doc, src []doc.Index, by doc.Point) (out []doc.Index, lost int) {
	out = make([]doc.Index, d.W*d.H)
	for p, v := range src {
		if v == doc.Transparent {
			continue
		}
		if x, y := p%d.W+by.X, p/d.W+by.Y; x >= 0 && y >= 0 && x < d.W && y < d.H {
			out[y*d.W+x] = v
		} else {
			lost++
		}
	}
	return out, lost
}

// warnLost warns of pixels that a motion took off the canvas.
func (c *Ctx) warnLost(lost int, frames []int) {
	if lost > 0 {
		c.Warn("%s fell off the canvas in %s", plural(lost, "pixel"), frameList(frames))
	}
}

// frameList is "frame 2" or "frames 2, 3".
func frameList(frames []int) string {
	s := make([]string, len(frames))
	for i, f := range frames {
		s[i] = strconv.Itoa(f)
	}
	if len(s) == 1 {
		return "frame " + s[0]
	}
	return "frames " + strings.Join(s, ", ")
}

// slide moves what layers have in each frame by offset(i), i counting frames.
func (c *Ctx) slide(layers, frames []int, offset func(i int) doc.Point) {
	d := c.Doc
	lost, where := 0, []int{}
	for _, l := range layers {
		want := map[int][]doc.Index{}
		for i, f := range frames {
			by := offset(i)
			if src := d.Pixels(l, f); src != nil && by != (doc.Point{}) {
				pix, n := moved(d, src, by)
				want[f] = pix
				if lost += n; n > 0 && !slices.Contains(where, f) {
					where = append(where, f)
				}
			}
		}
		c.redraw(l, want)
	}
	slices.Sort(where)
	c.warnLost(lost, where)
}

// warnEmpty warns of the layers that have nothing to animate in some of
// frames, as those that frame add makes without --dup.
func (c *Ctx) warnEmpty(layers, frames []int) {
	d := c.Doc
	for _, l := range layers {
		var none []int
		for _, f := range frames {
			if p := d.Pixels(l, f); p == nil || !slices.ContainsFunc(p, func(v doc.Index) bool { return v != doc.Transparent }) {
				none = append(none, f)
			}
		}
		if len(none) > 0 {
			c.Warn("layer %q is empty in %s, so nothing moves there; a frame added without --dup starts empty", d.Layers[l].Name, frameList(none))
		}
	}
}

// ---- easing

// ratio is a fraction with a positive denominator. The motions are whole
// numbers all through, so that they are the same on every machine.
type ratio struct{ num, den int64 }

// The easings of tween.
const (
	easeLinear = "linear"
	easeIn     = "in"
	easeOut    = "out"
	easeInOut  = "in-out"
)

// ease returns how much of the way is done at i/n of the time.
func ease(kind string, i, n int) ratio {
	p, q := int64(i), int64(n)
	switch kind {
	case easeIn:
		return ratio{p * p, q * q}
	case easeOut:
		return ratio{q*q - (q-p)*(q-p), q * q}
	case easeInOut:
		return ratio{p * p * (3*q - 2*p), q * q * q}
	}
	return ratio{p, q}
}

// along returns r of the way by, in whole pixels. A half goes to the farther
// pixel, or to the nearer one with back, alike in every direction.
func (r ratio) along(by doc.Point, back bool) doc.Point {
	part := func(v int) int {
		n := 2*int64(abs(v))*r.num + r.den
		if back {
			n--
		}
		out := int(n / (2 * r.den))
		if v < 0 {
			return -out
		}
		return out
	}
	return doc.Point{X: part(by.X), Y: part(by.Y)}
}

// swing returns how far a loop of n frames is from its rest at frame i: out in
// its first half and back in the second, slow at both ends. Halves go out
// early and come back early, so that 4 frames are rest, out, out, rest.
func swing(by doc.Point, i, n int) doc.Point {
	if 2*i <= n {
		return ease(easeInOut, 2*i, n).along(by, false)
	}
	return ease(easeInOut, 2*(n-i), n).along(by, true)
}

// ---- frame shift-layer

type frameShiftLayerOp struct{}

func (frameShiftLayerOp) Spec() Spec {
	return Spec{
		Name: "frame shift-layer", Group: "frames", Mutates: true,
		Summary: "Move layers by dx,dy in some frames; the other frames keep their look, also when they share its pixels",
		Args: []ArgSpec{
			layersArgSpec,
			{Name: "by", Kind: KindPoint, Required: true, Help: "dx,dy in pixels; negative is left and up"},
			animFramesArg,
		},
		Examples: []string{"frame shift-layer body 0,-1 --frames 2-3", "frame shift-layer arm sword 1,0 --frames 1"},
	}
}

func (frameShiftLayerOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	layers, err := openLayers(d, strs(a["layer"]))
	if err != nil {
		return err
	}
	frames, err := animFrames(d, a)
	if err != nil {
		return err
	}
	by := a.Point("by")
	ctx.warnEmpty(layers, frames)
	ctx.slide(layers, frames, func(int) doc.Point { return by })
	return nil
}

// strs is the value of a repeated string argument.
func strs(v any) []string { s, _ := v.([]string); return s }

// ---- tween

type tweenOp struct{}

func (tweenOp) Spec() Spec {
	return Spec{
		Name: "tween", Group: "frames", Mutates: true,
		Summary: "Move layers along a line over some frames, in whole pixels: each frame gets the first one's picture, farther on",
		Args: []ArgSpec{
			layersArgSpec,
			{Name: "by", Kind: KindPoint, Required: true, Help: "dx,dy from the first frame to the last; negative is left and up"},
			animFramesArg,
			{Name: "ease", Kind: KindEnum, Flag: true, Enum: []string{easeLinear, easeIn, easeOut, easeInOut}, Default: easeLinear,
				Help: "linear keeps one speed, in starts slow, out ends slow, in-out does both"},
		},
		Examples: []string{"tween sword 8,0 --frames 0-4", "tween ball shadow 0,6 --frames 0-3 --ease in"},
	}
}

func (tweenOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	layers, err := openLayers(d, strs(a["layer"]))
	if err != nil {
		return err
	}
	frames, err := motionFrames(d, a)
	if err != nil {
		return err
	}
	for _, l := range layers {
		if c := d.Pixels(l, frames[0]); trimmed(d, c) == nil {
			return errs.New(errs.Usage, "layer %q is empty in frame %d, where the motion starts", d.Layers[l].Name, frames[0]).
				WithHint("draw it there first, or start --frames where it is drawn").WithArg("layer")
		}
	}
	kind := a.String("ease")
	lost, where := 0, map[int]bool{}
	for _, l := range layers {
		src := slices.Clone(d.Pixels(l, frames[0]))
		shape := trimmed(d, src)
		want := map[int][]doc.Index{}
		var other []int
		for i, f := range frames {
			pix, n := moved(d, src, ease(kind, i, len(frames)-1).along(a.Point("by"), false))
			want[f] = pix
			if lost += n; n > 0 {
				where[f] = true
			}
			if old := trimmed(d, d.Pixels(l, f)); old != nil && !old.equal(shape) && !slices.Equal(d.Pixels(l, f), pix) {
				other = append(other, f)
			}
		}
		if len(other) > 0 {
			ctx.Warn("what layer %q had in %s is replaced by its picture of frame %d; frame shift-layer moves what each frame has",
				d.Layers[l].Name, frameList(other), frames[0])
		}
		ctx.redraw(l, want)
	}
	ctx.warnLost(lost, slices.Sorted(maps.Keys(where)))
	return nil
}

// trim is a cel without its clear margin.
type trim struct {
	box doc.Rect
	pix []doc.Index
}

// trimmed returns the drawn part of pix, a cel of d, or nil when it is empty.
func trimmed(d *doc.Doc, pix []doc.Index) *trim {
	if pix == nil {
		return nil
	}
	box, ok := contentBBox(d, pix)
	if !ok {
		return nil
	}
	t := &trim{box: box}
	for y := box.Y; y < box.Y+box.H; y++ {
		t.pix = append(t.pix, pix[y*d.W+box.X:y*d.W+box.X+box.W]...)
	}
	return t
}

// equal reports whether p and q are the same picture, wherever it is.
func (p *trim) equal(q *trim) bool {
	return p.box.W == q.box.W && p.box.H == q.box.H && slices.Equal(p.pix, q.pix)
}

// ---- anim bob

type animBobOp struct{}

func (animBobOp) Spec() Spec {
	return Spec{
		Name: "anim bob", Group: "frames", Mutates: true,
		Summary: "Move layers up and back down over some frames, as a loop: 4 frames are rest, up, up, rest",
		Args: []ArgSpec{
			layersArgSpec,
			{Name: "by", Kind: KindPoint, Flag: true, Default: "0,-1", Help: "dx,dy of the farthest frame, added to what the frames have; negative is left and up"},
			animFramesArg,
		},
		Examples: []string{"anim bob ghost", "anim bob coin glint --by 0,-2 --frames 0-7"},
	}
}

func (animBobOp) Apply(ctx *Ctx, a Args) error {
	layers, err := openLayers(ctx.Doc, strs(a["layer"]))
	if err != nil {
		return err
	}
	frames, err := motionFrames(ctx.Doc, a)
	if err != nil {
		return err
	}
	by := doc.Point{Y: -1}
	if a.Has("by") {
		by = a.Point("by")
	}
	var away []int
	for i, f := range frames {
		if swing(by, i, len(frames)) != (doc.Point{}) {
			away = append(away, f)
		}
	}
	ctx.warnEmpty(layers, away)
	ctx.slide(layers, frames, func(i int) doc.Point { return swing(by, i, len(frames)) })
	return nil
}

// ---- anim breathe

type animBreatheOp struct{}

func (animBreatheOp) Spec() Spec {
	return Spec{
		Name: "anim breathe", Group: "frames", Mutates: true,
		Summary: "Let a figure breathe over some frames, as a loop: its upper part sinks by a pixel and comes back, and its feet stay",
		Args: []ArgSpec{
			{Name: "layer", Kind: KindString, Required: true, Repeat: true, Help: "layer name or index; name all layers of the figure, so that they stay together; a second run adds to the first"},
			animFramesArg,
		},
		Examples: []string{"anim breathe body", "anim breathe body head hair --frames 0-3"},
	}
}

// minBreathe is how many rows a figure needs to breathe.
const minBreathe = 4

func (animBreatheOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	layers, err := openLayers(d, strs(a["layer"]))
	if err != nil {
		return err
	}
	frames, err := motionFrames(d, a)
	if err != nil {
		return err
	}
	var low []int // the frames in which it has sunk
	for i, f := range frames {
		if swing(doc.Point{Y: 1}, i, len(frames)).Y > 0 {
			low = append(low, f)
		}
	}
	// One row for all layers and frames, so that nothing jumps.
	cut, tall, err := breatheRow(d, layers, low)
	if err != nil {
		return err
	}
	ctx.warnEmpty(layers, low)
	if !tall {
		return nil
	}
	for _, l := range layers {
		want := map[int][]doc.Index{}
		for _, f := range low {
			src := d.Pixels(l, f)
			if src == nil {
				continue
			}
			pix := slices.Clone(src)
			copy(pix[d.W:(cut+1)*d.W], src[:cut*d.W])
			clear(pix[:d.W])
			want[f] = pix
		}
		ctx.redraw(l, want)
	}
	return nil
}

// breatheRow returns the row that goes when the figure on layers sinks in
// frames: the one most like the row above it from the middle of the figure to
// three quarters down, so that neither a face nor the feet lose anything, and
// the nearest to the waist of equal ones. ok is false when nothing is drawn.
func breatheRow(d *doc.Doc, layers, frames []int) (row int, ok bool, err error) {
	top, bottom := d.H, -1
	var cels [][]doc.Index
	for _, l := range layers {
		for _, f := range frames {
			pix := d.Pixels(l, f)
			if pix == nil {
				continue
			}
			if box, ok := contentBBox(d, pix); ok {
				cels = append(cels, pix)
				top, bottom = min(top, box.Y), max(bottom, box.Y+box.H-1)
			}
		}
	}
	if len(cels) == 0 {
		return 0, false, nil
	}
	h := bottom - top + 1
	if h < minBreathe {
		return 0, false, errs.New(errs.Usage, "the figure is %s high, too small to lose one", plural(h, "row")).
			WithHint("move it with anim bob instead").WithArg("layer")
	}
	from, to := top+h/2, top+(3*h-1)/4
	waist := top + 5*h/8
	best := -1
	for y := from; y <= to; y++ {
		cost := 0
		for _, pix := range cels {
			for x := range d.W {
				if pix[y*d.W+x] != pix[(y-1)*d.W+x] {
					cost++
				}
			}
		}
		if best < 0 || cost < best || cost == best && abs(y-waist) < abs(row-waist) {
			best, row = cost, y
		}
	}
	return row, true, nil
}

// ---- anim blink

type animBlinkOp struct{}

// ownRefs marks animBlinkOp as an op that resolves its references itself: an
// anchor can be in another place in every frame it draws in.
func (animBlinkOp) ownRefs() {}

func (animBlinkOp) Spec() Spec {
	return Spec{
		Name: "anim blink", Group: "frames", Mutates: true,
		Summary: "Close the eyes in some frames: put the part of a closed eye over each eye",
		Args: []ArgSpec{
			{Name: "part", Kind: KindString, Required: true, Help: "the part with the closed eye, as large as the open one so that it covers it"},
			{Name: "at", Kind: KindPoint, Required: true, Repeat: true, Help: "where an eye is, as --align says; an anchor is read in each frame, but bob, breathe and tween don't move it, so blink first"},
			{Name: "frames", Kind: KindString, Flag: true, Help: "the frames with closed eyes: a frame, a range <from>-<to>, or tag:<name> for all frames of a tag (default: the last frame)"},
			{Name: "layer", Kind: KindString, Flag: true, Help: "the layer to draw on (name or index); default: the active layer"},
			alignArg,
		},
		Examples: []string{"anim blink eye_closed @eye_l @eye_r", "anim blink lid 5,6 9,6 --frames 3 --layer face"},
	}
}

func (o animBlinkOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	layer := d.Layers[ctx.Layer].Name
	if a.Has("layer") {
		layer = a.String("layer")
	}
	layers, err := openLayers(d, []string{layer})
	if err != nil {
		return err
	}
	p, err := partArg(d, "part", a.String("part"))
	if err != nil {
		return err
	}
	frames := []int{len(d.Frames) - 1}
	if a.Has("frames") {
		if frames, err = animFrames(d, a); err != nil {
			return err
		}
	} else if len(d.Frames) == 1 {
		return errs.New(errs.Usage, "a blink needs a frame with open eyes too").
			WithHint("the document has 1 frame; copy it first with frame add --dup").WithArg("frames")
	}
	want := map[int][]doc.Index{}
	lost, where := 0, []int{}
	for _, f := range frames {
		args, err := Resolve(d, f, o.Spec(), a)
		if err != nil {
			return err
		}
		pix := make([]doc.Index, d.W*d.H)
		copy(pix, d.Pixels(layers[0], f))
		before := lost
		ats, _ := args["at"].([]doc.Point)
		for _, at := range ats {
			at = alignPart(p, at, a.String("align"))
			for i, v := range p.Pix {
				x, y := at.X+i%p.W, at.Y+i/p.W
				switch {
				case v == doc.Transparent:
				case !ctx.In(x, y):
					lost++
				default:
					pix[y*d.W+x] = v
				}
			}
		}
		if lost > before {
			where = append(where, f)
		}
		want[f] = pix
	}
	ctx.redraw(layers[0], want)
	ctx.warnLost(lost, where)
	if len(frames) == len(d.Frames) {
		ctx.Warn("the eyes are closed in every frame, so nothing blinks")
	}
	return nil
}
