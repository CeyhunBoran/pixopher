package ops

import (
	"reflect"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	_ "github.com/CeyhunBoran/pixopher/internal/golden" // registers -update
)

type fakeOp struct {
	spec  Spec
	apply func(*Ctx, Args) error
}

func (f fakeOp) Spec() Spec { return f.spec }
func (f fakeOp) Apply(c *Ctx, a Args) error {
	if f.apply == nil {
		return nil
	}
	return f.apply(c, a)
}

type fakeObserver struct{ spec Spec }

func (f fakeObserver) Spec() Spec                           { return f.spec }
func (fakeObserver) Observe(*doc.Doc, Args) (Report, error) { return nil, nil }

type bothOp struct{ fakeOp }

func (bothOp) Observe(*doc.Doc, Args) (Report, error) { return nil, nil }

type specOnly struct{ spec Spec }

func (o specOnly) Spec() Spec { return o.spec }

func spec(name, group string, args ...ArgSpec) Spec {
	return Spec{Name: name, Group: group, Summary: "test op", Args: args, Mutates: true}
}

func TestRegistry(t *testing.T) {
	r := NewRegistry()
	r.Register(fakeOp{spec: spec("rect", "draw")})
	r.Register(fakeOp{spec: spec("info", "doc")})
	r.Register(fakeOp{spec: spec("line", "draw")})
	if _, ok := r.Lookup("line"); !ok {
		t.Fatal("lookup line failed")
	}
	if _, ok := r.Lookup("nope"); ok {
		t.Fatal("lookup nope succeeded")
	}
	var names []string
	for _, op := range r.All() {
		names = append(names, op.Spec().Name)
	}
	if got := strings.Join(names, " "); got != "info line rect" {
		t.Fatalf("All() = %s", got)
	}
}

func TestRegisterRejects(t *testing.T) {
	pos := func(name string, req bool) ArgSpec { return ArgSpec{Name: name, Kind: KindPoint, Required: req} }
	for name, s := range map[string]Spec{
		"no summary":         {Name: "x", Group: "g"},
		"unnamed arg":        spec("x", "g", ArgSpec{Kind: KindInt}),
		"duplicate arg":      spec("x", "g", pos("a", true), pos("a", true)),
		"enum without vals":  spec("x", "g", ArgSpec{Name: "e", Kind: KindEnum, Flag: true}),
		"required flag":      spec("x", "g", ArgSpec{Name: "f", Kind: KindInt, Flag: true, Required: true}),
		"short positional":   spec("x", "g", ArgSpec{Name: "p", Kind: KindInt, Short: "p"}),
		"required after opt": spec("x", "g", pos("a", false), pos("b", true)),
		"two groups": spec("x", "g", ArgSpec{Name: "a", Kind: KindPoint, Required: true, Repeat: true}, pos("b", true),
			ArgSpec{Name: "c", Kind: KindPoint, Required: true, Repeat: true}),
		"optional tail": spec("x", "g", ArgSpec{Name: "a", Kind: KindPoint, Repeat: true}, pos("b", false)),
		"rect tail": spec("x", "g", ArgSpec{Name: "a", Kind: KindPoint, Required: true, Repeat: true},
			ArgSpec{Name: "b", Kind: KindRect, Required: true}),
		"min fixed": spec("x", "g", ArgSpec{Name: "a", Kind: KindPoint, Required: true, Min: 2}),
		"min group": spec("x", "g", ArgSpec{Name: "a", Kind: KindPoint, Required: true, Repeat: true, Min: 2},
			ArgSpec{Name: "b", Kind: KindPoint, Required: true, Repeat: true}),
		"min optional": spec("x", "g", ArgSpec{Name: "a", Kind: KindPoint, Repeat: true, Min: 2}),
		"mixed group": spec("x", "g", ArgSpec{Name: "a", Kind: KindPoint, Required: true, Repeat: true},
			ArgSpec{Name: "b", Kind: KindPoint, Repeat: true}),
		"group default": spec("x", "g", ArgSpec{Name: "a", Kind: KindPoint, Repeat: true, Default: "0,0"},
			ArgSpec{Name: "b", Kind: KindPoint, Repeat: true}),
		"creates without file": {Name: "x", Group: "g", Summary: "s", Mutates: true, Creates: true,
			Args: []ArgSpec{pos("at", true)}},
		"creates read-only": {Name: "x", Group: "g", Summary: "s", Creates: true,
			Args: []ArgSpec{{Name: "file", Kind: KindString, Required: true}}},
		"unknown kind":     spec("x", "g", ArgSpec{Name: "a", Kind: ArgKind(99)}),
		"bool positional":  spec("x", "g", ArgSpec{Name: "b", Kind: KindBool}),
		"long short":       spec("x", "g", ArgSpec{Name: "f", Kind: KindInt, Flag: true, Short: "ff"}),
		"digit short":      spec("x", "g", ArgSpec{Name: "f", Kind: KindInt, Flag: true, Short: "1"}),
		"required default": spec("x", "g", ArgSpec{Name: "a", Kind: KindInt, Required: true, Default: "1"}),
		"bad default":      spec("x", "g", ArgSpec{Name: "f", Kind: KindInt, Flag: true, Default: "one"}),
		"bad enum default": spec("x", "g", ArgSpec{Name: "e", Kind: KindEnum, Flag: true, Enum: []string{"a"}, Default: "b"}),
		"two-token flag":   spec("x", "g", ArgSpec{Name: "r", Kind: KindRect, Flag: true, Default: "0,0 1,1"}),
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("Register did not panic")
				}
			}()
			NewRegistry().Register(fakeOp{spec: s})
		})
	}
	obs := func(mutates bool) Spec { s := spec("x", "g"); s.Mutates = mutates; return s }
	creates := Spec{Name: "x", Group: "g", Summary: "s", Mutates: true, Creates: true,
		Args: []ArgSpec{{Name: "file", Kind: KindString, Required: true}}}
	for name, op := range map[string]Op{
		"read-only mutator":   fakeOp{spec: obs(false)},
		"mutating observer":   fakeObserver{spec: obs(true)},
		"mutator and observe": bothOp{fakeOp{spec: obs(true)}},
		"creator not Creator": fakeOp{spec: creates},
		"spec only":           specOnly{spec("x", "g")},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("Register did not panic")
				}
			}()
			NewRegistry().Register(op)
		})
	}
	t.Run("observer", func(*testing.T) { NewRegistry().Register(fakeObserver{spec: obs(false)}) })
	t.Run("duplicate op", func(t *testing.T) {
		r := NewRegistry()
		r.Register(fakeOp{spec: spec("x", "g")})
		defer func() {
			if recover() == nil {
				t.Fatal("Register did not panic")
			}
		}()
		r.Register(fakeOp{spec: spec("x", "g")})
	})
}

func TestArgKindString(t *testing.T) {
	if KindPoint.String() != "point" || KindGrid.String() != "grid" || ArgKind(-1).String() != "unknown" {
		t.Fatal("kind names")
	}
}

func TestArgs(t *testing.T) {
	a := Args{"s": "ink", "n": 3, "b": true, "p": doc.Point{X: 1, Y: 2}, "r": doc.Rect{X: 1, Y: 2, W: 3, H: 4}, "z": Size{W: 8, H: 8}}
	if a.String("s") != "ink" || a.Int("n") != 3 || !a.Bool("b") || a.Point("p") != (doc.Point{X: 1, Y: 2}) ||
		a.Rect("r") != (doc.Rect{X: 1, Y: 2, W: 3, H: 4}) || a.Size("z") != (Size{W: 8, H: 8}) {
		t.Fatal("getters")
	}
	if a.Has("missing") || a.Int("s") != 0 || a.String("missing") != "" {
		t.Fatal("missing or mistyped args should give zero values")
	}
}

func newDoc(t *testing.T) *doc.Doc {
	t.Helper()
	d, err := doc.New(4, 4)
	if err != nil {
		t.Fatal(err)
	}
	d.Palette.Entries = append(d.Palette.Entries,
		doc.Entry{Key: "o", Name: "ink", Color: doc.RGBA{A: 255}},
		doc.Entry{Key: "w", Name: "white", Color: doc.RGBA{R: 255, G: 255, B: 255, A: 255}})
	return d
}

func TestCtxRecords(t *testing.T) {
	d := newDoc(t)
	c := NewCtx(d, 0, 0)
	if c.Set(4, 0, 1) || c.Set(-1, 0, 1) {
		t.Fatal("off-canvas Set should be clipped")
	}
	c.Set(3, 2, 1)
	c.Set(0, 1, 1)
	c.Set(0, 1, 2) // overwritten in the same step: one delta, first before, last after
	c.Set(2, 0, 1)
	c.Set(2, 0, 0) // back to where it started: no delta
	c.Set(1, 1, 0) // already transparent: no delta
	if c.Pixel(0, 1) != 2 || c.Pixel(9, 9) != doc.Transparent {
		t.Fatal("Pixel")
	}
	ch := c.Finish()
	want := []doc.PixelDelta{
		{X: 0, Y: 1, Before: 0, After: 2},
		{X: 3, Y: 2, Before: 0, After: 1},
	}
	if !reflect.DeepEqual(ch.Pixels, want) {
		t.Fatalf("pixels = %+v, want %+v", ch.Pixels, want)
	}
	if ch.BBox != (doc.Rect{X: 0, Y: 1, W: 4, H: 2}) {
		t.Fatalf("bbox = %+v", ch.BBox)
	}
	if ch.Meta != nil || ch.Empty() {
		t.Fatal("pixel-only change has meta or is empty")
	}
}

func TestCtxDetectsMeta(t *testing.T) {
	d := newDoc(t)
	c := NewCtx(d, 0, 0)
	if !c.Finish().Empty() {
		t.Fatal("untouched step is not empty")
	}
	d.Palette.Entries[1].Name = "outline"
	ch := c.Finish()
	if ch.Meta == nil || ch.Meta.Before.Palette.Entries[1].Name != "ink" || ch.Meta.After.Palette.Entries[1].Name != "outline" {
		t.Fatal("meta change not detected")
	}
}

// TestRevertReapply: apply then revert is identity, and reapply after revert
// gives the applied document again.
func TestRevertReapply(t *testing.T) {
	d := newDoc(t)
	orig := d.Clone()
	c := NewCtx(d, 0, 0)
	d.Palette.Entries = append(d.Palette.Entries, doc.Entry{Key: "a", Name: "auto_ff0000", Color: doc.RGBA{R: 255, A: 255}})
	for x := range 4 {
		c.Set(x, x, 3)
	}
	c.Set(0, 3, 1)
	ch := c.Finish()
	applied := d.Clone()

	Revert(d, ch)
	d.PruneEmptyCels()
	if !reflect.DeepEqual(d, orig) {
		t.Fatal("revert is not identity")
	}
	Reapply(d, ch)
	if !reflect.DeepEqual(d, applied) {
		t.Fatal("reapply does not restore the change")
	}
}

func TestNetPixels(t *testing.T) {
	a := Change{Pixels: []doc.PixelDelta{{X: 1, Before: 0, After: 1}, {X: 0, Before: 0, After: 1}}}
	b := Change{Pixels: []doc.PixelDelta{{X: 1, Before: 1, After: 0}, {X: 2, Before: 0, After: 2}}}
	got := NetPixels([]Change{a, b})
	want := []doc.PixelDelta{{X: 0, Before: 0, After: 1}, {X: 2, Before: 0, After: 2}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("NetPixels = %+v, want %+v", got, want)
	}
	if BBox(nil) != (doc.Rect{}) {
		t.Fatal("empty bbox")
	}
}

// TestNetPixelsPalette: a pixel that keeps its index is still a change when
// a meta delta makes that index name another entry by the end, even
// when the palette changed in an earlier change than the pixel's.
func TestNetPixelsPalette(t *testing.T) {
	ent := func(keys ...string) []doc.Entry {
		es := []doc.Entry{{Key: ".", Name: "transparent"}}
		for _, k := range keys {
			es = append(es, doc.Entry{Key: k, Name: k, Color: doc.RGBA{A: 0xff}})
		}
		return es
	}
	meta := func(before, after []doc.Entry) *doc.MetaDelta {
		b, a := &doc.Doc{}, &doc.Doc{}
		b.Palette.Entries, a.Palette.Entries = before, after
		return &doc.MetaDelta{Before: b, After: a}
	}
	// a removes entry g (index 1); h slides into index 1. Pixel 0 moved from
	// g to h, pixel 1 stays transparent, pixel 2 is renumbered from h (2) to
	// h (1). b then writes pixel 3, which was h (1) after a, with h again.
	a := Change{Meta: meta(ent("g", "h"), ent("h")), Pixels: []doc.PixelDelta{
		{X: 0, Before: 1, After: 1}, {X: 1, Before: 0, After: 0}, {X: 2, Before: 2, After: 1},
	}}
	b := Change{Pixels: []doc.PixelDelta{{X: 3, Before: 1, After: 1}}}
	got := NetPixels([]Change{a, b})
	want := []doc.PixelDelta{{X: 0, Before: 1, After: 1}, {X: 2, Before: 2, After: 1}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("NetPixels = %+v, want %+v", got, want)
	}
	// Without the meta delta, indices alone decide.
	a.Meta = nil
	if got := NetPixels([]Change{a, b}); len(got) != 1 || got[0].X != 2 {
		t.Fatalf("no meta: NetPixels = %+v", got)
	}
}

// TestVisible: a pixel counts when its color is another one, whatever happened
// to its index, and also when only its entry got the color.
func TestVisible(t *testing.T) {
	ent := func(cs ...uint8) []doc.Entry {
		es := []doc.Entry{{Key: ".", Name: "transparent"}}
		for i, c := range cs {
			es = append(es, doc.Entry{Key: string(rune('a' + i)), Color: doc.RGBA{R: c, A: 255}})
		}
		return es
	}
	d, _ := doc.New(4, 2)
	d.Palette.Entries = ent(20, 30, 10)
	for x, v := range []doc.Index{1, 1, 2, 3} {
		d.SetPixel(0, 0, x, 1, v)
	}
	before := d.Header()
	before.Palette.Entries = ent(10, 20, 31)
	meta := &doc.MetaDelta{Before: before, After: d.Header()}
	// 0 moved with its color, 1 had 10 before, 2 is the recolored entry and not
	// written, 3 was transparent.
	chs := []Change{{Meta: meta, Pixels: []doc.PixelDelta{{X: 0, Y: 1, Before: 2, After: 1}, {X: 1, Y: 1, Before: 1, After: 1}}},
		{Pixels: []doc.PixelDelta{{X: 3, Y: 1, Before: 0, After: 3}}}}
	if n, box := Visible(chs, d); n != 3 || box != (doc.Rect{X: 1, Y: 1, W: 3, H: 1}) {
		t.Fatalf("Visible = %d, %v", n, box)
	}
	if n, box := Visible(nil, d); n != 0 || box != (doc.Rect{}) {
		t.Fatalf("no change: %d, %v", n, box)
	}
}
