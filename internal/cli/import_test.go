package cli

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/importer"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// copyImages puts the repository's test pictures in dir.
func copyImages(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), readFile(t, filepath.Join(imagesDir, n)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// imagesDir is absolute, because tests change the working directory.
var imagesDir = func() string {
	dir, err := filepath.Abs(filepath.Join("..", "..", "testdata", "images"))
	if err != nil {
		panic(err)
	}
	return dir
}()

// TestImportTranscript walks through import: every format and palette, a
// reference to draw over, and what leaves it out.
func TestImportTranscript(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	copyImages(t, ".", "gem.png", "gem4x.png", "gem4x.jpg", "ball.jpg", "lossless.webp", "lossy.webp", "roll.gif", "sheet.png", "soft.png", "strip.png")
	for name, data := range map[string]string{
		"draw.pxs":    "layer import ball.jpg ref --reference --pixelate 16x16\nellipse 7,5 7,6 coral\n",
		"missing.pxs": "px 0,0 ink\nlayer import nope.png x\npx 1,1 ink\n",
	} {
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}
	for _, l := range []string{
		"import gem.png gem.pxo",
		"show -f gem.pxo",
		"palette list -f gem.pxo",
		"import gem.png gem.pxo",
		"import gem4x.png gem.pxo --force --json",
		"import gem4x.png gem.pxo --force --detect-scale --ramps auto --json",
		"import gem4x.jpg jpg.pxo --detect-scale --palette quantize:6 --dry-run",
		"import lossless.webp webp.pxo --palette strip.png --ramps auto",
		"palette list -f webp.pxo",
		"import lossy.webp lossy.pxo --detect-scale --palette quantize:6",
		"show -f lossy.pxo",
		"import roll.gif roll.pxo --frames",
		"info -f roll.pxo",
		"import sheet.png roll.pxo --sheet 2x2 --force",
		"import nope.png x.pxo",
		"import draw.pxs x.pxo --json",
		"import soft.png x.pxo --palette nope",
		"new art.pxo --size 16x16",
		"run draw.pxs -f art.pxo",
		"info -f art.pxo",
		"info -f art.pxo --json",
		"show -f art.pxo --composite",
		"show -f art.pxo --layer ref",
		"px 0,0 ink --layer ref -f art.pxo",
		"stats -f art.pxo",
		"export art.png -f art.pxo",
		"layer rm ref -f art.pxo --dry-run",
		"diff 0 -f art.pxo --json",
		"layer reference ref off -f art.pxo",
		"diff -f art.pxo",
		"undo 2 -f art.pxo",
		"redo 2 -f art.pxo",
		"layer import soft.png gem --at 4,4 --palette keep -f art.pxo --json",
		"palette load strip.png --remap -f art.pxo",
		"run missing.pxs -f art.pxo --continue-on-error",
		"log -f art.pxo",
	} {
		s.run(l, words(l)...)
	}
	out := s.out.String() + "--- art.pxo.log\n" + string(readFile(t, "art.pxo.log"))
	golden.Check(t, filepath.Join(testdata, "import.golden"), []byte(out))
}

// The history log goes along with a document, so it doesn't say in which folder
// an image was.
func TestImportLogNamesNoFolder(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("private", 0o755); err != nil {
		t.Fatal(err)
	}
	copyImages(t, "private", "gem.png")
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}
	for _, l := range []string{"import private/gem.png a.pxo", "layer import private/gem.png sketch -f a.pxo", "undo -f a.pxo", "redo -f a.pxo"} {
		if code := s.sh(l); code != 0 {
			t.Fatalf("%s exited %d:\n%s", l, code, s.out.String())
		}
	}
	log := string(readFile(t, "a.pxo.log"))
	if strings.Contains(log, "private") || !strings.Contains(log, "layer import gem.png sketch") {
		t.Errorf("the log says:\n%s", log)
	}
}

// TestReferenceInExports: a reference is in no picture that an export makes,
// unless it is asked for by name.
func TestReferenceInExports(t *testing.T) {
	t.Chdir(t.TempDir())
	copyImages(t, ".", "ball.png")
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}
	for _, tt := range []struct {
		line, file string
		ref        bool
	}{
		{"new a.pxo --size 16x16", "", false},
		{"layer import ball.png ref --reference --pixelate 16x16", "", false},
		{"px 15,15 red", "", false},
		{"export a.png", "a.png", false},
		{"export a.gif", "a.gif", false},
		{"export t.gif --timelapse", "t.gif", false},
		{"export sheet.png --sheet row", "sheet.png", false},
		{"export {layer}.png --each-layer", "main.png", false},
		{"export a.webp", "a.webp", false},
		{"export a.jpg --bg #00ff00", "a.jpg", false},
		{"export bg.png --bg #00ff00", "bg.png", false},
		{"export a.ico --sizes 16,32", "a.ico", false},
		{"export only.png --layer ref", "only.png", true},
		{"export only.webp --layer ref", "only.webp", true},
		{"export only.jpg --layer ref --bg #00ff00", "only.jpg", true},
		{"export only.ico --layer ref --sizes 16,32", "only.ico", true},
	} {
		if code := s.sh(tt.line); code != 0 {
			t.Fatalf("%s exited %d:\n%s", tt.line, code, s.out.String())
		}
		if tt.file == "" {
			continue
		}
		data := readFile(t, tt.file)
		if strings.HasSuffix(tt.file, ".ico") {
			// The first image of the icon, a PNG.
			data = data[binary.LittleEndian.Uint32(data[6+12:]):]
		}
		im, err := importer.ReadImage(tt.file, data, true)
		if err != nil {
			t.Fatal(err)
		}
		for i, f := range im.Frames {
			// Nothing else is drawn there: it is clear, or the green of --bg,
			// which a JPEG keeps only nearly.
			p := f.Pix[0]
			green := p.G > 250 && p.R < 5 && p.B < 5
			if got := p.A != 0 && !green; got != tt.ref {
				t.Errorf("%s: frame %d has the reference: %v", tt.line, i, got)
			}
		}
	}
	if _, err := os.Stat("ref.png"); err == nil {
		t.Error("--each-layer wrote the reference")
	}
}
