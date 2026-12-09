package cli

import (
	"path/filepath"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// TestLintTranscript drives lint end to end: findings in both forms, the
// exit codes of --fail-on (5, with the findings on stdout, or in the error
// envelope with --json, D111), rule selection, [lint] disable and the
// usage errors. checkContract runs on every line.
func TestLintTranscript(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}

	s.sh("new hero.pxo --size 7x5 --palette none")
	s.sh("palette add s #e0a080 skin")
	s.sh("palette add k #905040 skin_dark")
	s.sh("fill 0,0 s")
	s.sh("px 3,2 k")
	s.sh("px 6,4 #00ff00")
	s.sh("lint")
	s.sh("lint --json")
	s.sh("lint --rule orphan-pixel --json")
	s.sh("lint --layer main --frame 0")

	// --fail-on: exit 5 when something is that serious, and 0 when not.
	s.sh("lint --fail-on error")
	s.sh("lint --fail-on warn")
	s.sh("lint --fail-on warn --json")
	s.sh("lint --fail-on info --rule off-palette --json")
	s.sh("lint --fail-on warn --rule unused-color")

	// The usage errors.
	s.sh("lint --rule nope --json")
	s.sh("lint --layer main --composite --json")
	s.sh("lint --fail-on fatal --json")
	s.sh("lint --layer nope --json")
	s.sh("lint --frame 4 --json")

	// Lint reads and never writes: rev stays where it was.
	s.sh("info --json")

	golden.Check(t, filepath.Join(testdata, "lint.golden"), []byte(s.out.String()))
}
