package ops

import (
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// Ref is a reference to an anchor or a region in a point, rect, area or
// half point argument (docs/cli.md#coordinates-and-geometry): `@eye`,
// `@eye+1,-2`, `@eye-1,0`, `%head`, `%head.center`, `%head.tl+1,0`, and for rect and
// area positionals a point reference followed by a size (`@eye 2,2`).
// Parsing needs no document, so a Ref is what Parse puts in Args; Resolve
// replaces it with its value just before the op runs, and Format writes it
// back as written, so logged lines keep the names (D85).
type Ref struct {
	Anchor bool      // @name; otherwise %name
	Name   string    // anchor or region name
	Point  string    // a region's named point (center, tl, ...), "" for the whole region
	Off    doc.Point // +dx,dy, added after the point is found
	Size   Size      // the size of `@eye 2,2`; zero when there is none
}

// regionPoints are the named points of a region, in the order hints list
// them.
var regionPoints = []string{"center", "tl", "tr", "bl", "br", "top", "bottom", "left", "right"}

// String returns the reference's canonical text, which Parse reads back as
// the same Ref: a zero offset is left out.
func (r Ref) String() string {
	var b strings.Builder
	if r.Anchor {
		b.WriteByte('@')
	} else {
		b.WriteByte('%')
	}
	b.WriteString(r.Name)
	if r.Point != "" {
		b.WriteString("." + r.Point)
	}
	if r.Off != (doc.Point{}) {
		// The offset's sign stands for the +: @eye-1,0, never @eye+-1,0.
		if r.Off.X >= 0 {
			b.WriteByte('+')
		}
		b.WriteString(strconv.Itoa(r.Off.X) + "," + strconv.Itoa(r.Off.Y))
	}
	if r.Size.W > 0 {
		b.WriteString(" " + strconv.Itoa(r.Size.W) + "," + strconv.Itoa(r.Size.H))
	}
	return b.String()
}

// isPoint reports whether r names a point (an anchor or a region's named
// point) rather than a whole region.
func (r Ref) isPoint() bool { return r.Anchor || r.Point != "" }

// isRef reports whether t starts like a reference.
func isRef(t string) bool { return t != "" && (t[0] == '@' || t[0] == '%') }

// parseRef parses a reference for a, a point, rect, area or half point
// argument, from the start of tokens, and returns how many tokens it used.
// A rect or area positional takes `<point ref> w,h` as two tokens.
func parseRef(a ArgSpec, tokens []string) (Ref, int, error) {
	t := tokens[0]
	r, ok := refText(t)
	if !ok {
		return Ref{}, 0, errs.New(errs.Usage, "bad reference %q for %s", t, a.Name).
			WithHint("references are @anchor, @anchor+dx,dy, %%region, or %%region.<point> with an optional +dx,dy; points are %s",
				strings.Join(regionPoints, ", ")).WithArg(a.Name)
	}
	switch a.Kind {
	case KindPoint, KindHalfPoint:
		if !r.isPoint() {
			return Ref{}, 0, errs.New(errs.Usage, "%s is a region, and %s needs a point", t, a.Name).
				WithHint("name one of its points, such as %s.center or %s.tl", t, t).WithArg(a.Name)
		}
		return r, 1, nil
	case KindMask:
		if r.isPoint() || r.Off != (doc.Point{}) {
			return Ref{}, 0, errs.New(errs.Usage, "%s is a point, and %s needs a whole region or a layer", t, a.Name).
				WithHint("use %%%s, or a layer name", r.Name).WithArg(a.Name)
		}
		return r, 1, nil
	case KindRect, KindArea:
		if !r.isPoint() {
			return r, 1, nil
		}
		if !a.Flag && len(tokens) > 1 {
			if s, ok := parseSize(tokens[1]); ok {
				r.Size = s
				return r, 2, nil
			}
		}
		if a.Kind == KindArea {
			return r, 1, nil
		}
		form := "a %region"
		if !a.Flag {
			form += ", or a point reference and a size (" + t + " 4,4)"
		}
		return Ref{}, 0, errs.New(errs.Usage, "%s is a point, and %s needs a rect", t, a.Name).
			WithHint("use %s", form).WithArg(a.Name)
	}
	return Ref{}, 0, badValue(a, t)
}

// refText parses one reference token. The offset is `+dx,dy`, or `-dx,dy`
// for a negative dx.
func refText(t string) (Ref, bool) {
	r := Ref{Anchor: t[0] == '@'}
	body, off, hasOff := t[1:], "", false
	if i := strings.IndexAny(body, "+-"); i >= 0 {
		body, off, hasOff = body[:i], strings.TrimPrefix(body[i:], "+"), true
	}
	name, point, hasPoint := strings.Cut(body, ".")
	if !doc.ValidName(name) || r.Anchor && hasPoint {
		return Ref{}, false
	}
	r.Name = name
	if hasPoint {
		if !slices.Contains(regionPoints, point) {
			return Ref{}, false
		}
		r.Point = point
	}
	if hasOff {
		n, ok := ints(off, 2)
		// A whole region takes no offset: it would move a rect, which reads
		// as a different region.
		if !ok || !r.isPoint() {
			return Ref{}, false
		}
		r.Off = doc.Point{X: n[0], Y: n[1]}
	}
	return r, true
}

// Resolve returns args with every reference replaced by its value on d,
// reading anchors as frame overrides them. It returns args itself when it
// holds no reference, and a new Args otherwise, so the caller's Args keep
// their references for Format. A name that d doesn't have is
// unknown_anchor or unknown_region, naming the argument.
func Resolve(d *doc.Doc, frame int, spec Spec, args Args) (Args, error) {
	var out Args
	for _, a := range spec.Args {
		v, ok := args[a.Name]
		if !ok {
			continue
		}
		var (
			nv  any
			err error
		)
		switch v := v.(type) {
		case Ref:
			nv, err = resolveRef(d, frame, a, v)
		case []any:
			nv, err = resolveList(d, frame, a, v)
		default:
			continue
		}
		if err != nil {
			return nil, err
		}
		if out == nil {
			out = maps.Clone(args)
		}
		out[a.Name] = nv
	}
	if out == nil {
		return args, nil
	}
	return out, nil
}

// resolveList resolves a repeated argument that holds references (stored
// as []any by Parse) into a slice of the kind's element type.
func resolveList(d *doc.Doc, frame int, a ArgSpec, list []any) (any, error) {
	var out any
	for _, v := range list {
		if r, ok := v.(Ref); ok {
			var err error
			if v, err = resolveRef(d, frame, a, r); err != nil {
				return nil, err
			}
		}
		out = appendValue(a.Kind, out, v)
	}
	return out, nil
}

// resolveRef returns the value of r for argument a: a doc.Point, a
// HalfPoint or a doc.Rect, as a.Kind needs.
func resolveRef(d *doc.Doc, frame int, a ArgSpec, r Ref) (any, error) {
	var (
		p      doc.Point
		region doc.Rect
	)
	if r.Anchor {
		var ok bool
		if p, ok = d.Frames[frame].Anchors[r.Name]; !ok {
			if p, ok = d.Anchors[r.Name]; !ok {
				return nil, unknownMarker(errs.UnknownAnchor, "anchor", r.Name, doc.SortedKeys(d.Anchors), a.Name)
			}
		}
	} else {
		var ok bool
		if region, ok = d.Regions[r.Name]; !ok {
			return nil, unknownMarker(errs.UnknownRegion, "region", r.Name, doc.SortedKeys(d.Regions), a.Name)
		}
		if r.Point == "" {
			return region, nil
		}
		p = regionPoint(region, r.Point)
	}
	p = doc.Point{X: p.X + r.Off.X, Y: p.Y + r.Off.Y}
	if abs(p.X) > MaxCoord || abs(p.Y) > MaxCoord {
		return nil, errs.New(errs.Usage, "%s is at %d,%d, beyond ±%d", r, p.X, p.Y, MaxCoord).WithArg(a.Name)
	}
	switch a.Kind {
	case KindHalfPoint:
		// The pixel's center; a region's middle is its exact middle (D85).
		h := HalfPoint{X2: 2*p.X + 1, Y2: 2*p.Y + 1}
		switch r.Point {
		case "center":
			h.X2, h.Y2 = 2*(region.X+r.Off.X)+region.W, 2*(region.Y+r.Off.Y)+region.H
		case "top", "bottom":
			h.X2 = 2*(region.X+r.Off.X) + region.W
		case "left", "right":
			h.Y2 = 2*(region.Y+r.Off.Y) + region.H
		}
		return h, nil
	case KindRect, KindArea:
		s := r.Size
		if s.W == 0 {
			s = Size{W: 1, H: 1}
		}
		return doc.Rect{X: p.X, Y: p.Y, W: s.W, H: s.H}, nil
	}
	return p, nil
}

// regionPoint returns the named point of r. Points are pixels inside r:
// the right and bottom ones are on its last column and row, and its middle
// is the pixel right of or below the middle on an even side, as stamp
// --align c puts it (D84).
func regionPoint(r doc.Rect, name string) doc.Point {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	x1, y1 := r.X+r.W-1, r.Y+r.H-1
	switch name {
	case "tl":
		return doc.Point{X: r.X, Y: r.Y}
	case "tr":
		return doc.Point{X: x1, Y: r.Y}
	case "bl":
		return doc.Point{X: r.X, Y: y1}
	case "br":
		return doc.Point{X: x1, Y: y1}
	case "top":
		return doc.Point{X: cx, Y: r.Y}
	case "bottom":
		return doc.Point{X: cx, Y: y1}
	case "left":
		return doc.Point{X: r.X, Y: cy}
	case "right":
		return doc.Point{X: x1, Y: cy}
	}
	return doc.Point{X: cx, Y: cy}
}

// unknownMarker is the error for an anchor or region that the document
// doesn't have, with a "did you mean" hint when a name is close.
func unknownMarker(code errs.Code, what, name string, names []string, arg string) error {
	e := errs.New(code, "no %s %q", what, name).WithArg(arg)
	switch best := color.Closest(name, names); {
	case best != "":
		e = e.WithHint("did you mean %q?", best)
	case len(names) == 0:
		e = e.WithHint("this document has no %ss; add one with %s set", what, what)
	default:
		e = e.WithHint("%ss: %s", what, strings.Join(names, ", "))
	}
	return e
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// anyList returns list, a slice of some element type (or nil), as []any.
func anyList(list any) []any {
	if l, ok := list.([]any); ok {
		return l
	}
	if list == nil {
		return nil
	}
	v := reflect.ValueOf(list)
	out := make([]any, v.Len())
	for i := range out {
		out[i] = v.Index(i).Interface()
	}
	return out
}
