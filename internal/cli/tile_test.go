package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/fx"
	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/guide"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// TestTileTranscript walks through tile mode and tileset autotile.
func TestTileTranscript(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}
	for _, l := range []string{
		"new wall.pxo --size 8x8 --tile xy",
		"new bad.pxo --size 8x8 --tile z",
		"rect 5,5 5,5 red --file wall.pxo",
		"show --file wall.pxo",
		"info --file wall.pxo",
		"info --json --file wall.pxo",
		"rect 0,0 3,8 ink --file wall.pxo",
		"rect 3,0 3,8 red --file wall.pxo",
		"rect 6,0 2,8 yellow --file wall.pxo",
		"lint --rule seam --file wall.pxo",
		"lint --rule seam --json --file wall.pxo",
		"tile x --file wall.pxo",
		"diff 0 --file wall.pxo",
		"tile off --file wall.pxo --json",
		"tile z --file wall.pxo",
		"new odd.pxo --size 10x8 --tile xy",
		"dither 0,0 10,8 red blue --level 0.3 --file odd.pxo",
		"dither 0,0 10,8 red blue --level 0.3 --pattern bayer2 --file odd.pxo --json",
		"px 8,0 red --file wall.pxo",

		"new path.pxo --size 20x4",
		"use path.pxo",
		"tileset autotile main -o tiles.pxo",
		"rect 1,1 2,2 red",
		"rect 5,0 2,4 coral",
		"rect 8,1 4,2 yellow",
		"tileset autotile main -o tiles.pxo --dry-run",
		"tileset autotile main -o tiles.pxo --template wang16 --json",
		"rect 12,0 4,4 green",
		"rect 16,0 4,4 blue",
		"ramp gen moss #4a7a3a",
		"tileset autotile main -o tiles.pxo --template wang16",
		"tileset autotile main -o tiles.pxo --template wang16 --force",
		"show --file tiles.pxo",
		"info --json --file tiles.pxo",
		"tileset autotile 0 -o blob.pxo",
		"show --file blob.pxo",
		"log --file blob.pxo",
		"info --file blob.pxo",
		"tileset autotile main -o map.pxo --preview maps/map.png",
		"tileset autotile main -o map.pxo --preview maps/other.png",
		"tileset autotile main -o dry.pxo --preview maps/dry.png --dry-run --json --template wang16",
		"tileset autotile main -o no.pxo --preview map.gif",
		"tileset autotile main",
		"tileset autotile main -o tiles.png",
		"tileset autotile main -o path.pxo --force",
		"tileset autotile nope -o x.pxo",
		"tileset autotile main -o x.pxo --frame 3",
		"tileset autotile main -o x.pxo --template blob",
		"tileset autotile",
		"tileset",
		"tileset nope",
		"resize 21x4",
		"tileset autotile main -o x.pxo",
		"resize 1020x4",
		"tileset autotile main -o x.pxo",
	} {
		s.sh(l)
	}
	golden.Check(t, filepath.Join(testdata, "tile.golden"), []byte(s.out.String()))
	// Not in the golden file: the reason is worded by the system.
	s.sh("resize 20x4")
	s.out.Reset()
	if code := s.sh("tileset autotile main -o no/tiles.pxo"); code != 4 || !strings.Contains(s.out.String(), "error[io]: ") {
		t.Errorf("a sheet in a directory that isn't there: exit %d\n%s", code, s.out.String())
	}
	for path, there := range map[string]bool{"maps/map.png": true, "maps/other.png": false, "maps/dry.png": false, "dry.pxo": false, "no.pxo": false, "no": false} {
		if _, err := os.Stat(path); (err == nil) != there {
			t.Errorf("%s: %v", path, err)
		}
	}
}

// TestGuideTerrain: the five tiles that the guide draws fit together, and one
// wrong pixel in them is found.
func TestGuideTerrain(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	text, _ := guide.Topic("tiles")
	_, script, ok := strings.Cut(text, `-m "five grass tiles" <<'EOF'`+"\n")
	script, _, end := strings.Cut(script, "\nEOF\n")
	if !ok || !end {
		t.Fatal("the guide has no script for the grass")
	}
	if err := os.WriteFile("grass.txt", []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}
	for _, l := range []string{"new grass.pxo --size 80x16", "use grass.pxo", "run grass.txt"} {
		if s.sh(l) != 0 {
			t.Fatal(s.out.String())
		}
	}
	for _, template := range fx.AutotileTemplates {
		if got := s.last("tileset autotile grass -o " + template + ".pxo --preview " + template + ".png --template " + template); !strings.Contains(got, `"warnings":[]`) {
			t.Errorf("%s: %s", template, got)
		}
	}
	golden.Check(t, filepath.Join(testdata, "autotile-map.png"), readFile(t, "blob47.png"))

	s.sh("px 55,8 lime 56,8 lime") // the middle of the cross
	want(t, s.last("tileset autotile grass -o x.pxo --dry-run"),
		"the column and cross tiles don't fit in the middle, where left and right halves meet: 1 of 16 rows differ, first green at 23,8 and lime at 55,8",
		"the cross and fill tiles don't fit in the middle, where left and right halves meet: 1 of 16 rows differ, first lime at 55,8 and green at 71,8")
	s.sh("undo")
	s.sh("px 63,8 lime") // its right edge
	want(t, s.last("tileset autotile grass -o x.pxo --dry-run"),
		`"warnings":["the row and cross tiles don't fit at the right edge: 1 of 16 rows differ, first green at 47,8 and lime at 63,8"]`)
	s.sh("undo")
	s.sh("rect 64,0 4,16 ink") // from dark to light across the fill
	s.sh("rect 76,0 4,16 white")
	want(t, s.last("tileset autotile grass -o x.pxo --dry-run"), "the fill tile doesn't fit beside itself, at 79,0: ")
}

// TestAutotileKeepsDisabledRules: the sheet has silhouette-noise off besides
// what is off in the first document, which stays as it is.
func TestAutotileKeepsDisabledRules(t *testing.T) {
	for off, after := range map[string]string{
		"":                         `["silhouette-noise"]`,
		"unused-color":             `["silhouette-noise","unused-color"]`,
		"banding,unused-color":     `["banding","silhouette-noise","unused-color"]`,
		"banding,silhouette-noise": `["banding","silhouette-noise"]`,
	} {
		t.Run(off, func(t *testing.T) {
			t.Chdir(t.TempDir())
			s := &session{t: t, env: map[string]string{}, ops: ops.Default}
			s.sh("new a.pxo --size 20x4")
			s.sh("use a.pxo")
			s.sh("rect 0,0 20,4 red")
			if off != "" {
				s.sh("lint config disable " + off)
			}
			before := readFile(t, "a.pxo")
			s.sh("tileset autotile main -o b.pxo")
			if !bytes.Equal(before, readFile(t, "a.pxo")) {
				t.Error("the document with the five tiles changed")
			}
			want(t, s.last("lint --file b.pxo"), `"disabled":`+after)
			// A preview that can't be written leaves no sheet.
			if code := s.sh("tileset autotile main -o no.pxo --preview b.pxo/map.png"); code != 4 {
				t.Errorf("a preview below a file: exit %d", code)
			}
			if out := s.out.String(); !strings.Contains(out, "can't write the preview b.pxo/map.png: ") || strings.Contains(out, ".preview-") {
				t.Errorf("the error: %s", out)
			}
			// And a sheet that can't be made leaves no directory for the preview.
			if code := s.sh("tileset autotile main -o b.pxo --preview new/map.png"); code != 2 {
				t.Errorf("a sheet that is there: exit %d", code)
			}
			if _, err := os.Stat("new"); err == nil {
				t.Error("a directory was made for no preview")
			}
			if _, err := os.Stat("no.pxo"); err == nil {
				t.Error("the sheet was made without its preview")
			}
		})
	}
}
