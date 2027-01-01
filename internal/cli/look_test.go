package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// lookSession is a session in an empty directory that has run script, and
// the absolute path of the look golden files.
func lookSession(t *testing.T, script []string) (*session, string) {
	t.Helper()
	testdata, err := filepath.Abs(filepath.Join("testdata", "look"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}
	for _, l := range script {
		if code := s.sh(l); code != 0 {
			t.Fatalf("%s exited %d:\n%s", l, code, s.out.String())
		}
	}
	s.out.Reset()
	return s, testdata
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// last runs line with --json and returns what it printed.
func (s *session) last(line string) string {
	s.t.Helper()
	n := s.out.Len()
	s.sh(line + " --json")
	return s.out.String()[n:]
}

func want(t *testing.T, got string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(got, p) {
			t.Errorf("missing %q in:\n%s", p, got)
		}
	}
}

// TestLookTranscript is the done-when check of look: the sheet of the
// four-frame, three-layer idle animation before and after a change matches
// its golden PNG, and looking leaves the document and its log alone.
func TestLookTranscript(t *testing.T) {
	s, testdata := lookSession(t, idleScript)
	pxo, log := readFile(t, "idle.pxo"), readFile(t, "idle.pxo.log")
	check := func(name, path string) {
		t.Helper()
		golden.Check(t, filepath.Join(testdata, name), readFile(t, path))
	}

	s.sh("look")
	check("first.png", ".pixopher/look.png")
	s.sh("look --json")
	if !bytes.Equal(pxo, readFile(t, "idle.pxo")) || !bytes.Equal(log, readFile(t, "idle.pxo.log")) {
		t.Error("look changed the document or its log")
	}

	// Pixels drawn, repainted and erased show in the changes tile.
	s.sh("px 1,6 #ef7d57 --layer arm --frame 0")
	s.sh("rect 3,4 2,1 #1a1c2c --layer body")
	s.sh("px 2,3 . 2,4 . --layer body")
	s.sh("look -o out/changed.png --json")
	check("changed.png", "out/changed.png")
	s.sh("look -o out/again.png")

	s.sh("look --frame 2 --zoom 4 -o out/frame2.png --json")
	check("frame2.png", "out/frame2.png")
	s.sh("frame use 1")
	s.sh("look idle.pxo -o out/active.PNG --json")

	s.sh("look --zoom 0 --json")
	s.sh("look --zoom 65 --json")
	s.sh("look -o idle.pxo --json")
	s.sh("look -o out/sheet.gif")
	s.sh("look --frame 9 --json")
	s.sh("look --frame tag:nope --json")
	s.sh("look nope.pxo --json")
	s.sh("look extra --json")
	golden.Check(t, filepath.Join(testdata, "transcript.golden"), []byte(s.out.String()))
}

// TestLookStill is a one-frame sheet, which has no frames strip.
func TestLookStill(t *testing.T) {
	s, testdata := lookSession(t, []string{
		"new heart.pxo --size 12x10",
		"rect 2,2 3,3 #b13e53",
		"rect 7,2 3,3 #b13e53",
		"rect 3,4 6,3 #b13e53",
		"rect 5,7 2,1 #b13e53",
		"px 3,3 #f4f4f4",
	})
	got := s.last("look --zoom 6")
	if strings.Contains(got, `"frames"`) {
		t.Errorf("a one-frame sheet has a strip:\n%s", got)
	}
	golden.Check(t, filepath.Join(testdata, "still.png"), readFile(t, ".pixopher/look.png"))
}

// TestLookNoLabels: --no-labels draws the sheet of pixels only, which is
// the sheet look drew before it had labels, byte for byte.
func TestLookNoLabels(t *testing.T) {
	s, testdata := lookSession(t, idleScript)
	s.sh("look --no-labels")
	golden.Check(t, filepath.Join(testdata, "nolabels-frames.png"), readFile(t, ".pixopher/look.png"))

	s, _ = lookSession(t, []string{
		"new heart.pxo --size 12x10",
		"rect 2,2 3,3 #b13e53",
		"rect 7,2 3,3 #b13e53",
		"rect 3,4 6,3 #b13e53",
		"rect 5,7 2,1 #b13e53",
		"px 3,3 #f4f4f4",
	})
	s.sh("look --zoom 6 --no-labels")
	golden.Check(t, filepath.Join(testdata, "nolabels.png"), readFile(t, ".pixopher/look.png"))
}

// TestLookState covers the record of earlier looks: one per document, and
// every way of not getting back to it, none of which fails a look.
func TestLookState(t *testing.T) {
	s, _ := lookSession(t, []string{"new a.pxo --size 4x4", "new b.pxo --size 4x4", "px 0,0 #ff0000 -f a.pxo"})

	want(t, s.last("look a.pxo"), `"ok":true`, "there is no earlier look")
	want(t, s.last("look b.pxo"), "there is no earlier look")
	s.sh("px 1,1 #ff0000 -f a.pxo")
	s.sh("px 2,2 #ff0000 3,3 #ff0000 -f b.pxo")
	// Every spelling of a path is the same document.
	abs, err := filepath.Abs("a.pxo")
	if err != nil {
		t.Fatal(err)
	}
	want(t, s.last("look "+abs), `"since":1`, `"changed":1`)
	want(t, s.last("look ./b.pxo"), `"since":0`, `"changed":2`)
	want(t, s.last("look a.pxo"), `"since":2`, `"changed":0`, `"warnings":[]`)

	// Undo is a rev of its own.
	s.sh("undo -f a.pxo")
	want(t, s.last("look a.pxo"), `"since":2`, `"changed":1`)

	// A document made again starts below the recorded rev.
	s.sh("new a.pxo --size 4x4 --force")
	if err := os.Remove("a.pxo.log"); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	got := s.last("look a.pxo")
	want(t, got, `"ok":true`, "the last look was at rev 3 but the document is at rev 0")
	if strings.Contains(got, `"since"`) || strings.Contains(got, `"changed"`) {
		t.Errorf("since and changed without a base:\n%s", got)
	}

	// No log: only the current rev can still be compared.
	if err := os.Remove("b.pxo.log"); err != nil {
		t.Fatal(err)
	}
	want(t, s.last("look b.pxo"), `"changed":0`, `"warnings":[]`)
	s.sh("px 1,0 #ff0000 -f b.pxo")
	if err := os.Remove("b.pxo.log"); err != nil {
		t.Fatal(err)
	}
	want(t, s.last("look b.pxo"), `"ok":true`, "can't rebuild rev 1, the last look")

	// A log that can't be read.
	s.sh("px 0,1 #ff0000 -f b.pxo")
	if err := os.WriteFile("b.pxo.log", []byte("junk\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	want(t, s.last("look b.pxo"), `"ok":true`, "can't read the history log")

	// A state file that is not JSON is replaced.
	if err := os.WriteFile(".pixopher/state", []byte("junk"), 0o644); err != nil {
		t.Fatal(err)
	}
	want(t, s.last("look b.pxo"), `"ok":true`, "can't read .pixopher/state")
	want(t, s.last("look b.pxo"), `"warnings":[]`)

	// A state that can't be saved costs a warning, not the sheet.
	if err := os.Remove(".pixopher/state"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(".pixopher/state", 0o755); err != nil {
		t.Fatal(err)
	}
	want(t, s.last("look b.pxo -o sheet.png"), `"ok":true`, "can't record this look")
	readFile(t, "sheet.png")
}

// TestLookSizeWarnings covers a zoom that has to be lowered and a canvas
// too big to fit even at zoom 1.
func TestLookSizeWarnings(t *testing.T) {
	s, _ := lookSession(t, []string{"new mid.pxo --size 64x64", "new big.pxo --size 512x16"})

	want(t, s.last("look mid.pxo"), `"zoom":4`, `"warnings":["there is no earlier look of this document: no changes are highlighted"]`)
	want(t, s.last("look mid.pxo --zoom 16"), `"zoom":4`, "zoom 16 doesn't fit 1024 px, so 4 is used")
	want(t, s.last("look big.pxo"), `"zoom":1`, "larger than 1024")
}

// TestLookCritiqueLimit: the list stops at ten findings of a rule, like
// lint's, and the text says how to see the rest.
func TestLookCritiqueLimit(t *testing.T) {
	s, _ := lookSession(t, []string{
		"new m.pxo --size 32x32",
		"rect 0,0 32,32 #b13e53",
		"px 2,2 #1a1c2c 5,3 #1a1c2c 9,2 #1a1c2c 14,3 #1a1c2c 20,2 #1a1c2c 27,3 #1a1c2c 2,9 #1a1c2c 7,10 #1a1c2c 13,9 #1a1c2c 20,10 #1a1c2c 28,9 #1a1c2c 5,17 #1a1c2c",
	})
	got := s.last("look --critique")
	want(t, got, `"omitted":{"orphan-pixel":2}`)
	want(t, got, `"counts":{"error":0,"warn":12`)
	s.out.Reset()
	s.sh("look --critique")
	want(t, s.out.String(), "not listed: 2 orphan-pixel; `lint --limit 0` lists all")
}

// TestLookCritique is look --critique: the findings of the frame shown large
// are lint's own, the ones with a position are boxed on the sheet, and
// without the flag the output has neither.
func TestLookCritique(t *testing.T) {
	s, testdata := lookSession(t, []string{
		"new m.pxo --size 24x16",
		"rect 2,2 9,9 #b13e53",
		"rect 13,2 9,9 #3b5dc9",
		"px 6,6 #1a1c2c 17,6 #f4f4f4 17,1 #3b5dc9",
		"frame add",
		"rect 2,2 7,7 #38b764 --frame 1",
		"px 4,4 #1a1c2c --frame 1",
		"frame use 0",
	})
	type report struct {
		Findings json.RawMessage `json:"findings"`
		Counts   json.RawMessage `json:"counts"`
	}
	parse := func(line string) (r report) {
		t.Helper()
		out := s.last(line)
		_, body, _ := strings.Cut(out, "--- stdout\n")
		if err := json.Unmarshal([]byte(body), &r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	for _, frame := range []string{"", " --frame 1"} {
		got, lint := parse("look --critique"+frame), parse("lint"+frame)
		if string(got.Findings) != string(lint.Findings) || string(got.Counts) != string(lint.Counts) {
			t.Errorf("look --critique%s and lint differ:\n%s\n%s", frame, got.Findings, lint.Findings)
		}
	}
	want(t, string(parse("look --critique --frame 1").Findings), `"at":[4,4]`)
	if got := s.last("look"); strings.Contains(got, `"findings"`) || strings.Contains(got, `"counts"`) {
		t.Errorf("look without --critique reports findings:\n%s", got)
	}

	s.out.Reset()
	s.sh("look --critique")
	golden.Check(t, filepath.Join(testdata, "critique.golden"), []byte(s.out.String()))
	golden.Check(t, filepath.Join(testdata, "critique.png"), readFile(t, ".pixopher/look.png"))

	// With nothing to report the findings are still there, and empty.
	s.sh("new clean.pxo --size 4x4")
	s.sh("fill 0,0 blue -f clean.pxo")
	table := append(readFile(t, "clean.pxo"), "\n[lint]\ndisable = [\"unused-color\"]\n"...)
	if err := os.WriteFile("clean.pxo", table, 0o644); err != nil {
		t.Fatal(err)
	}
	want(t, s.last("look clean.pxo --critique"), `"findings":[]`, `"counts":{"error":0,"warn":0,"info":0}`)
	s.out.Reset()
	s.sh("look clean.pxo --critique")
	want(t, s.out.String(), ".pixopher/look.png\n", "no findings\n")
}

// TestLookCompared: --json names the frame that the changes were counted
// against, at the rev it had.
func TestLookCompared(t *testing.T) {
	s, _ := lookSession(t, []string{
		"new m.pxo --size 24x16", "rect 2,2 6,9 #b13e53", "frame add --dup", "shift 9,0 --frame 1", "look",
		"frame add --after 0 --dup", "px 20,1 #b13e53 --frame 2",
	})
	want(t, s.last("look --frame 2"), `"since":3,"changed":1,"compared":{"rev":3,"frame":1},"changed_frames":[1,2]`)
	s.sh("frame add --after 0 --dup")
	s.sh("px 0,0 #b13e53 --frame 1")
	want(t, s.last("look --frame 1"), `"since":5,"changed":1,"compared":{"rev":7,"frame":0}`)
	// The frame shown large is one of several that changed.
	want(t, s.last("look --frame 0"), `"changed_frames":[]`)
	s.sh("anim bob main")
	want(t, s.last("look --frame 0"), `"since":7,"changed":0,"compared":{"rev":7,"frame":0},"changed_frames":[1,2]`)
	s.sh("new fresh.pxo --size 4x4")
	if got := s.last("look fresh.pxo"); strings.Contains(got, `"compared"`) || strings.Contains(got, `"changed_frames"`) {
		t.Errorf("a first look compares with something:\n%s", got)
	}
}

// TestLookOn is look --on: the sheet on a color, a tile and a scene, and what
// it refuses.
func TestLookOn(t *testing.T) {
	s, testdata := lookSession(t, []string{
		"new grass.pxo --size 8x8", "rect 0,0 8,8 #38b764", "px 1,2 #257179 2,1 #257179 6,5 #a7f070", "export grass.png",
		"new scene.pxo --size 64x40", "rect 0,0 64,24 #41a6f6 -f scene.pxo", "rect 0,24 64,16 #38b764 -f scene.pxo", "rect 8,8 16,20 #b13e53 -f scene.pxo", "export scene.png -f scene.pxo",
		"new m.pxo --size 12x12", "circle 6,6 4 #257179 -f m.pxo", "circle 6,6 2 #38b764 -f m.pxo",
	})
	for _, l := range []string{
		"look m.pxo --on #8c1d18", "look m.pxo --on name:red --json", "look m.pxo --on grass.png --json", "look m.pxo --on ./scene.png --json",
		"look m.pxo --on scene.png --at 52,28 --json", "look m.pxo --on grass.png --at -3,100", "look m.pxo --on scene.png --at 53,0 --json",
		"look m.pxo --on scene.png --at -1,0", "look m.pxo --at 1,1", "look m.pxo --on #8c1d18 --at 1,1", "look m.pxo --on nope.png --json",
		"look m.pxo --on m.pxo --json", "look m.pxo --on nope --json", "look m.pxo --on #ff000080", "look m.pxo --on .", "look m.pxo --on scene.png --at @hand",
	} {
		s.sh(l)
	}
	golden.Check(t, filepath.Join(testdata, "on.golden"), []byte(s.out.String()))
	for name, on := range map[string]string{"color": "#8c1d18", "tile": "grass.png", "scene": "scene.png"} {
		s.sh("look m.pxo --zoom 4 --on " + on)
		golden.Check(t, filepath.Join(testdata, "on-"+name+".png"), readFile(t, ".pixopher/look.png"))
	}
}
