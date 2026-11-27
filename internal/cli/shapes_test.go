package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// TestShapesTranscript drives ellipse, circle, poly, polyline, gradient and
// dither end to end: half-pixel centers and vertices, points before a
// color, the minimum point count, ramp and level errors, a run script with
// every shape, the canonical log lines, and undo.
func TestShapesTranscript(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}

	s.sh("new pond.pxo --size 24x16 --json")
	s.sh("circle 4.5,4.5 3 ink --outline --json")
	s.sh("circle 12,4 3 warm+1")
	s.sh("ellipse 18.5,4 4,3 green --json")
	s.sh("poly 1,15 6.5,9.5 12,15 blue:1 --json")
	s.sh("polyline 13,15 16,9 19,12 23,8 ink --json")
	s.sh("show")

	// Errors: too few points, a missing color, a bad center, a bad radius,
	// a .5 in polyline (whole pixels only), a bad level and an unknown
	// ramp, each naming its argument.
	s.sh("polyline 1,1 ink --json")
	s.sh("polyline 1,1 2,2")
	s.sh("poly 0,0 4,4 ink --json")
	s.sh("circle 4.25,4 2 ink --json")
	s.sh("circle 4,4 0 ink")
	s.sh("polyline 1,2 5,1.5 ink --json")
	s.sh("dither 0,0 4,4 ink . --level 2 --json")
	s.sh("gradient 0,0 4,4 wram --json")

	// Every shape in one run script; the log keeps canonical lines.
	script := "--- sky\n" +
		"gradient 0,0 24,16 blue --dir up --dither bayer4\n" +
		"--- ground\n" +
		"dither 0,12 24,4 green green+1 --pattern checker --level 0.50\n" +
		"ellipse 12,13 8,2 green:0 --outline\n" +
		"--- sun\n" +
		"circle 19.5,3.5 2 warm:-1\n" +
		"polyline 1,2 5,1 9,2 ink --raw\n"
	if err := os.WriteFile("scene.pxs", []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	s.out.WriteString("$ cat scene.pxs\n" + script + "\n")
	s.sh("run scene.pxs --json")
	s.sh("show")
	s.sh("log --limit 5")
	s.sh("undo --json")
	s.sh("show")

	golden.Check(t, filepath.Join(testdata, "shapes.golden"), []byte(s.out.String()))
}
