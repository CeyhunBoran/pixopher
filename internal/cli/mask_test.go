package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// TestMaskTranscript drives --mask end to end: a masked rect, fill and
// dither, the mask in a run script and in the log, the error codes with
// their hints and argument names, --dry-run, and undo.
func TestMaskTranscript(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}

	s.sh("new face.pxo --size 12x8")
	s.sh("region set head 2,1 8,6")
	s.sh("region set eye 3,2 2,2")
	s.sh("anchor set nose 6,4")

	// The rect is far bigger than the head; only the head is painted.
	s.sh("rect 0,0 12,8 blue --mask %head --json")
	s.sh("show")
	s.sh("log --limit 1")

	// A fill is walled in by the mask, and a dry run reports without writing.
	s.sh("fill 3,2 red --mask %eye --dry-run --json")
	s.sh("fill 3,2 red --mask %eye")
	s.sh("fill 0,0 red --mask %eye --json")
	s.sh("show")

	// A mask lasts one call of a script, and a bad mask names its line.
	script := "px 0,0 ink --mask %eye\n" +
		"px 4,2 ink --mask %eye\n" +
		"px 11,7 ink\n" +
		"dither 0,0 12,8 sky ice --level 0.5 --mask %eye\n" +
		"px 5,5 ink --mask %head.top\n"
	if err := os.WriteFile("m.pxs", []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	s.out.WriteString("$ cat m.pxs\n" + script + "\n")
	s.sh("run m.pxs --json")
	s.sh("run m.pxs --continue-on-error --json")
	s.sh("show")
	s.sh("log --limit 1")

	// Errors write nothing.
	s.sh("rect 0,0 2,2 ink --mask %hed --json")
	s.sh("rect 0,0 2,2 ink --mask @nose --json")
	s.sh("rect 0,0 2,2 ink --mask %head.center --json")
	s.sh("rect 0,0 2,2 ink --mask nope --json")
	s.sh("rect 0,0 2,2 ink --mask head --json")
	s.sh("rect 0,0 2,2 ink --mask 3 --json")
	s.sh("palette add k #ff0000 --mask %head")
	s.sh("region set x 0,0 1,1 --mask %head")
	s.sh("show --mask %head")

	s.sh("undo")
	s.sh("show")

	golden.Check(t, filepath.Join(testdata, "mask.golden"), []byte(s.out.String()))
}
