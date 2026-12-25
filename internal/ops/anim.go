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
	animMarkerArg = ArgSpec{Name: "move-markers", Kind: KindBool, Flag: true, Help: "move the anchors along, whatever layer they are for; of several calls that move one figure, give it to one"}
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

// ---- markers

// motion is how far a helper moves what the rows above row floor have in a frame.
type motion struct {
	frame int
	by    doc.Point
	floor int
}

// motions is the motion of each of frames, by offset(i), i counting frames. Those
// that stay where they are are left out.
func motions(d *doc.Doc, frames []int, offset func(i int) doc.Point) []motion {
	var out []motion
	for i, f := range frames {
		if by := offset(i); by != (doc.Point{}) {
			out = append(out, motion{f, by, d.H})
		}
	}
	return out
}

// anchorIn is where the anchor called name is in frame.
func anchorIn(d *doc.Doc, name string, frame int) doc.Point {
	if p, ok := d.Frames[frame].Anchors[name]; ok {
		return p
	}
	return d.Anchors[name]
}

// markersAlong moves the markers by the motions as shift --move-markers does:
// anchors get a position in the frames that move. Motions that are the same in
// every frame of the document move the regions too, which have no position in a
// frame.
func (c *Ctx) markersAlong(moves []motion) error {
	d := c.Doc
	run := func(m motion, frames []int) error {
		return markerMove{
			m: carry{
				area: doc.Rect{W: d.W, H: m.floor}, w: d.W, h: d.H,
				cover: func(p doc.Point) doc.Rect { return onePixel(doc.Point{X: p.X + m.by.X, Y: p.Y + m.by.Y}) },
			},
			frames: frames, arg: animMarkerArg.Name, hint: ", or leave out --move-markers",
		}.move(d)
	}
	if len(moves) == len(d.Frames) && !slices.ContainsFunc(moves, func(m motion) bool {
		return m.by != moves[0].by || m.floor != moves[0].floor
	}) {
		all := make([]int, len(moves))
		for i, m := range moves {
			all[i] = m.frame
		}
		return run(moves[0], all)
	}
	for _, m := range moves {
		if err := run(m, []int{m.frame}); err != nil {
			return err
		}
	}
	return nil
}

// under reports whether the anchor place p lies on what layers show in frame: of the
// visible layers with a pixel there or next to it, the topmost is one of them. So a
// background that scrolls behind a figure has none of the figure's anchors.
func under(d *doc.Doc, layers []int, frame int, p doc.Point) bool {
	for l, layer := range slices.Backward(d.Layers) {
		if !layer.Art() || d.Pixels(l, frame) == nil {
			continue
		}
		for y := max(p.Y-1, 0); y <= min(p.Y+1, d.H-1); y++ {
			for x := max(p.X-1, 0); x <= min(p.X+1, d.W-1); x++ {
				if d.Pixel(l, frame, x, y) != doc.Transparent {
					return slices.Contains(layers, l)
				}
			}
		}
	}
	return false
}

// warnLeft warns of the anchors on what the motions move, as they stay behind.
// One that isn't at rest(name), its place in a frame at rest, was placed in that
// frame by hand or by another call, and is left out. It is called before the pixels
// move.
func (c *Ctx) warnLeft(layers []int, moves []motion, rest func(name string) doc.Point) {
	d := c.Doc
	left, where := map[string]bool{}, map[int]bool{}
	for _, m := range moves {
		for name := range d.Anchors {
			if p := anchorIn(d, name, m.frame); p == rest(name) && p.Y < m.floor && under(d, layers, m.frame, p) {
				left[name], where[m.frame] = true, true
			}
		}
	}
	c.warnAnchors(left, where)
}

func (c *Ctx) warnAnchors(left map[string]bool, where map[int]bool) {
	if len(left) == 0 {
		return
	}
	what, them, follow := "anchor", "it", "stays"
	if len(left) > 1 {
		what, them, follow = "anchors", "them", "stay"
	}
	c.Warn("%s %s %s in place in %s while the drawing under %s moves; to take all anchors along, undo and run this again with --move-markers, or place one with anchor set --frame",
		what, strings.Join(slices.Sorted(maps.Keys(left)), ", "), follow, frameList(slices.Sorted(maps.Keys(where))), them)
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
			animMarkerArg,
		},
		Examples: []string{"frame shift-layer body 0,-1 --frames 2-3", "frame shift-layer arm sword 1,0 --frames 1 --move-markers"},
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
	by := func(int) doc.Point { return a.Point("by") }
	ctx.warnEmpty(layers, frames)
	moves := motions(d, frames, by)
	if a.Bool(animMarkerArg.Name) {
		if err := ctx.markersAlong(moves); err != nil {
			return err
		}
	} else {
		ctx.warnLeft(layers, moves, func(name string) doc.Point { return d.Anchors[name] })
	}
	ctx.slide(layers, frames, by)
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
			animMarkerArg,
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
	offset := func(i int) doc.Point {
		return ease(a.String("ease"), i, len(frames)-1).along(a.Point("by"), false)
	}
	if err := ctx.tweenMarkers(layers, frames, offset, a.Bool(animMarkerArg.Name)); err != nil {
		return err
	}
	lost, where := 0, map[int]bool{}
	for _, l := range layers {
		src := slices.Clone(d.Pixels(l, frames[0]))
		shape := trimmed(d, src)
		want := map[int][]doc.Index{}
		var other []int
		for i, f := range frames {
			pix, n := moved(d, src, offset(i))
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

// tweenMarkers gives every anchor its place in the first frame in the others too,
// moved like the picture, so that running the tween again replaces it. Without
// move it only warns of the anchors on the picture that aren't there.
func (c *Ctx) tweenMarkers(layers, frames []int, offset func(i int) doc.Point, move bool) error {
	d := c.Doc
	mm := markerMove{m: carry{w: d.W, h: d.H}, arg: animMarkerArg.Name, hint: ", or leave out --move-markers"}
	left, where := map[string]bool{}, map[int]bool{}
	lost, lostIn := map[string]bool{}, map[int]bool{} // places of their own
	for _, name := range doc.SortedKeys(d.Anchors) {
		start := anchorIn(d, name, frames[0])
		on := under(d, layers, frames[0], start)
		for i, f := range frames {
			by := offset(i)
			mm.m.cover = func(p doc.Point) doc.Rect { return onePixel(doc.Point{X: p.X + by.X, Y: p.Y + by.Y}) }
			switch p := (doc.Point{X: start.X + by.X, Y: start.Y + by.Y}); {
			case p == anchorIn(d, name, f):
			case !move:
				if on && anchorIn(d, name, f) == start {
					left[name], where[f] = true, true
				}
			default:
				q, err := mm.anchor(name, start)
				if err != nil {
					return err
				}
				if !on && anchorIn(d, name, f) != start {
					lost[name], lostIn[f] = true, true
				}
				if d.Frames[f].Anchors == nil {
					d.Frames[f].Anchors = map[string]doc.Point{}
				}
				d.Frames[f].Anchors[name] = q
			}
		}
	}
	c.warnAnchors(left, where)
	if len(lost) > 0 {
		c.Warn("the places that %s had in %s are replaced by those of frame %d, moved; frame shift-layer adds to what each frame has",
			strings.Join(slices.Sorted(maps.Keys(lost)), ", "), frameList(slices.Sorted(maps.Keys(lostIn))), frames[0])
	}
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
			animMarkerArg,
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
	offset := func(i int) doc.Point { return swing(by, i, len(frames)) }
	moves := motions(ctx.Doc, frames, offset)
	away := make([]int, len(moves))
	for i, m := range moves {
		away[i] = m.frame
	}
	ctx.warnEmpty(layers, away)
	if err := ctx.loopMarkers(layers, frames[0], moves, a.Bool(animMarkerArg.Name)); err != nil {
		return err
	}
	ctx.slide(layers, frames, offset)
	return nil
}

// loopMarkers moves the anchors by the motions of a loop that is at rest in frame
// rest, or warns of those that stay behind.
func (c *Ctx) loopMarkers(layers []int, rest int, moves []motion, move bool) error {
	if move {
		return c.markersAlong(moves)
	}
	c.warnLeft(layers, moves, func(name string) doc.Point { return anchorIn(c.Doc, name, rest) })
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
			{Name: "split-row", Kind: KindInt, Flag: true, Help: "the canvas row that goes when the rows above it sink, such as one of plain cloth; default: the one most like the row above it, near the waist"},
			{Name: animMarkerArg.Name, Kind: KindBool, Flag: true, Help: "move the anchors above that row along, whatever layer they are for; of several calls that move one figure, give it to one"},
		},
		Examples: []string{"anim breathe body", "anim breathe body head hair --frames 0-3 --move-markers", "anim breathe body --split-row 18"},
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
	fig := figureOn(d, layers, low)
	var cut int
	if a.Has("split-row") {
		cut, err = fig.givenRow(a.Int("split-row"))
	} else {
		cut, err = fig.breatheRow(d)
	}
	if err != nil {
		return err
	}
	ctx.warnEmpty(layers, low)
	if fig.cels == nil {
		return nil
	}
	moves := make([]motion, len(low))
	for i, f := range low {
		moves[i] = motion{f, doc.Point{Y: 1}, cut}
	}
	if err := ctx.loopMarkers(layers, frames[0], moves, a.Bool(animMarkerArg.Name)); err != nil {
		return err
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

// figure is what some layers have in some frames: the first and last row with a
// pixel, and the cels, which are nil when nothing is drawn.
type figure struct {
	top, bottom int
	cels        [][]doc.Index
}

func figureOn(d *doc.Doc, layers, frames []int) figure {
	fig := figure{top: d.H, bottom: -1}
	for _, l := range layers {
		for _, f := range frames {
			pix := d.Pixels(l, f)
			if pix == nil {
				continue
			}
			if box, ok := contentBBox(d, pix); ok {
				fig.cels = append(fig.cels, pix)
				fig.top, fig.bottom = min(fig.top, box.Y), max(fig.bottom, box.Y+box.H-1)
			}
		}
	}
	return fig
}

// givenRow is row, when the figure has rows above it that can sink.
func (fig figure) givenRow(row int) (int, error) {
	if fig.cels == nil || row > fig.top && row <= fig.bottom {
		return row, nil
	}
	e := errs.New(errs.Usage, "row %d can't go: the figure has rows %d to %d, and one above it must be left to sink", row, fig.top, fig.bottom).WithArg("split-row")
	if fig.top == fig.bottom {
		return 0, e.WithHint("move it with anim bob instead")
	}
	return 0, e.WithHint("use --split-row %d to %d, or leave it out", fig.top+1, fig.bottom)
}

// breatheRow returns the row that goes when the figure sinks: the one most like
// the row above it from the middle of the figure to three quarters down, so that
// neither a face nor the feet lose anything, and the nearest to the waist of
// equal ones.
func (fig figure) breatheRow(d *doc.Doc) (row int, err error) {
	if fig.cels == nil {
		return 0, nil
	}
	h := fig.bottom - fig.top + 1
	if h < minBreathe {
		return 0, errs.New(errs.Usage, "the figure is %s high, too small to lose one", plural(h, "row")).
			WithHint("move it with anim bob instead, or choose the row with --split-row").WithArg("layer")
	}
	from, to := fig.top+h/2, fig.top+(3*h-1)/4
	waist := fig.top + 5*h/8
	best := -1
	for y := from; y <= to; y++ {
		cost := 0
		for _, pix := range fig.cels {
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
	return row, nil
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
			{Name: "at", Kind: KindPoint, Required: true, Repeat: true, Help: "where an eye is, as --align says; an anchor is read in each frame, and bob, breathe and tween move it only with --move-markers, so blink first or give them that"},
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
