package ops

import (
	"fmt"
	"slices"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// Regions are named rects and anchors named points, which arguments refer
// to as %name and @name (docs/drawing.md#regions-and-anchors-done).

func init() {
	for _, op := range []Op{
		regionSetOp{}, regionRmOp{}, regionListOp{},
		anchorSetOp{}, anchorRmOp{}, anchorListOp{},
	} {
		Default.Register(op)
	}
}

type regionSetOp struct{}

func (regionSetOp) Spec() Spec {
	return Spec{
		Name: "region set", Group: "markers", Mutates: true,
		Summary: "Name a rect, adding the region or moving it",
		Args: []ArgSpec{
			{Name: "name", Kind: KindString, Required: true, Help: "region name, used as %name"},
			{Name: "rect", Kind: KindRect, Required: true, Help: "the rect; it must lie on the canvas"},
		},
		Examples: []string{"region set head 8,2 16,14", "region set face %head.tl+2,3 12,9"},
	}
}

func (regionSetOp) Apply(ctx *Ctx, args Args) error {
	d := ctx.Doc
	name := args.String("name")
	if err := nameArg("name", name); err != nil {
		return err
	}
	r := args.Rect("rect")
	if !r.In(d.W, d.H) {
		return errs.New(errs.OutOfBounds, "rect %d,%d %d,%d reaches outside the canvas", r.X, r.Y, r.W, r.H).
			WithHint("canvas is %dx%d; a region lies on the canvas", d.W, d.H).WithArg("rect")
	}
	d.Regions[name] = r
	return nil
}

type regionRmOp struct{}

func (regionRmOp) Spec() Spec {
	return Spec{
		Name: "region rm", Group: "markers", Mutates: true,
		Summary:  "Remove a region; its pixels stay",
		Args:     []ArgSpec{{Name: "name", Kind: KindString, Required: true, Help: "region name"}},
		Examples: []string{"region rm head"},
	}
}

func (regionRmOp) Apply(ctx *Ctx, args Args) error {
	d := ctx.Doc
	name := args.String("name")
	if _, ok := d.Regions[name]; !ok {
		return unknownMarker(errs.UnknownRegion, "region", name, doc.SortedKeys(d.Regions), "name")
	}
	delete(d.Regions, name)
	delete(d.Data, doc.DataOn(doc.DataRegion, name))
	setRegionLights(d, slices.DeleteFunc(slices.Clone(d.Meta.RegionLights), func(l doc.RegionLight) bool { return l.Region == name }))
	return nil
}

type regionListOp struct{}

func (regionListOp) Spec() Spec {
	return Spec{
		Name: "region list", Group: "markers",
		Summary:  "List the regions with their rects",
		Examples: []string{"region list", "region list --json"},
	}
}

// RegionListReport is the result of region list. Its JSON form is the
// --json output of `pxo region list` (docs/cli.md#parts-regions-anchors-done).
type RegionListReport struct {
	Regions []RegionInfo `json:"regions"` // sorted by name
}

// RegionInfo is one region of a RegionListReport.
type RegionInfo struct {
	Name string `json:"name"`
	Rect [4]int `json:"rect"` // [x, y, w, h]
}

func (regionListOp) Observe(d *doc.Doc, _ Args) (Report, error) {
	r := RegionListReport{Regions: []RegionInfo{}}
	for _, name := range doc.SortedKeys(d.Regions) {
		g := d.Regions[name]
		r.Regions = append(r.Regions, RegionInfo{Name: name, Rect: [4]int{g.X, g.Y, g.W, g.H}})
	}
	return &r, nil
}

// Text is the human form: one line per region with its rect.
//
//	flask  3,4 10,11
//	neck   6,1 4,3
func (r *RegionListReport) Text() string {
	if len(r.Regions) == 0 {
		return "no regions\n"
	}
	width := 0
	for _, g := range r.Regions {
		width = max(width, len(g.Name))
	}
	var b strings.Builder
	for _, g := range r.Regions {
		fmt.Fprintf(&b, "%-*s  %d,%d %d,%d\n", width, g.Name, g.Rect[0], g.Rect[1], g.Rect[2], g.Rect[3])
	}
	return b.String()
}

type anchorSetOp struct{}

func (anchorSetOp) Spec() Spec {
	return Spec{
		Name: "anchor set", Group: "markers", Mutates: true,
		Summary: "Name a point, adding the anchor or moving it",
		Args: []ArgSpec{
			{Name: "name", Kind: KindString, Required: true, Help: "anchor name, used as @name"},
			{Name: "at", Kind: KindPoint, Required: true, Help: "the point; it must be on the canvas, or with --part counts from the part's top-left pixel and may lie outside it"},
			{Name: "frame", Kind: KindString, Flag: true,
				Help: "set the anchor's position in this frame only (an index, or tag:<name>); the anchor must exist"},
			{Name: "part", Kind: KindString, Flag: true, Help: "give this part the anchor, for a packed atlas; it has nothing to do with the canvas's anchors"},
		},
		Examples: []string{"anchor set eye_l 12,8", "anchor set hand_r 20,18 --frame 1", "anchor set mouth %head.bottom+0,-2", "anchor set flame 3,1 --part lamp"},
	}
}

// Apply sets the anchor's default position, or with --frame the position
// that frame overrides it with (docs/file-format.md#anchors-per-frame).
func (anchorSetOp) Apply(ctx *Ctx, args Args) error {
	d := ctx.Doc
	name := args.String("name")
	if err := nameArg("name", name); err != nil {
		return err
	}
	p := args.Point("at")
	if args.Has("part") {
		return setPartAnchor(d, args, name, p)
	}
	if err := inCanvas(d, "at", p); err != nil {
		return err
	}
	if !args.Has("frame") {
		d.Anchors[name] = p
		return nil
	}
	f, err := frameArg(d, "frame", args.String("frame"))
	if err != nil {
		return err
	}
	if _, ok := d.Anchors[name]; !ok {
		return errs.New(errs.UnknownAnchor, "no anchor %q", name).
			WithHint("a frame moves an anchor that exists; add it first with anchor set %s <x,y>", name).WithArg("name")
	}
	fr := &d.Frames[f]
	if fr.Anchors == nil {
		fr.Anchors = map[string]doc.Point{}
	}
	fr.Anchors[name] = p
	return nil
}

// notInFrame refuses --frame with --part: a part is no frame's.
func notInFrame(args Args) error {
	if args.Has("frame") {
		return errs.New(errs.Usage, "--frame doesn't go with --part").
			WithHint("a part is one picture, so its anchors are the same in every frame").WithArg("frame")
	}
	return nil
}

func setPartAnchor(d *doc.Doc, args Args, name string, at doc.Point) error {
	if err := notInFrame(args); err != nil {
		return err
	}
	part := args.String("part")
	p, err := partArg(d, "part", part)
	if err != nil {
		return err
	}
	if !doc.NearPart(at) {
		return errs.New(errs.OutOfBounds, "%d,%d is too far from the part", at.X, at.Y).
			WithHint("an anchor of a part is at most %d pixels from its top-left pixel", doc.MaxSize).WithArg("at")
	}
	if p.Anchors == nil {
		p.Anchors = map[string]doc.Point{}
	}
	p.Anchors[name] = at
	d.Parts[part] = p
	return nil
}

// unknownPartAnchor is the error for an anchor that the part p, called part,
// doesn't have.
func unknownPartAnchor(p doc.Part, part, name, arg string) error {
	e := errs.New(errs.UnknownAnchor, "part %q has no anchor %q", part, name).WithArg(arg)
	names := doc.SortedKeys(p.Anchors)
	switch best := color.Closest(name, names); {
	case best != "":
		return e.WithHint("did you mean %q?", best)
	case len(names) == 0:
		return e.WithHint("add it first with anchor set %s <x,y> --part %s", name, part)
	}
	return e.WithHint("it has %s", strings.Join(names, ", "))
}

type anchorRmOp struct{}

func (anchorRmOp) Spec() Spec {
	return Spec{
		Name: "anchor rm", Group: "markers", Mutates: true,
		Summary: "Remove an anchor and every frame's position for it, or one frame's position",
		Args: []ArgSpec{
			{Name: "name", Kind: KindString, Required: true, Help: "anchor name"},
			{Name: "frame", Kind: KindString, Flag: true,
				Help: "remove only the position this frame gave it (an index, or tag:<name>); there the anchor is where it is by default again"},
			{Name: "part", Kind: KindString, Flag: true, Help: "remove the anchor of this part"},
		},
		Examples: []string{"anchor rm eye_l", "anchor rm hand_r --frame 1", "anchor rm flame --part lamp"},
	}
}

func (anchorRmOp) Apply(ctx *Ctx, args Args) error {
	d := ctx.Doc
	name := args.String("name")
	if args.Has("part") {
		if err := notInFrame(args); err != nil {
			return err
		}
		part := args.String("part")
		p, err := partArg(d, "part", part)
		if err != nil {
			return err
		}
		if _, ok := p.Anchors[name]; !ok {
			return unknownPartAnchor(p, part, name, "name")
		}
		if delete(p.Anchors, name); len(p.Anchors) == 0 {
			p.Anchors = nil // no anchors have one form
		}
		d.Parts[part] = p
		delete(d.Data, doc.DataOnPartAnchor(part, name))
		return nil
	}
	if _, ok := d.Anchors[name]; !ok {
		return unknownMarker(errs.UnknownAnchor, "anchor", name, doc.SortedKeys(d.Anchors), "name")
	}
	if args.Has("frame") {
		f, err := frameArg(d, "frame", args.String("frame"))
		if err != nil {
			return err
		}
		if _, ok := d.Frames[f].Anchors[name]; !ok {
			return errs.New(errs.UnknownAnchor, "frame %d has no position of its own for the anchor %q", f, name).
				WithHint("anchor list shows the frames that move an anchor").WithArg("frame")
		}
		dropAnchor(&d.Frames[f], name)
		return nil
	}
	delete(d.Anchors, name)
	delete(d.Data, doc.DataOn(doc.DataAnchor, name))
	for i := range d.Frames {
		dropAnchor(&d.Frames[i], name)
	}
	return nil
}

// dropAnchor removes fr's position for the anchor called name, with nil for no
// positions so that every state has one form.
func dropAnchor(fr *doc.Frame, name string) {
	delete(fr.Anchors, name)
	if len(fr.Anchors) == 0 {
		fr.Anchors = nil
	}
}

type anchorListOp struct{}

func (anchorListOp) Spec() Spec {
	return Spec{
		Name: "anchor list", Group: "markers",
		Summary:  "List the anchors with their positions, where frames move them, and those of parts",
		Examples: []string{"anchor list", "anchor list --json"},
	}
}

// AnchorListReport is the result of anchor list. Its JSON form is the
// --json output of `pxo anchor list` (docs/cli.md#parts-regions-anchors-done).
type AnchorListReport struct {
	Anchors []AnchorInfo  `json:"anchors"`         // sorted by name
	Parts   []PartAnchors `json:"parts,omitempty"` // the parts that have anchors, by name
}

// PartAnchors is the anchors of one part, from its top-left pixel.
type PartAnchors struct {
	Name    string       `json:"name"`
	Anchors []AnchorInfo `json:"anchors"`
}

// AnchorInfo is one anchor of an AnchorListReport.
type AnchorInfo struct {
	Name   string        `json:"name"`
	At     [2]int        `json:"at"`               // default position [x, y]
	Frames []FrameAnchor `json:"frames,omitempty"` // per-frame positions, by frame
}

// FrameAnchor is a frame's position for an anchor.
type FrameAnchor struct {
	Frame int    `json:"frame"`
	At    [2]int `json:"at"`
}

func (anchorListOp) Observe(d *doc.Doc, _ Args) (Report, error) {
	r := AnchorListReport{Anchors: []AnchorInfo{}}
	for _, name := range doc.SortedKeys(d.Anchors) {
		p := d.Anchors[name]
		a := AnchorInfo{Name: name, At: [2]int{p.X, p.Y}}
		for i, f := range d.Frames {
			if q, ok := f.Anchors[name]; ok {
				a.Frames = append(a.Frames, FrameAnchor{Frame: i, At: [2]int{q.X, q.Y}})
			}
		}
		r.Anchors = append(r.Anchors, a)
	}
	for _, part := range doc.SortedKeys(d.Parts) {
		as := d.Parts[part].Anchors
		if len(as) == 0 {
			continue
		}
		p := PartAnchors{Name: part}
		for _, name := range doc.SortedKeys(as) {
			p.Anchors = append(p.Anchors, AnchorInfo{Name: name, At: [2]int{as[name].X, as[name].Y}})
		}
		r.Parts = append(r.Parts, p)
	}
	return &r, nil
}

// Text is the human form: one line per anchor with its position, then the
// frames that move it.
//
//	cork    8,1
//	hand_r  20,18  frame 1: 21,17
//
// The anchors of parts follow as part/anchor.
func (r *AnchorListReport) Text() string {
	all := slices.Clone(r.Anchors)
	for _, p := range r.Parts {
		for _, a := range p.Anchors {
			all = append(all, AnchorInfo{Name: p.Name + "/" + a.Name, At: a.At})
		}
	}
	if len(all) == 0 {
		return "no anchors\n"
	}
	width := 0
	for _, a := range all {
		width = max(width, len(a.Name))
	}
	var b strings.Builder
	for _, a := range all {
		fmt.Fprintf(&b, "%-*s  %d,%d", width, a.Name, a.At[0], a.At[1])
		for _, f := range a.Frames {
			fmt.Fprintf(&b, "  frame %d: %d,%d", f.Frame, f.At[0], f.At[1])
		}
		b.WriteString("\n")
	}
	return b.String()
}
