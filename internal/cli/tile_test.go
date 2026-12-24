package cli

import (
	"path/filepath"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/golden"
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
		"tileset autotile main",
		"tileset autotile main -o tiles.png",
		"tileset autotile main -o path.pxo --force",
		"tileset autotile main -o no/tiles.pxo",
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
}
