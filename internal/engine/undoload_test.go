package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// lines is one step of built-in ops.
func lines(t *testing.T, ls ...string) Step {
	t.Helper()
	var s Step
	for _, l := range ls {
		s.Calls = append(s.Calls, builtinCall(t, l))
	}
	return s
}

func load(t *testing.T, path string) *doc.Doc {
	t.Helper()
	d, err := Direct{}.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// colorsOf is every pixel of d's cels with its color, to compare how two
// documents look whatever their palettes are.
func colorsOf(d *doc.Doc) map[string]doc.RGBA {
	out := map[string]doc.RGBA{}
	for l := range d.Layers {
		for f := range d.Frames {
			for y := range d.H {
				for x := range d.W {
					if v := d.Pixel(l, f, x, y); v != doc.Transparent {
						out[fmt.Sprint(l, f, x, y)] = d.Palette.Entries[v].Color
					}
				}
			}
		}
	}
	return out
}

// The loads take a ramp of the potion away, so they change the header beyond
// the palette too.
var undoLoads = []string{
	"palette load #000000,#38b764=leaf,#ff0000",
	"palette load #000000,#ffffff --remap",
	"palette load default --remap",
}

// TestUndoLoadKeepsLaterWork: what others did after a palette load that has
// nothing to do with it stays when the load is undone, and redoing the load
// gives the drawn document back byte for byte.
func TestUndoLoadKeepsLaterWork(t *testing.T) {
	for _, line := range undoLoads {
		t.Run(line, func(t *testing.T) {
			path := potionFile(t)
			orig := load(t, path)
			apply(t, path, "a", lines(t, line))
			loaded := load(t, path)
			if len(loaded.Ramps) == len(orig.Ramps) && !strings.Contains(line, "default") {
				t.Fatal("the load took no ramp away")
			}
			apply(t, path, "b", lines(t, "tag add blink 0-0", "region set lip 6,0 4,1", "layer opacity shine 128", "lint config set max_colors 40"))
			apply(t, path, "b", lines(t, "palette add 9 #123456 dusk9", "px 0,0 dusk9", "ramp add odd dusk9", "part add dot 9", "variant add odd --set dusk9=#654321"))
			drawn := read(t, path)

			res := undo(t, path, "a", history.Request{})
			got := load(t, path)
			want := colorsOf(orig)
			want["0 0 0 0"] = doc.RGBA{R: 0x12, G: 0x34, B: 0x56, A: 255}
			if fmt.Sprint(colorsOf(got)) != fmt.Sprint(want) {
				t.Error("the undo changed how b's or the old pixels look")
			}
			// default has every color of the potion, so nothing looks different.
			if strings.Contains(line, "#ffffff") == (res.Changed == 0) {
				t.Errorf("the undo reports %d changed pixels", res.Changed)
			}
			for name, r := range orig.Ramps {
				if g, ok := got.Ramps[name]; !ok || len(g.Steps) != len(r.Steps) {
					t.Errorf("ramp %s is not back", name)
				}
			}
			for i, e := range orig.Palette.Entries {
				if got.Palette.Entries[i] != e {
					t.Errorf("entry %d is %v, want %v", i, got.Palette.Entries[i], e)
				}
			}
			_, tag := got.Regions["lip"]
			if !tag || got.Layers[1].Opacity != 128 || got.Lint.MaxColors != 40 || len(got.Tags) != len(orig.Tags)+1 ||
				len(got.Ramps["odd"].Steps) != 1 || got.Palette.Entries[got.Parts["dot"].Pix[0]].Name != "dusk9" || len(got.Variants["odd"].Entries) != 1 {
				t.Error("the undo took b's work along")
			}

			undo(t, path, "a", history.Request{Redo: true})
			sameDoc(t, read(t, path), drawn)

			// The other way round: b's work first, then the load.
			undo(t, path, "b", history.Request{N: 2})
			undo(t, path, "a", history.Request{})
			d := load(t, path)
			d.Rev = orig.Rev
			if !bytes.Equal(serialize(t, d), serialize(t, orig)) {
				t.Errorf("undoing everything gives\n%s", serialize(t, d))
			}
		})
	}
}

// TestUndoLoadConflicts: what the load changed and someone changed since is a
// conflict that names it and its transaction alone, and a refused undo writes
// nothing.
func TestUndoLoadConflicts(t *testing.T) {
	const line = "palette load #000000,#38b764=leaf,#ff0000"
	for _, tc := range []struct {
		name, by string
		want     string // in the message
		forced   string // the error with --force, or "" when it goes through
	}{
		{"an entry the load renamed", "palette set leaf #00ff00", "later changes to palette entry g", ""},
		{"an entry the load added", "palette rename name:red blood", "palette entry", ""},
		{"a pixel in a color of the load", "px 0,0 name:red", "would remove palette entry", "would remove palette entry"},
		{"a ramp of the same name", "ramp add liquid ink leaf", "later changes to ramp liquid", ""},
		{"a ramp over a color of the load", "ramp add hot ink name:red", "would remove palette entry", "would remove palette entry"},
		{"a permission for a color of the load", "lint config set allow_alpha name:red", "would remove palette entry", "would remove palette entry"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := potionFile(t)
			apply(t, path, "a", lines(t, line))
			apply(t, path, "c", lines(t, "tag add blink 0-0")) // never to blame
			apply(t, path, "b", lines(t, tc.by))
			before := read(t, path)
			e := undoErr(t, path, "a", history.Request{}, errs.UndoConflict)
			if !strings.Contains(e.Message, tc.want) {
				t.Errorf("message %q, want %q", e.Message, tc.want)
			}
			if c, ok := e.Details.(history.Conflict); ok && !slices.Equal(c.Txs, []string{"t_0015"}) {
				t.Errorf("blames %v", c.Txs)
			}
			if tc.forced != "" {
				if e := undoErr(t, path, "a", history.Request{Force: true}, errs.UndoConflict); !strings.Contains(e.Message, tc.forced) {
					t.Errorf("forced: %q", e.Message)
				}
			}
			if !bytes.Equal(read(t, path), before) {
				t.Fatal("a refused undo wrote the document")
			}
			if tc.forced == "" {
				undo(t, path, "a", history.Request{Force: true})
				if d := load(t, path); len(d.Tags) == 0 || d.Tags[len(d.Tags)-1].Name != "blink" {
					t.Error("--force took a tag along that has nothing to do with it")
				}
			}
		})
	}
}

// TestUndoTwoLoads: of two loads by two authors the first one can't be undone
// alone when the second moved the same colors, and undoing both in order gives
// the document back.
func TestUndoTwoLoads(t *testing.T) {
	path := potionFile(t)
	orig := read(t, path)
	apply(t, path, "a", lines(t, "palette load #000000,#38b764=leaf,#ff0000"))
	apply(t, path, "b", lines(t, "palette load #ff0000,#38b764,#101010 --remap"))
	before := read(t, path)
	_ = undoErr(t, path, "a", history.Request{}, errs.UndoConflict)
	if !bytes.Equal(read(t, path), before) {
		t.Fatal("a refused undo wrote the document")
	}
	undo(t, path, "b", history.Request{})
	undo(t, path, "a", history.Request{})
	sameDoc(t, read(t, path), orig)
	undo(t, path, "a", history.Request{Redo: true})
	undo(t, path, "b", history.Request{Redo: true})
	sameDoc(t, read(t, path), before)
}

// TestUndoLoadOrder: an order that a second load gave the palette since stays,
// and doesn't stand in the way.
func TestUndoLoadOrder(t *testing.T) {
	path := newFile(t)
	apply(t, path, "a", lines(t, "palette add p #ff0000 red", "palette add q #00ff00 green", "px 0,0 red 1,0 green 2,0 ink"))
	apply(t, path, "a", lines(t, "palette load #00ff00,#ff0000,#123456"))
	apply(t, path, "b", lines(t, "palette load #ff0000,#00ff00,#123456"))
	want := fmt.Sprint(colorsOf(load(t, path)))
	undo(t, path, "a", history.Request{})
	if got := keys(t, path); got != ". p q o" {
		t.Fatalf("keys %q", got)
	}
	if got := fmt.Sprint(colorsOf(load(t, path))); got != want {
		t.Fatal("the undo changed how the drawing looks")
	}
}

// TestUndoLoadAfterWiden: a palette widened since is no conflict either.
func TestUndoLoadAfterWiden(t *testing.T) {
	path := potionFile(t)
	orig := load(t, path)
	apply(t, path, "a", lines(t, "palette load #000000,#38b764=leaf,#ff0000"))
	apply(t, path, "b", lines(t, "palette widen", "tag add blink 0-0"))
	drawn := read(t, path)
	undo(t, path, "a", history.Request{})
	d := load(t, path)
	orig.Widen()
	if !slices.Equal(d.Palette.Entries, orig.Palette.Entries) || fmt.Sprint(colorsOf(d)) != fmt.Sprint(colorsOf(orig)) || len(d.Tags) != len(orig.Tags)+1 {
		t.Fatal("the undo doesn't give the widened document from before the load")
	}
	undo(t, path, "a", history.Request{Redo: true})
	sameDoc(t, read(t, path), drawn)
}

// TestUndoLoadReusedKeys: with a palette so full that the load gives a key to
// another color, keys can't tell the entries apart, and the header is taken as
// a whole. A pixel drawn since would change its color without a word, so it is
// a conflict.
func TestUndoLoadReusedKeys(t *testing.T) {
	path := newFile(t)
	n := doc.MaxKeys(1)
	hex := func(base int) string {
		var l []string
		for i := range n {
			l = append(l, fmt.Sprintf("#%02x%02x40", base, i))
		}
		return strings.Join(l, ",")
	}
	apply(t, path, "a", lines(t, "px 0,0 ink", "palette load "+hex(1)+" --remap", "px 1,0 #010040 2,0 #011040"))
	orig := read(t, path)
	// Two colors stay and trade places, so the load reorders the palette, and
	// the others get the keys of those that go.
	fresh := strings.Split(hex(200), ",")
	fresh[0], fresh[1] = "#014040", "#010040"
	apply(t, path, "a", lines(t, "palette load "+strings.Join(fresh, ",")+" --remap"))
	loaded := read(t, path)
	undo(t, path, "a", history.Request{})
	sameDoc(t, read(t, path), orig)
	undo(t, path, "a", history.Request{Redo: true})
	sameDoc(t, read(t, path), loaded)

	apply(t, path, "b", lines(t, "tag add blink 0-0"))
	if e := undoErr(t, path, "a", history.Request{}, errs.UndoConflict); !strings.Contains(e.Message, "the document header") {
		t.Fatalf("%q", e.Message)
	}
	undo(t, path, "b", history.Request{})
	// #014040 has the place that another key gets back.
	apply(t, path, "b", lines(t, "px 7,7 #014040"))
	if e := undoErr(t, path, "a", history.Request{}, errs.UndoConflict); !strings.Contains(e.Message, "later changes to 1 pixel") {
		t.Fatalf("%q", e.Message)
	}
}

// TestUndoVariantNames: a variant added since names entries and ramps, so an
// undo that would give those names to others is refused.
func TestUndoVariantNames(t *testing.T) {
	for _, tc := range []struct {
		name         string
		before, a, b []string
		conflict     bool
	}{
		{"name taken by a load", []string{"px 0,0 ink"}, []string{"palette load #202040=ink,#b13e53=red"},
			[]string{"variant add night --set ink=#00ff00"}, true},
		{"names swapped", []string{"palette load #ff0000=fire,#0000ff=water --remap", "px 0,0 fire 1,0 water"},
			[]string{"palette load #0000ff=fire,#ff0000=water"}, []string{"variant add night --set fire=#00ff00"}, true},
		{"ramp with other steps", []string{"palette add 1 #ff0000 fire", "palette add 2 #0000ff water", "ramp add odd fire"},
			[]string{"ramp rm odd", "ramp add odd water"}, []string{"variant add night --ramp odd=#00ff00"}, true},
		{"name taken by a step", []string{"palette add R #c02840 ruby", "px 0,0 ruby", "ramp gen gem #c02840"}, []string{"palette tidy"},
			[]string{"variant add night --set ruby=#00ff00"}, true},
		{"another name", []string{"px 0,0 ink"}, []string{"palette load #202040=ink,#b13e53=red"},
			[]string{"variant add night --set ink_2=#00ff00"}, true},
		{"name that stays", []string{"palette add 1 #ff0000 fire", "px 0,0 fire"}, []string{"palette load #202040=sea,#ff0000=fire"},
			[]string{"variant add night --set fire=#00ff00"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := newFile(t)
			for _, l := range tc.before {
				apply(t, path, "a", lines(t, l))
			}
			apply(t, path, "a", lines(t, tc.a...))
			apply(t, path, "b", lines(t, tc.b...))
			_, err := Direct{}.Undo(path, history.Request{N: 1}, Options{Author: "a"})
			if got := errs.CodeOf(err) == errs.UndoConflict; got != tc.conflict || err != nil && !got {
				t.Fatalf("undo: %v, want a conflict: %v", err, tc.conflict)
			}
			if tc.conflict && tc.name != "another name" && !strings.Contains(err.Error(), "variant night") {
				t.Errorf("the error doesn't name the variant: %v", err)
			}
		})
	}
}

// TestUndoReusedKeyInOneStep: a step that frees a key and gives it to another
// color is no different, whichever command freed it. One that only recolors the
// key takes later pixels back with it.
func TestUndoReusedKeyInOneStep(t *testing.T) {
	for _, tc := range []struct {
		step     []string
		conflict bool
	}{
		{[]string{"palette tidy --unused", "palette add r #00ff00 grass"}, true},
		{[]string{"ramp rm warm", "palette rm r", "palette add r #00ff00 grass"}, true},
		{[]string{"ramp rm warm", "lint fix --rule unused-color", "palette add r #00ff00 grass", "palette set r #00ff10"}, true},
		{[]string{"lint fix --rule unused-color", "palette add r #00ff00 grass"}, true},
		{[]string{"palette set r #00ff00", "px 1,0 r"}, false},
	} {
		path := newFile(t)
		apply(t, path, "a", lines(t, "palette load default --remap"))
		apply(t, path, "a", lines(t, tc.step...))
		apply(t, path, "b", lines(t, "px 0,0 key:r"))
		_, err := Direct{}.Undo(path, history.Request{N: 1}, Options{Author: "a"})
		if got := errs.CodeOf(err) == errs.UndoConflict; got != tc.conflict || err != nil && !got {
			t.Errorf("%v: undo: %v, want a conflict: %v", tc.step, err, tc.conflict)
		}
	}
}

// TestUndoLoadKeyInUseSince: with every key taken, a load gives the keys of old
// colors to new ones, and what was drawn or made with them since doesn't take
// the old color back.
func TestUndoLoadKeyInUseSince(t *testing.T) {
	reds, blues := make([]string, 82), make([]string, 82)
	for i := range reds {
		reds[i], blues[i] = fmt.Sprintf("#%02x1000", i*3), fmt.Sprintf("#0010%02x", i*3)
	}
	mixed := slices.Insert(slices.Clone(blues[:81]), 10, reds[81])
	for _, tc := range []struct {
		name  string
		to    []string
		later string
	}{
		{"pixel", blues, "px 3,0 #0010f0"},
		{"pixel, new order", mixed, "px 3,0 #001009"},
		{"ramp", blues, "ramp add odd %s"},
		{"part", blues, "part add dot %s"},
		{"nothing", blues, ""},
		{"pixel erased and undone", blues, "undo"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := newFile(t)
			apply(t, path, "a", lines(t, "palette load "+strings.Join(reds, ",")+" --remap"))
			apply(t, path, "a", lines(t, "px 0,0 #f01000 2,0 #091000"))
			before := fmt.Sprint(colorsOf(load(t, path)))
			apply(t, path, "a", lines(t, "palette load "+strings.Join(tc.to, ",")+" --remap"))
			switch tc.later {
			case "":
			case "undo":
				apply(t, path, "a", lines(t, "px 3,0 #0010f0 2,0 ."))
				undo(t, path, "a", history.Request{})
			default:
				l := tc.later
				if strings.Contains(l, "%s") {
					l = fmt.Sprintf(l, load(t, path).Palette.Entries[80].Key)
				}
				apply(t, path, "b", lines(t, l))
			}
			_, err := Direct{}.Undo(path, history.Request{N: 1}, Options{Author: "a"})
			if tc.later == "" || tc.later == "undo" {
				if err != nil {
					t.Fatal(err)
				}
				if got := fmt.Sprint(colorsOf(load(t, path))); got != before {
					t.Fatalf("undo gave %s, want %s", got, before)
				}
			} else if errs.CodeOf(err) != errs.UndoConflict {
				t.Fatalf("undo: %v, want a conflict", err)
			}
		})
	}
}

// TestScriptReports: a script reports the ramps that its ramp gen lines made and
// that are there at the end, and what its lint fix lines changed. ramp gen and
// lint fix by themselves report their own.
func TestScriptReports(t *testing.T) {
	script := func(ls ...string) Step {
		s := lines(t, ls...)
		for i := range s.Calls {
			s.Calls[i].LineNo = i + 1
		}
		return s
	}
	run := func(steps ...Step) string {
		t.Helper()
		res, err := Direct{}.Apply(newFile(t), steps, opts())
		if err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(struct {
			Ramp  *ops.PaletteRamp           `json:"ramp,omitempty"`
			Ramps map[string]ops.PaletteRamp `json:"ramps,omitempty"`
			Fixed []ops.RuleCount            `json:"fixed,omitzero"`
		}{res.Ramp, res.Ramps, res.Fixed})
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	speck := "rect 0,0 5,5 #c02840"
	for _, tt := range []struct {
		name  string
		steps []Step
		want  string
	}{
		{"ramp gen", []Step{lines(t, "ramp gen gem #c02840 --steps 2")}, `{"ramp":{"steps":["a","b"],"base":0}}`},
		{"a script", []Step{script("ramp gen gem #c02840 --steps 2", "ramp gen sky #3b5dc9 --steps 2", "ramp rm sky"), script("ramp gen moss #38b764 --steps 2")},
			`{"ramps":{"gem":{"steps":["a","b"],"base":0},"moss":{"steps":["e","f"],"base":0}}}`},
		{"a script of one line", []Step{script("ramp gen gem #c02840 --steps 2")}, `{"ramps":{"gem":{"steps":["a","b"],"base":0}}}`},
		{"a key that moved", []Step{script("ramp gen gem #c02840 --steps 2", "palette widen")}, `{"ramps":{"gem":{"steps":["aa","bb"],"base":0}}}`},
		{"lint fix", []Step{lines(t, "lint fix")}, `{"fixed":[]}`},
		{"a script that fixes nothing", []Step{script("lint fix")}, `{}`},
		{"fixes in two steps", []Step{script(speck, "px 1,1 ink", "lint fix"), script("px 1,1 ink 3,3 ink", "lint fix")}, `{"fixed":[{"rule":"orphan-pixel","count":3}]}`},
	} {
		if got := run(tt.steps...); got != tt.want {
			t.Errorf("%s: %s, want %s", tt.name, got, tt.want)
		}
	}
}
