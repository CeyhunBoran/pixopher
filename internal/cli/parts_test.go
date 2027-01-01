package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// TestPartsTranscript drives parts end to end: part add from stdin and as
// one token, part save from the canvas and another layer, part list and
// show, stamp with flip, rot, align and --opaque, stamp under symmetry and
// with --no-sym, a part block in a run script, the error codes, part rm
// and undo.
func TestPartsTranscript(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}

	s.sh("new face.pxo --size 16x12 --json")

	// A 3x2 eye from stdin, and a 1-wide drop as one token.
	s.in = "ow.\noob\n"
	s.run("part add eye", "part", "add", "eye")
	s.sh("part add drop n,b,s --json")
	s.sh("part list")
	s.sh("part list --json")
	s.sh("part show eye --legend")
	s.sh("part show eye --json")

	// Stamp the eye and its flipped twin, a rotated drop centered on a
	// point, and a drop standing on the bottom row.
	s.sh("stamp eye 3,3 --json")
	s.sh("stamp eye 10,3 --flip h")
	s.sh("stamp drop 8,8 --rot 90 --align c --json")
	s.sh("stamp drop 1,11 --align bc")
	s.sh("show")

	// Save a rect of the canvas, then stamp it back flipped with --opaque.
	s.sh("part save eyes 3,3 10,2 --json")
	s.sh("stamp eyes 3,6 --flip v --opaque")
	s.sh("show")

	// Under symmetry one stamp draws both sides; --no-sym draws one.
	s.sh("sym x")
	s.sh("stamp eye 1,9 --json")
	s.sh("stamp drop 0,0 --no-sym")
	s.sh("show")
	s.sh("log --limit 4")

	// Errors name their argument and write nothing.
	s.sh("stamp nose 1,1 --json")
	s.sh("stamp ey 1,1")
	s.sh("stamp eye 1,1 --rot 45 --json")
	s.sh("part add eye o --json")
	s.sh("part add bad-name o")
	s.sh("part add ragged oo,o --json")
	s.sh("part add hole o_o --json")
	s.sh("part add odd oq --json")
	s.sh("part save cut 14,0 4,4 --json")
	s.sh("part save cut 0,0 --layer 3 --json")
	s.sh("part show nose")
	s.sh("part rm nose --json")

	// A part block in a run script, stamped in the same run.
	script := "--- the mouth\n" +
		"part add mouth <<\n" +
		"  o..o\n" +
		"  .oo.\n" +
		">>\n" +
		"stamp mouth 8,10 --align c --no-sym\n"
	if err := os.WriteFile("mouth.pxs", []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	s.out.WriteString("$ cat mouth.pxs\n" + script + "\n")
	s.sh("run mouth.pxs --json")
	s.sh("part list")
	s.sh("show")

	// Removing a part keeps what was stamped with it; undo brings it back.
	s.sh("part rm eye --json")
	s.sh("part list")
	s.sh("undo --json")
	s.sh("part list")
	s.sh("undo")
	s.sh("part list")
	s.sh("show")

	golden.Check(t, filepath.Join(testdata, "parts.golden"), []byte(s.out.String()))
}

// TestSharedTranscript: parts and colors from other documents. A document that
// is only read never becomes the one that is changed.
func TestSharedTranscript(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	house := readFile(t, filepath.Join("..", "..", "testdata", "house.pxo"))
	t.Chdir(t.TempDir())
	if err := os.Mkdir("shared", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("shared", "house.pxo"), house, 0o644); err != nil {
		t.Fatal(err)
	}
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}
	for _, l := range []string{
		"new hut.pxo --size 16x12",
		"stamp shared/house.pxo:door 1,3",
		"stamp shared/house.pxo:door 9,3 --flip h --add-colors --json",
		"show",
		"part list",
		"part import shared/house.pxo:door",
		"part import shared/house.pxo:lamp --name torch --add-colors",
		"part import shared/house.pxo:lamp --name torch",
		"part list",
		"part list --json",
		"anchor list",
		"data list",
		"part sync shared/house.pxo --json",
		"palette set wood #ff0000 -f shared/house.pxo",
		"palette sync shared/house.pxo",
		"palette sync hut.pxo shared/house.pxo --json",
		"palette list",
		"log",
		"stamp shared/house.pxo:dor 1,1 --json",
		"stamp shared/barn.pxo:door 1,1",
		"stamp shared/house.pxo 1,1",
		"part import door",
		"palette sync shared/house.gpl",
		"palette sync",
	} {
		s.sh(l)
	}
	if got := readFile(t, filepath.Join("shared", "house.pxo")); len(got) != len(house) {
		t.Errorf("the shared document is\n%s", got)
	}
	golden.Check(t, filepath.Join(testdata, "shared.golden"), []byte(s.out.String()))
}
