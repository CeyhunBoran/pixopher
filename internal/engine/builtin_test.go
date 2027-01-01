package engine

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// builtinCall parses a script line for an op of ops.Default.
func builtinCall(t testing.TB, line string) ops.Call {
	t.Helper()
	f := strings.Fields(line)
	op, ok := ops.Default.Lookup(f[0])
	if len(f) > 1 {
		if op2, ok2 := ops.Default.Lookup(f[0] + " " + f[1]); ok2 {
			op, ok, f = op2, true, f[1:]
		}
	}
	if !ok {
		t.Fatalf("no op %q", f[0])
	}
	args, err := ops.Parse(op.Spec().Args, f[1:])
	if err != nil {
		t.Fatalf("%s: %v", line, err)
	}
	c := ops.Call{Op: op.(ops.Mutator), Args: args, Line: ops.Format(op.Spec(), args)}
	image := func(path, _ string) ([]byte, error) {
		if strings.HasSuffix(path, Ext) {
			return os.ReadFile(filepath.Join("..", "..", "testdata", path))
		}
		return os.ReadFile(filepath.Join("..", "..", "testdata", "images", path))
	}
	if err := ops.Inline(&c, image); err != nil {
		t.Fatalf("%s: %v", line, err)
	}
	return c
}

// potionFile copies testdata/potion.pxo (16x16, palette, ramps, two layers)
// to a temp dir. It has no log, as if its history was cleared.
func potionFile(t testing.TB) string {
	t.Helper()
	data := read(t, filepath.Join("..", "..", "testdata", "potion.pxo"))
	path := filepath.Join(t.TempDir(), "potion.pxo")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// builtinUndoCases run real ops through the engine. A case is one
// transaction; it covers the op of its last line, and earlier lines set it
// up. Cases that change nothing write no history entry (TestNoOpWritesNothing),
// so there is nothing for them to undo and they are left out.
var builtinUndoCases = []struct {
	name, file string // file: "potion", or "ink" for newFile's 8x8
	lines      []string
}{
	{"clear", "potion", []string{"clear"}},
	{"clear-color", "potion", []string{"clear glass_light"}},
	{"clear-hex", "ink", []string{"clear #123456"}},
	{"px", "potion", []string{"px 0,0 ink 6,0 . 0,15 liquid+1"}},
	{"px-hex", "potion", []string{"px 1,1 #123456 2,2 #123456"}},
	{"line", "potion", []string{"line -4,-2 20,10 ink"}},
	{"line-width", "potion", []string{"line 2,12 12,8 liquid --width 2"}},
	{"line-hex", "ink", []string{"line 1,1 6,4 #00ff00 --width 3"}},
	{"rect", "potion", []string{"rect 2,9 5,4 glass"}},
	{"rect-outline", "potion", []string{"rect 1,1,14,14 ink --outline"}},
	{"fill", "potion", []string{"fill 7,3 shine"}},
	{"fill-global", "potion", []string{"fill 0,0 G --contiguous=false"}},
	{"fill-hex", "ink", []string{"px 2,0 #111111 2,1 #111111 1,2 #111111 0,2 #111111", "fill 0,0 #0000ff"}},
	{"erase", "potion", []string{"erase 4,0 8,2"}},
	{"replace", "potion", []string{"replace o liquid"}},
	{"palette-add", "potion", []string{"palette add k #ffcc99 skin"}},
	{"palette-set", "potion", []string{"palette set glass #00ff00"}},
	{"palette-rename", "potion", []string{"palette rename ink outline"}},
	{"palette-rm-unused", "potion", []string{"ramp rm liquid", "palette rm r"}},
	{"palette-rm-replace", "potion", []string{"ramp rm glass", "palette rm g --replace G"}},
	{"palette-rm-transparent", "potion", []string{"ramp rm glass", "palette rm G --replace ."}},
	{"palette-widen", "potion", []string{"palette widen"}},
	{"palette-widen-draw", "potion", []string{"px 0,0 g", "palette widen", "px 1,0 gg 0,0 #123456"}},
	{"palette-tidy", "potion", []string{"px 0,0 #123456 1,0 #654321", "palette set auto_654321 #123456", "palette tidy --unused"}},
	{"palette-tidy-ramps", "ink", []string{"ramp gen gem #c02840", "ramp gen sky #3b5dc9", "palette add 1 #c02840 ruby", "px 0,0 ruby 1,0 gem_0", "palette tidy --unused"}},
	{"palette-load", "potion", []string{"palette load #000000,#38b764=leaf,#ff0000"}},
	{"palette-load-remap", "potion", []string{"palette load #000000,#38b764=leaf,#ffffff --remap"}},
	{"palette-load-remap-ramp", "potion", []string{"px 0,0 r 1,0 R 2,0 g", "palette load #204060,#ff0000,#ff8080,#ffffff --remap"}},
	{"palette-load-keeps-ramp", "potion", []string{"px 0,0 r 1,0 w", "palette load #204060,#ef7d57"}},
	{"palette-load-builtin", "ink", []string{"px 0,0 #ff0000", "palette load default --remap"}},
	{"palette-load-library", "potion", []string{"px 0,0 r 1,0 R 2,0 g", "palette load aap64"}},
	{"palette-load-library-names", "potion", []string{"ramp add leaf o r", "px 0,0 r", "palette load db16"}},
	{"palette-load-match-ramps", "potion", []string{"palette load db16", "px 0,0 fire:0 1,0 fire 2,0 fire:3", "palette load aap64 --remap --match-ramps"}},
	{"palette-load-library-remap", "potion", []string{"palette load db16 --remap"}},
	{"ramp-add", "potion", []string{"ramp add dark o r g"}},
	{"ramp-add-base", "potion", []string{"ramp add hot o r R w --base name:liquid"}},
	{"ramp-rm", "potion", []string{"ramp rm glass"}},
	{"ramp-gen", "potion", []string{"ramp gen skin #e0a070"}},
	{"variant-add", "potion", []string{"variant add night --ramp glass=#000000,#010000,#020000"}},
	{"variant-add-night", "potion", []string{"variant add day --set ink=#ffffff", "variant add night --from day --tint #2a3f7a --darken 0.25 --keep liquid"}},
	{"variant-rm", "potion", []string{"variant add night --set ink=#000000", "variant add day --set ink=#ffffff", "variant rm night"}},
	{"recolor-ramp", "potion", []string{"recolor glass=liquid"}},
	{"recolor-hex", "potion", []string{"recolor g=#ff0000"}},
	{"recolor-variant", "potion", []string{"variant add night --set ink=#000000", "recolor --variant night"}},
	{"grid", "potion", []string{"grid 5,1 oG.g,_RRo,.ww. --opaque"}},
	{"grid-legend-hex", "ink", []string{"grid 6,6 a.,_a --legend a=#ff0000"}},
	{"ellipse", "potion", []string{"ellipse 8,10 6,4 glass"}},
	{"ellipse-outline-hex", "ink", []string{"ellipse 3.5,3.5 3,2 #00ff00 --outline"}},
	{"circle", "potion", []string{"circle 8.5,8.5 4 shine --outline"}},
	{"poly", "potion", []string{"poly 2,14 8,2 14,14 glass"}},
	{"poly-hex", "ink", []string{"poly 0.5,0.5 7.5,0.5 4,6.5 #0000ff"}},
	{"polyline", "potion", []string{"polyline 1,3 5,4 7,10 13,13 ink"}},
	{"polyline-closed", "potion", []string{"polyline 1,1 14,1 14,14 1,14 liquid --closed"}},
	{"gradient", "potion", []string{"gradient 0,0,16,16 glass --dir right --dither bayer4"}},
	{"dither", "potion", []string{"dither 2,2,12,12 ink . --pattern bayer8 --level 0.25"}},
	{"dither-hex", "ink", []string{"dither 0,0 8,8 #ff0000 #0000ff"}},
	{"sym", "potion", []string{"sym xy --axis-x 7.5"}},
	{"sym-rect", "ink", []string{"sym xy", "rect 0,0 2,3 o"}},
	{"mirror", "potion", []string{"mirror h --from right"}},
	{"outline", "flat", []string{"outline --selective"}},
	{"outline-hex-to-layer", "flat", []string{"outline --to-layer line --color #ff0000"}},
	{"outline-each", "potion", []string{"outline --each --corners"}},
	{"shade", "flat", []string{"outline --selective", "shade --light top-left"}},
	{"aa", "flat", []string{"outline --color ink", "aa"}},
	{"highlight", "flat", []string{"highlight --light top"}},
	{"lint-fix", "potion", []string{"palette add j #1a1c2d ink2", "px 5,5 j", "palette add h #ffffff28 haze", "px 3,3 haze", "lint fix"}},
	{"lint-fix-unused", "ink", []string{"ramp gen gem #c02840", "ramp gen sky #3b5dc9", "px 0,0 sky_1", "lint fix --rule unused-color"}},
	{"part-save", "potion", []string{"part save cap 6,0 4,3"}},
	{"part-add", "potion", []string{"part add arrow oG.,.Rw"}},
	{"part-rm", "potion", []string{"part rm bubble"}},
	{"part-import", "potion", []string{"part import house.pxo:lamp --add-colors", "stamp lamp 1,10"}},
	{"part-import-replace", "potion", []string{"data set part:bubble n=1", "anchor set foot 1,5 --part bubble", "part import house.pxo:door --name bubble --replace"}},
	{"part-sync", "potion", []string{"part import house.pxo:lamp", "recolor ink=shine", "part sync house.pxo"}},
	{"palette-sync", "potion", []string{"palette sync house.pxo"}},
	{"stamp-other", "potion", []string{"stamp house.pxo:lamp 1,10 --add-colors"}},
	{"part-rm-data", "potion", []string{"data set part:bubble solid=true", "part rm bubble"}},
	{"anchor-set-part", "potion", []string{"anchor set foot 1,5 --part bubble", "data set part:bubble/foot n=1", "anchor set foot -1,5 --part bubble"}},
	{"anchor-rm-part", "potion", []string{"anchor set foot 1,5 --part bubble", "anchor set top 1,0 --part bubble", "data set part:bubble/foot n=1", "anchor rm foot --part bubble"}},
	{"part-rm-anchors", "potion", []string{"anchor set foot 1,5 --part bubble", "data set part:bubble/foot n=1", "part rm bubble"}},
	{"data-set", "potion", []string{"data set anchor:cork radius=24 anim=flicker", "data set anchor:cork radius=\"24\""}},
	{"data-rm", "potion", []string{"data set doc a=1 b=2", "data rm doc a"}},
	{"stamp", "potion", []string{"part add arrow oG.,.Rw", "stamp arrow 1,10 --flip h --rot 90 --align c"}},
	{"stamp-sym", "potion", []string{"sym x", "stamp bubble 1,10 --opaque"}},
	{"layer-add", "potion", []string{"layer add glow"}},
	{"layer-add-below", "potion", []string{"layer add mid --below shine"}},
	{"layer-rm", "ink", []string{"layer add top", "layer add up", "layer use top", "px 1,1 o", "layer rm top"}},
	{"layer-rename", "potion", []string{"layer rename shine glint"}},
	{"layer-mv", "ink", []string{"layer add top", "layer use top", "px 1,1 o", "layer mv top 0"}},
	{"layer-dup", "potion", []string{"layer dup body"}},
	{"layer-use", "potion", []string{"layer use shine"}},
	{"layer-hide", "potion", []string{"layer hide shine"}},
	{"layer-show", "hidden", []string{"layer show shine"}},
	{"layer-lock", "potion", []string{"layer lock shine"}},
	{"layer-unlock", "hidden", []string{"layer unlock shine"}},
	{"layer-opacity", "potion", []string{"layer opacity shine 128"}},
	{"layer-blend", "potion", []string{"layer blend shine screen"}},
	{"frame-add", "potion", []string{"frame add"}},
	{"frame-add-dup", "potion", []string{"frame add --dup"}},
	{"frame-rm", "potion", []string{"frame add", "frame use 1", "px 1,1 o", "frame rm 0"}},
	{"frame-mv", "potion", []string{"frame add", "frame use 1", "px 1,1 o", "frame mv 1 0"}},
	{"frame-use", "potion", []string{"frame add", "frame use 1"}},
	{"frame-duration", "potion", []string{"frame duration 0 250"}},
	{"tag-add", "potion", []string{"tag add all 0-0 --dir pingpong"}},
	{"tag-rm", "potion", []string{"tag rm idle"}},
	{"px-layer-frame", "potion", []string{"frame add", "px 1,1 o --layer shine --frame 1"}},
	{"cel-link", "potion", []string{"frame add", "frame add", "cel link body all 0"}},
	{"cel-unlink", "potion", []string{"frame add", "cel link body 1 0", "cel unlink body 1"}},
	{"px-through-link", "potion", []string{"frame add", "cel link body 1 0", "px 0,0 o --frame 1"}},
	{"fill-composite", "potion", []string{"layer add over", "layer use over", "rect 0,0 16,16 liquid", "layer use body", "layer opacity over 128", "fill 6,1 o --sample composite"}},
	{"layer-solo", "potion", []string{"layer solo shine"}},
	{"layer-solo-rename-rm", "potion", []string{"layer solo shine", "layer rename shine gleam", "layer rm gleam"}},
	{"layer-unsolo", "potion", []string{"layer solo shine", "layer hide shine", "layer unsolo"}},
	{"onion", "potion", []string{"frame add", "onion on --before 2"}},
	{"onion-off", "potion", []string{"onion on", "frame add", "onion off"}},
	{"layer-reference", "potion", []string{"layer reference shine"}},
	{"layer-import", "potion", []string{"layer import gem.png gem --palette keep"}},
	{"frame-add-reference", "potion", []string{"layer import gem.png ref --reference", "frame add", "frame add --after 0"}},
	{"layer-import-reference", "potion", []string{"frame add --dup", "frame add", "layer import ball.jpg ref --reference --pixelate 16x16 --palette quantize:6"}},
	{"layer-import-frames", "potion", []string{"layer import gem.png old --reference", "layer import roll.gif ref --reference --frames"}},
	{"layer-import-frames-only", "potion", []string{"layer import roll.gif roll --frames --palette keep"}},
	{"frame-shift-layer", "potion", []string{"frame add --dup", "cel link body 1 0", "frame shift-layer body 1,-1 --frames 0"}},
	{"tween", "potion", []string{"frame add --dup", "frame add", "tween body 8,0 --ease out"}},
	{"anim-bob", "potion", []string{"frame add", "cel link body 1 0", "anim bob body"}},
	{"anim-breathe", "potion", []string{"frame add --dup", "anim breathe body"}},
	{"frame-shift-layer-markers", "potion", []string{"frame add --dup", "frame shift-layer body 1,0 --frames 1 --move-markers", "frame shift-layer body 0,1 --move-markers"}},
	{"tween-markers", "potion", []string{"frame add --dup", "tween body 2,1 --move-markers", "tween body 1,0 --move-markers"}},
	{"anim-bob-markers", "potion", []string{"frame add --dup", "frame add --dup", "anim bob body --by 0,1 --move-markers"}},
	{"anim-breathe-markers", "potion", []string{"frame add --dup", "anim breathe body --split-row 1 --move-markers"}},
	{"anim-blink", "potion", []string{"frame add --dup", "layer use body", "anim blink bubble @cork"}},
	{"layer-merge", "potion", []string{"layer use shine", "px 3,3 o", "layer merge shine"}},
	{"layer-flatten", "potion", []string{"layer opacity shine 128", "layer use shine", "px 3,3 o", "layer flatten"}},
	{"region-set", "potion", []string{"region set lip %neck.bl+0,1 4,1"}},
	{"region-rm", "potion", []string{"rect %neck ink", "region rm neck"}},
	{"anchor-set", "potion", []string{"anchor set cork %neck.br"}},
	{"anchor-set-frame", "potion", []string{"anchor set cork 8,2 --frame 0"}},
	{"lint-config", "potion", []string{"lint config set allow_alpha glass", "lint config disable banding", "lint config set max_colors 9"}},
	{"lint-fix-all-frames", "potion", []string{"layer use body", "lint config set allow_alpha glass", "frame add --dup", "clear #ff000020 --mask %neck --frame 1", "clear #ff000020 --mask %neck --frame 0", "lint fix --all-frames --rule stray-alpha"}},
	{"shade-region-light", "flat", []string{"shade --region-light %cap=right,%stem=left"}},
	{"lit-region-lights", "flat", []string{"shade --region-light %cap=right,%stem=left", "outline --selective", "highlight", "shade --no-region-lights", "highlight --no-region-lights"}},
	{"region-rm-lit", "flat", []string{"shade --region-light %cap=right,%stem=left", "region rm cap"}},
	{"anchor-rm", "potion", []string{"anchor set cork 8,2 --frame 0", "anchor rm cork"}},
	{"flip", "potion", []string{"flip h"}},
	{"flip-all", "potion", []string{"flip v --all --move-markers"}},
	{"rotate", "potion", []string{"rotate 90 --region %neck"}},
	{"shift", "potion", []string{"shift 3,1 --move-markers"}},
	{"shear", "potion", []string{"shear h 1 --step 3"}},
	{"scale", "potion", []string{"scale 2 --all"}},
	{"resize", "potion", []string{"resize 24,14 --anchor c"}},
	{"resize-between", "potion", []string{"resize 32,32", "px 2,14 o", "resize 16,20"}},
	{"crop", "potion", []string{"crop auto"}},
	{"tile", "potion", []string{"tile xy"}},
	{"tile off", "", []string{"tile x", "rect 6,6 5,5 o", "tile off"}},
	{"refs", "potion", []string{"region set head 2,10 4,4", "anchor set eye %head.tl+1,1", "rect %head #ff0000", "px @eye ink"}},
}

// TestBuiltinUndoIdentity: for every mutating op, applying it with the
// engine and then running undo gives the original document back (apart
// from rev), and redo gives the drawn document. Unlike TestBuiltinGolden
// in package ops, this goes through the history log and the palette-aware
// undo of package history, as `pxo undo` does.
func TestBuiltinUndoIdentity(t *testing.T) {
	for _, tt := range builtinUndoCases {
		t.Run(tt.name, func(t *testing.T) {
			path := newFile(t)
			switch tt.file {
			case "potion":
				path = potionFile(t)
			case "flat": // a flat-colored sprite, not yet outlined or lit
				if err := os.WriteFile(path, read(t, "../../testdata/flat.pxo"), 0o644); err != nil {
					t.Fatal(err)
				}
			case "hidden": // potion with its shine layer hidden and locked
				path = potionFile(t)
				data := bytes.Replace(read(t, path), []byte("name = \"shine\"\n"), []byte("name = \"shine\"\nvisible = false\nlocked = true\n"), 1)
				if err := os.WriteFile(path, data, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			orig := read(t, path)
			s := Step{}
			for _, l := range tt.lines {
				s.Calls = append(s.Calls, builtinCall(t, l))
			}
			apply(t, path, "cli", s)
			drawn := read(t, path)
			if bytes.Equal(drawn, orig) {
				t.Fatal("the case changed nothing")
			}
			if n := logEntries(t, path); n != 1 {
				t.Fatalf("log has %d entries after one transaction, want 1", n)
			}

			// A step that only changes view settings is not an undo target:
			// undo finds nothing and leaves the document alone.
			if log, err := pxofile.ReadLog(pxofile.LogPath(path)); err != nil {
				t.Fatal(err)
			} else if rev := log[len(log)-1].Rev; history.Build(log, rev).ViewOnly(rev) {
				_ = undoErr(t, path, "cli", history.Request{}, errs.NoHistory)
				sameDoc(t, read(t, path), drawn)
				return
			}

			undo(t, path, "cli", history.Request{})
			sameDoc(t, read(t, path), orig)
			undo(t, path, "cli", history.Request{Redo: true})
			sameDoc(t, read(t, path), drawn)
		})
	}
}

// TestBuiltinUndoCoverage fails when a mutating op of ops.Default has no
// case in TestBuiltinUndoIdentity. new is left out: it writes no history
// entry, so it has no undo.
func TestBuiltinUndoCoverage(t *testing.T) {
	covered := map[string]bool{}
	for _, tt := range builtinUndoCases {
		c := builtinCall(t, tt.lines[len(tt.lines)-1])
		covered[c.Op.Spec().Name] = true
	}
	for _, op := range ops.Default.All() {
		if _, creator := op.(ops.Creator); !op.Spec().Mutates || creator {
			continue
		}
		if name := op.Spec().Name; !covered[name] {
			t.Errorf("mutating op %q has no undo identity case", name)
		}
	}
}

func logEntries(t testing.TB, path string) int {
	t.Helper()
	return bytes.Count(read(t, pxofile.LogPath(path)), []byte("\n"))
}

// TestSymmetryThroughEngine: with symmetry on, the engine mirrors what a
// draw call writes in the same step, --no-sym skips it, and the logged
// line keeps --no-sym so the entry replays the same.
func TestSymmetryThroughEngine(t *testing.T) {
	path := newFile(t)
	s := Step{}
	for _, l := range []string{"sym x", "px 1,1 o", "px 2,2 o --no-sym"} {
		s.Calls = append(s.Calls, builtinCall(t, l))
	}
	apply(t, path, "cli", s)
	d, err := pxofile.Parse(read(t, path))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []struct {
		x, y int
		want doc.Index
	}{{1, 1, 1}, {6, 1, 1}, {2, 2, 1}, {5, 2, doc.Transparent}} {
		if got := d.Pixel(0, 0, p.x, p.y); got != p.want {
			t.Errorf("pixel %d,%d is %d, want %d", p.x, p.y, got, p.want)
		}
	}
	if n := logEntries(t, path); n != 1 {
		t.Fatalf("log has %d entries, want 1", n)
	}
	if log := string(read(t, pxofile.LogPath(path))); !strings.Contains(log, "px 2,2 o --no-sym") {
		t.Fatalf("the log does not keep --no-sym:\n%s", log)
	}
}
