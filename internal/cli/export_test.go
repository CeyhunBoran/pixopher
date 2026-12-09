package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// idleScript builds the M4 example: a 4-frame idle animation of a little
// blue blob with three layers (a body shared by every frame, an arm that
// swings, and a translucent glow), a pingpong tag, uneven frame durations
// and an anchor that moves.
var idleScript = []string{
	"new idle.pxo --size 8x8 --json",
	"rect 2,3 4,4 #3b5dc9",
	"rect 3,4 2,1 #f4f4f4",
	"layer rename main body",
	"layer add arm",
	"layer add glow",
	"frame add",
	"frame add",
	"frame add",
	"cel link body 1-3 0",
	"px 6,4 #ef7d57 --layer arm --frame 0",
	"px 6,3 #ef7d57 --layer arm --frame 1",
	"px 6,2 #ef7d57 6,3 #ef7d57 --layer arm --frame 2",
	"px 6,3 #ef7d57 --layer arm --frame 3",
	"rect 1,1 6,1 #ffe066 --layer glow --frame 0",
	"rect 1,1 6,2 #ffe066 --layer glow --frame 2",
	"layer opacity glow 128",
	"layer blend glow add",
	"frame duration 1 120",
	"frame duration 2 85",
	"frame duration 3 100",
	"tag add idle 0-3 --dir pingpong",
	"anchor set hand 7,4",
	"anchor set hand 7,2 --frame 2",
}

// TestExportTranscript is the done-when check of M4: the idle animation
// goes to GIF, sheet + atlas (both layouts), SVG per frame, JSON and
// per-layer PNG, covered by golden files.
func TestExportTranscript(t *testing.T) {
	testdata, err := filepath.Abs(filepath.Join("testdata", "export"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}
	for _, l := range idleScript {
		if code := s.sh(l); code != 0 {
			t.Fatalf("%s exited %d:\n%s", l, code, s.out.String())
		}
	}

	s.sh("export out/idle.gif --scale 4 --json")
	s.sh("export out/idle-once.gif --loop 1")
	s.sh("export out/idle-tag.gif --tag idle")
	s.sh("export out/sheet.png --sheet grid --cols 2 --atlas out/sheet.json --json")
	s.sh("export out/row.png --sheet row --scale 2 --atlas out/row-aseprite.json --atlas-format aseprite")
	s.sh("export out/col.png --sheet col --atlas out/col-array.json --atlas-format aseprite-array")
	s.sh("export out/{name}-{frame}.svg --all-frames --json")
	s.sh("export out/vars.svg --frame 2 --css-vars --scale 8")
	s.sh("export out/idle.json")
	s.sh("export out/{layer}.png --each-layer --frame 2")
	s.sh("export out/arm-{frame}.png --layer arm --tag idle")
	s.sh("export out/hidden.png --frame 0 --include-hidden")
	s.sh("export out/one.png --frame 3 --scale 8 --rgba")
	s.sh("export out/by-format --format svg")

	// Several documents with one template.
	s.sh("new other.pxo --size 2x2 --json")
	s.sh("px 0,0 #ff0000 -f other.pxo")
	s.sh("export idle.pxo other.pxo --out multi/{name}@{scale}x.png --scale 2 --json")

	// Mistakes.
	s.sh("export idle.pxo out/all-frames.png --all-frames --json")
	s.sh("export idle.pxo out/{nope}.png --json")
	s.sh("export idle.pxo out/layers.png --each-layer --json")
	s.sh("export idle.pxo out/x.png --sheet row --loop 2 --json")
	s.sh("export idle.pxo out/x.gif --sheet row --json")
	s.sh("export idle.pxo out/x.png --atlas out/x.json --json")
	s.sh("export idle.pxo out/x.png --sheet col --cols 2 --json")
	s.sh("export idle.pxo out/x.png --frame 1 --tag idle --json")
	s.sh("export idle.pxo out/x.png --layer arm --composite --json")
	s.sh("export idle.pxo out/x.png --tag nope --json")
	s.sh("export idle.pxo out/x.png --layer nope --json")
	s.sh("export idle.pxo out/x.png --frame 9 --json")
	s.sh("export idle.pxo out/x.svg --rgba --json")
	s.sh("export idle.pxo out/x.png --css-vars --json")
	s.sh("export idle.pxo out/x.png --out out/y.png --json")
	s.sh("export idle.pxo out/x.bmp --json")

	// A mistake anywhere means nothing is written, not even the files that
	// were fine.
	for _, l := range []string{
		"export idle.pxo other.pxo --out none/same.png --json",
		"export idle.pxo --each-layer --sheet row none/{layer}.png --atlas none/a.json --json",
		"export idle.pxo --sheet row none/s.png --atlas none/s.png --json",
		"export idle.pxo other.pxo --out none/{name}.png --layer arm --json",
	} {
		s.sh(l)
		if _, err := os.Stat("none"); !os.IsNotExist(err) {
			t.Fatalf("%s left files behind (%v)", l, err)
		}
	}

	golden.Check(t, filepath.Join(testdata, "transcript.golden"), []byte(s.out.String()))
	files, err := filepath.Glob("out/*")
	if err != nil {
		t.Fatal(err)
	}
	more, _ := filepath.Glob("multi/*")
	for _, f := range append(files, more...) {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		golden.Check(t, filepath.Join(testdata, f), data)
	}
}
