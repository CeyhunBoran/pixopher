package ops

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/golden"
)

// TestNewGolden compares the documents new creates, with its creating
// step applied, with golden files. new has no undo, so this and
// TestNewCreate are its tests.
func TestNewGolden(t *testing.T) {
	for _, tt := range []struct{ name, line string }{
		{"new", "new hero.pxo --size 4x3"},
		{"new-bg", "new hero.pxo --size 4x3 --bg ink"},
		{"new-none-hex", "new hero.pxo --size 3x2 --palette none --bg #ff0000"},
		{"new-list", "new hero.pxo --size 3x2 --palette #1a1c2c=ink,#b13e53,#7a1f33 --bg red"},
		{"new-ramps", "new hero.pxo --size 1x1 --palette #29366f,#3b5dc9,#41a6f6,#f4f4f4 --ramps auto"},
		{"import", "import gem.png gem.pxo --ramps auto"},
		{"import-scale", "import gem4x.png gem.pxo --detect-scale"},
		{"import-scale-jpeg", "import gem4x.jpg gem.pxo --detect-scale --palette quantize:6"},
		{"import-quantize", "import ball.png ball.pxo --pixelate 24x24 --palette quantize:8 --ramps auto"},
		{"import-builtin", "import ball.png ball.pxo --pixelate 24x24 --palette default"},
		{"import-soft", "import soft.png gem.pxo"},
		{"import-frames", "import roll.gif roll.pxo --frames"},
		{"import-sheet", "import sheet.png roll.pxo --sheet 2x2"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c, err := call(t, tt.line)
			if err != nil {
				t.Fatal(err)
			}
			cr := c.Op.(Creator)
			d, _, err := cr.Create(c.Args)
			if err != nil {
				t.Fatal(err)
			}
			ctx := NewCtx(d, 0, 0)
			if err := cr.Apply(ctx, c.Args); err != nil {
				t.Fatal(err)
			}
			ctx.Finish()
			if err := d.Validate(); err != nil {
				t.Fatalf("result is not a valid document: %v", err)
			}
			after := serialize(t, d)
			out := fmt.Sprintf("$ %s\n--- document\n%s", c.Line, after)
			golden.Check(t, filepath.Join("testdata", "builtin", tt.name+".golden"), []byte(out))
			roundTrip(t, after)
		})
	}
}

// TestEveryOpHasGolden fails when a registered op has no golden test: a
// mutator needs a TestBuiltinGolden case whose last line runs it (which
// also checks its undo identity), an observer a golden case of its own.
// Creators (new) have no undo and are covered by TestNewGolden.
func TestEveryOpHasGolden(t *testing.T) {
	covered := map[string]string{
		"new":          "TestNewGolden",
		"import":       "TestNewGolden",
		"info":         "TestInfoGolden",
		"palette list": "TestPaletteListGolden",
		"diff":         "TestDiffGolden",
	}
	for _, tt := range builtinCases {
		c, err := call(t, tt.lines[len(tt.lines)-1])
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		covered[c.Op.Spec().Name] = "TestBuiltinGolden"
	}
	for _, tt := range observeCases {
		op, _ := lookupLine(t, tt.line)
		covered[op.Spec().Name] = "TestObserveGolden"
	}
	for _, op := range Default.All() {
		name := op.Spec().Name
		test, ok := covered[name]
		switch {
		case !ok:
			t.Errorf("op %q has no golden test", name)
		case op.Spec().Mutates && test != "TestBuiltinGolden" && !isCreator(op):
			t.Errorf("mutating op %q needs a TestBuiltinGolden case for its undo identity", name)
		}
	}
}

func isCreator(op Op) bool { _, ok := op.(Creator); return ok }

// TestDrawOpsTakeSymmetry fails when a draw op neither takes symmetry (its
// spec has Sym, so it gets --no-sym and Run mirrors it) nor is exempt
// here with a reason.
func TestDrawOpsTakeSymmetry(t *testing.T) {
	exempt := map[string]string{
		"replace": "recolors by color across the cel; there is no geometry to mirror",
	}
	for _, op := range Default.All() {
		s := op.Spec()
		_, flag := s.Arg(NoSymArg.Name)
		if flag != s.Sym {
			t.Errorf("op %q: Sym is %t but --no-sym is there: %t", s.Name, s.Sym, flag)
		}
		if s.Group != "draw" {
			if s.Sym {
				t.Errorf("op %q takes symmetry but is not a draw op", s.Name)
			}
			continue
		}
		if _, ok := exempt[s.Name]; ok == s.Sym {
			t.Errorf("draw op %q: Sym is %t, exempt is %t", s.Name, s.Sym, ok)
		}
	}
}
