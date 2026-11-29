package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// TestMarkersTranscript drives regions and anchors end to end: region and
// anchor set, list and rm, references in drawing, observation and flag
// arguments, a run script that names a region and draws with it in the
// same run, the logged lines that keep the references, the error codes,
// and undo.
func TestMarkersTranscript(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}

	s.sh("new face.pxo --size 12x10 --json")
	s.sh("region list")
	s.sh("anchor list --json")

	// Name the head, then an eye and the mouth inside it by reference.
	s.sh("region set head 2,1 8,8 --json")
	s.sh("anchor set eye_l %head.tl+2,3")
	s.sh("anchor set mouth %head.bottom+0,-2 --json")
	s.sh("region list")
	s.sh("region list --json")
	s.sh("anchor list")
	s.sh("anchor list --json")
	s.sh("info")

	// Draw with references: a ring in the head, the eye with its mirror
	// twin, a mouth two pixels wide, then shade the lower half.
	s.sh("ellipse %head.center 4,4 n --outline --json")
	s.sh("fill %head.center s")
	s.sh("sym x")
	s.sh("px @eye_l o --json")
	s.sh("rect @mouth-1,0 2,1 r --no-sym")
	s.sh("region set jaw %head.left 8,4")
	s.sh("replace s n --region %jaw --json")
	s.sh("show --region %head --rulers")
	s.sh("get @eye_l --json")
	s.sh("log --limit 5")

	// Errors name their argument and write nothing.
	s.sh("px @eye o --json")
	s.sh("rect %haed o")
	s.sh("px %head o --json")
	s.sh("rect @mouth o --json")
	s.sh("px @mouth.top o --json")
	s.sh("region set big 4,4 10,10 --json")
	s.sh("anchor set nose 1,1 --frame 0 --json")
	s.sh("anchor set eye_l 1,1 --frame 3 --json")
	s.sh("region rm nose")
	s.sh("anchor rm nose --json")

	// A region named and used in one run; the log keeps the names.
	script := "--- the hat\n" +
		"region set hat %head.tl+0,-1 8,2\n" +
		"rect %hat b --no-sym\n" +
		"anchor set feather %hat.tr\n" +
		"px @feather+0,1 w --no-sym\n"
	if err := os.WriteFile("hat.pxs", []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	s.out.WriteString("$ cat hat.pxs\n" + script + "\n")
	s.sh("run hat.pxs --json")
	s.sh("log --limit 1")
	s.sh("show")

	// Removing markers keeps the pixels; undo brings them back.
	s.sh("region rm hat --json")
	s.sh("anchor rm feather")
	s.sh("region list")
	s.sh("undo")
	s.sh("anchor list")
	s.sh("undo --json")
	s.sh("region list")

	golden.Check(t, filepath.Join(testdata, "markers.golden"), []byte(s.out.String()))
}
