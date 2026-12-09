package ops

import (
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

// runLines runs each line on ctx.
func runLines(t *testing.T, ctx *Ctx, lines ...string) {
	t.Helper()
	for _, l := range lines {
		c, err := call(t, l)
		if err != nil {
			t.Fatalf("%s: %v", l, err)
		}
		if err := Run(ctx, c); err != nil {
			t.Fatalf("%s: %v", l, err)
		}
	}
}

func names(d *doc.Doc) string {
	s := ""
	for i, l := range d.Layers {
		if i > 0 {
			s += ","
		}
		s += l.Name
	}
	return s
}

// TestTargetIsActiveLayer: Target follows the active layer, and the
// document's active layer follows its layer through renames and reorders.
func TestTargetIsActiveLayer(t *testing.T) {
	d := fixture(t, "stacked") // body, shine, glow; shine is active
	if l, f := Target(d); l != 1 || f != 0 {
		t.Fatalf("Target = %d,%d, want 1,0", l, f)
	}
	l0, f0 := Target(d)
	ctx := NewCtx(d, l0, f0)
	runLines(t, ctx, "layer rename shine glint")
	if l, _ := Target(d); l != 1 || d.Meta.ActiveLayer != "glint" {
		t.Fatalf("after rename: layer %d, stored %q", l, d.Meta.ActiveLayer)
	}
	runLines(t, ctx, "layer mv glint 0")
	if l, _ := Target(d); l != 0 || d.Meta.ActiveLayer != "" {
		t.Fatalf("active layer on the bottom must be stored as the default: layer %d, stored %q", l, d.Meta.ActiveLayer)
	}
	runLines(t, ctx, "layer mv body 0")
	if l, _ := Target(d); l != 1 || names(d) != "body,glint,glow" {
		t.Fatalf("after moving body to the bottom: active %d in %s", l, names(d))
	}
}

// TestLayerOpsMoveTheTarget: a script's target layer (ctx.Layer, set by
// layer use or @set) follows its layer when other layers are added,
// removed or moved below it, so the next drawing call lands on it.
func TestLayerOpsMoveTheTarget(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  string // name of the layer ctx.Layer must point at afterwards
		order string
	}{
		{"add below the target", []string{"layer use shine", "layer add x --below body"}, "shine", "x,body,shine,glow"},
		{"add above the target", []string{"layer use shine", "layer add x --above shine"}, "shine", "body,shine,x,glow"},
		{"rm a layer below", []string{"layer use glow", "layer rm body"}, "glow", "shine,glow"},
		{"rm the target falls to the one below", []string{"layer use shine", "layer rm shine"}, "body", "body,glow"},
		{"rm the bottom target falls to the new bottom", []string{"layer use body", "layer rm body"}, "shine", "shine,glow"},
		{"mv the target", []string{"layer use body", "layer mv body 2"}, "body", "shine,glow,body"},
		{"mv another layer past the target", []string{"layer use shine", "layer mv body 2"}, "shine", "shine,glow,body"},
		{"dup keeps the target on the original", []string{"layer use shine", "layer dup body"}, "shine", "body,body_copy,shine,glow"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := fixture(t, "stacked")
			d.Layers[2].Locked = false
			ctx := NewCtx(d, 0, 0)
			runLines(t, ctx, tt.lines...)
			if got := names(d); got != tt.order {
				t.Fatalf("layers are %s, want %s", got, tt.order)
			}
			if got := d.Layers[ctx.Layer].Name; got != tt.want {
				t.Fatalf("target is %q, want %q", got, tt.want)
			}
			if got := d.Layers[d.ActiveLayer()].Name; got != tt.want {
				t.Fatalf("active layer is %q, want %q", got, tt.want)
			}
			if err := d.Validate(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestSetTargetFollowsRestack: a target chosen with @set, which differs
// from the active layer, also follows its layer.
func TestSetTargetFollowsRestack(t *testing.T) {
	d := fixture(t, "stacked") // shine is active
	ctx := NewCtx(d, 2, 0)     // as after `@set layer=glow`
	d.Layers[2].Locked = false
	runLines(t, ctx, "layer rm body")
	if got := d.Layers[ctx.Layer].Name; got != "glow" {
		t.Fatalf("target is %q, want glow", got)
	}
	if got := d.Layers[d.ActiveLayer()].Name; got != "shine" {
		t.Fatalf("active layer is %q, want shine", got)
	}
}

// TestLayerMovesPixels: pixels stay with their layer through reorders,
// copies and removals.
func TestLayerMovesPixels(t *testing.T) {
	d := fixture(t, "stacked")
	d.Layers[2].Locked = false
	shine := append([]doc.Index(nil), d.Pixels(1, 0)...)
	glow := append([]doc.Index(nil), d.Pixels(2, 0)...)
	ctx := NewCtx(d, 0, 0)
	runLines(t, ctx, "layer mv shine 2", "layer dup shine", "layer rm body")
	// Now: glow, shine, shine_copy.
	if got := names(d); got != "glow,shine,shine_copy" {
		t.Fatalf("layers are %s", got)
	}
	for i, want := range [][]doc.Index{glow, shine, shine} {
		got := d.Pixels(i, 0)
		for p := range want {
			if got[p] != want[p] {
				t.Fatalf("layer %d (%s) differs at pixel %d", i, d.Layers[i].Name, p)
			}
		}
	}
	d.PruneEmptyCels()
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
}

// TestLayerPropertyOpsAreNoOpsWhenSet: setting a property to the value it
// has changes nothing, so no history entry is written (D32).
func TestLayerPropertyOpsAreNoOpsWhenSet(t *testing.T) {
	d := fixture(t, "stacked")
	ctx := NewCtx(d, 0, 0)
	runLines(t, ctx, "layer show shine", "layer unlock shine", "layer opacity shine 255", "layer blend shine normal", "layer use shine", "layer mv body 0", "layer rename body body")
	if ch := ctx.Finish(); !ch.Empty() {
		t.Fatalf("change is not empty: %d pixels, meta %t", len(ch.Pixels), ch.Meta != nil)
	}
}
