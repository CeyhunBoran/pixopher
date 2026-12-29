package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/importer"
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

	s.sh("export out/idle.jpg --scale 3 --json")
	s.sh("export out/{name}-{frame}.jpeg --all-frames --bg #1a1c2c --quality 60")
	s.sh("export out/idle.webp --frame 2 --scale 2 --json")
	s.sh("export out/idle.ico --sizes 8,16,256 --json")
	s.sh("export out/uneven.ico --sizes 12,16,20 --resample nearest --bg #1a1c2c --json")
	s.sh("export out/bg.png --bg #1a1c2c")
	s.sh("export out/bg.gif --bg #1a1c2c --tag idle")
	s.sh("export out/bg.svg --bg #1a1c2c")
	s.sh("export out/bg.json --bg #1a1c2c")
	s.sh("export out/bg.webp --bg #1a1c2c")
	s.sh("export out/bg-sheet.png --bg #1a1c2c --sheet grid --cols 3")

	// Several documents with one template.
	s.sh("new other.pxo --size 2x2 --json")
	s.sh("px 0,0 #ff0000 -f other.pxo")
	s.sh("export idle.pxo other.pxo --out multi/{name}@{scale}x.png --scale 2 --json")

	s.sh("export idle.pxo other.pxo --out multi/{name}.ico --sizes 12 --resample nearest --json")
	s.sh("export idle.pxo other.pxo --out multi/{name}.jpg --format jpeg --json")
	s.sh("export out/sheet.webp --sheet grid --cols 2 --atlas out/webp-sheet.json --json -f idle.pxo")

	// Mistakes.
	s.sh("export idle.pxo other.pxo out/x.png --json")
	s.sh("export idle.pxo other.pxo out/x.gif --timelapse --json")
	s.sh("export idle.pxo out/x.json --scale 3 --json")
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
	s.sh("export idle.pxo out/x.ico --json")
	s.sh("export idle.pxo out/x.ico --sizes 16,20 --json")
	s.sh("export idle.pxo out/x.ico --sizes 16,16 --json")
	s.sh("export idle.pxo out/x.ico --sizes 16,512 --json")
	s.sh("export idle.pxo out/x.ico --sizes 16 --scale 2 --json")
	s.sh("export idle.pxo out/x.png --sizes 16 --json")
	s.sh("export idle.pxo out/x.ico --quality 90 --sizes 16 --json")
	s.sh("export idle.pxo out/x.jpg --quality 101 --json")
	s.sh("export idle.pxo out/x.jpg --sheet row --json")
	s.sh("export idle.pxo out/x.jpg --bg transparent --json")
	s.sh("export idle.pxo out/x.jpg --bg nope --json")
	s.sh("export idle.pxo out/x.gif --timelapse --bg #ffffff --json")
	s.sh("new wide.pxo --size 24x20 --json")
	s.sh("export wide.pxo out/x.ico --sizes 48 --json")
	s.sh("new odd.pxo --size 20x20 --json")
	s.sh("export odd.pxo out/x.ico --json")
	s.sh("new big.pxo --size 300x300 --json")
	s.sh("export big.pxo out/x.ico --sizes 256 --json")
	s.sh("export odd.pxo out/smaller.ico --sizes 10,30 --resample nearest --json")
	s.sh("new tiny.pxo --size 7x7 --json")
	s.sh("export tiny.pxo out/x.ico --json")

	// A mistake anywhere means nothing is written, not even the files that
	// were fine.
	for _, l := range []string{
		"export idle.pxo other.pxo --out none/same.png --json",
		"export idle.pxo --each-layer --sheet row none/{layer}.png --atlas none/a.json --json",
		"export idle.pxo --sheet row none/s.png --atlas none/s.png --json",
		"export idle.pxo --sheet row none/s.png --atlas none/S.png --json",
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

// TestExportKeepsDocuments checks that no export can write over a document,
// its log or its lock, and that a refused one writes nothing.
func TestExportKeepsDocuments(t *testing.T) {
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}
	for _, line := range []string{"new a.pxo --size 8x8", "px a.pxo 1,1 ink", "new b.pxo --size 8x8", "px b.pxo 2,2 red"} {
		if code := s.sh(line); code != 0 {
			t.Fatalf("%s: exit %d", line, code)
		}
	}
	read := func() string {
		var all strings.Builder
		entries, err := os.ReadDir(".")
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			data, err := os.ReadFile(e.Name())
			if err != nil {
				t.Fatal(err)
			}
			fmt.Fprintf(&all, "%s\n%s\n", e.Name(), data)
		}
		return all.String()
	}
	before := read()
	for _, line := range []string{
		"export a.pxo b.pxo --format png",
		"export a.pxo a.pxo --format svg",
		"export a.pxo b.PXO --format json",
		"export a.pxo b.pxo/. --format png",
		"export a.pxo b.pxo.log --format png",
		"export a.pxo b.pxo.lock --format png",
		"export a.pxo sheet.png --sheet row --atlas b.pxo",
		"export a.pxo b.pxo --out {name}.pxo.log --format png",
		"export a.pxo b.pxo --timelapse --format gif",
	} {
		if code := s.sh(line + " --json"); code != 2 {
			t.Errorf("%s: exit %d, want 2", line, code)
		}
		if read() != before {
			t.Fatalf("%s changed the files", line)
		}
	}
	if n := strings.Count(s.out.String(), `"code":"unsupported_format"`); n != 9 {
		t.Errorf("%d exports were refused with unsupported_format, want 9:\n%s", n, s.out.String())
	}
}

// TestExportBackgroundVariant: a palette name given to --bg has the color of
// the variant that is exported.
func TestExportBackgroundVariant(t *testing.T) {
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}
	for _, l := range []string{
		"new a.pxo --size 4x4 --palette none",
		"palette add s #ff0000 sky",
		"variant add night --set sky=#0000ff",
		"export {variant}.png --variants default,night --bg sky",
	} {
		if code := s.sh(l); code != 0 {
			t.Fatalf("%s exited %d:\n%s", l, code, s.out.String())
		}
	}
	for file, want := range map[string]doc.RGBA{
		"default.png": {R: 255, A: 255},
		"night.png":   {B: 255, A: 255},
	} {
		im, err := importer.ReadImage(file, readFile(t, file), true)
		if err != nil {
			t.Fatal(err)
		}
		if got := im.Frames[0].Pix[0]; got != want {
			t.Errorf("%s has the background %v, want %v", file, got, want)
		}
	}
}

// TestExportLimitsAndSpellings: two spellings of one file are one, and a loop
// count that a GIF can't hold is refused.
func TestExportLimitsAndSpellings(t *testing.T) {
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}
	for _, tt := range []struct {
		line string
		code int
	}{
		{"new a.pxo --size 8x8", 0},
		{"export a.pxo s.png --sheet row --atlas ./s.png", 1},
		{"export a.pxo a.gif --loop 65537", 1},
		{"export a.pxo a.gif --timelapse --loop 65537", 1},
		{"export a.pxo a.gif --loop 65536", 0},
	} {
		if code := s.sh(tt.line); code != tt.code {
			t.Errorf("%s: exit %d, want %d\n%s", tt.line, code, tt.code, s.out.String())
		}
	}
	if _, err := os.Stat("s.png"); !os.IsNotExist(err) {
		t.Error("the refused export wrote a file")
	}
}
