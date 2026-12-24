package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// TestDiffTranscript drives diff end to end: the default (the state before
// the latest transaction), a rev, another file in its one-file and two-file
// forms, --grid and --composite, undo and a run of several steps, and the
// errors. checkContract runs on every line.
func TestDiffTranscript(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}

	s.sh("new hero.pxo --size 6x4 --palette none")
	s.sh("palette add o #1a1c2c ink")
	s.sh("palette add r #b13e53 red")
	s.sh("diff")
	s.sh("px 1,1 o 2,1 o")
	s.sh("rect 0,0 3,2 r")
	s.sh("diff")
	s.sh("diff --json")
	s.sh("diff --grid")
	s.sh("diff --grid --json")
	s.sh("diff 2")
	s.sh("diff 2 --json")
	s.sh("diff 0 --grid")
	s.sh("diff 4")
	s.sh("diff 4 --json")

	// A rev of another view of the document.
	s.sh("layer add shine")
	s.sh("px 5,3 o --layer shine")
	s.sh("diff 4 --composite")
	s.sh("diff 4 --layer shine --json")
	s.sh("diff 4")

	// A run of several steps is one transaction: the default goes back to
	// before all of it. Undo is a transaction of its own.
	s.in = "px 4,0 r\n--- step\npx 4,1 r\n"
	s.sh("run -")
	s.sh("diff --grid")
	s.sh("undo")
	s.sh("diff")
	s.sh("diff 9 --json")

	// Another file, in the three ways to name it. A copy is the base.
	data, err := os.ReadFile("hero.pxo")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("old.pxo", data, 0o644); err != nil {
		t.Fatal(err)
	}
	s.sh("use hero.pxo")
	s.sh("px 3,3 r")
	s.sh("diff old.pxo")
	s.sh("diff old.pxo --json")
	s.sh("diff -f hero.pxo old.pxo --grid")
	s.sh("diff hero.pxo old.pxo")
	s.env["PIXOPHER_FILE"] = "hero.pxo"
	s.sh("diff old.pxo")
	delete(s.env, "PIXOPHER_FILE")

	// Errors: a rev above the document's, no such file, a bad layer, and a
	// document with no log, which can't go back.
	s.sh("diff 99 --json")
	s.sh("diff missing.pxo --json")
	s.sh("diff --layer nope --json")
	s.sh("diff 1 2 --json")
	if err := os.Remove("hero.pxo.log"); err != nil {
		t.Fatal(err)
	}
	s.sh("diff --json")
	s.sh("diff 3 --json")
	s.sh("diff old.pxo")
	s.sh("diff 9")

	golden.Check(t, filepath.Join(testdata, "diff.golden"), []byte(s.out.String()))
}

// TestDiffCheckpoint: diff takes the name of a checkpoint, as restore does. A
// name that ends in .pxo is the file of that name when there is one.
func TestDiffCheckpoint(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}
	s.sh("new hero.pxo --size 6x4")
	s.sh("diff base")
	s.sh("px 1,1 ink")
	s.sh("checkpoint base")
	s.sh("checkpoint hero.pxo old.pxo")
	s.sh("px 2,1 red")
	s.sh("diff base")
	s.sh("diff hero.pxo base --json")
	s.sh("diff old.pxo")
	s.sh("new old.pxo --size 6x4")
	s.sh("diff hero.pxo old.pxo")
	s.sh("checkpoint hero.pxo base") // it moves
	s.sh("diff hero.pxo base")
	s.sh("diff hero.pxo bsae --json")
	golden.Check(t, filepath.Join(testdata, "diff_checkpoint.golden"), []byte(s.out.String()))
}

// TestSuggestions: a misspelled flag, command or command of a group gets a hint
// with the closest one, on every way a command line is read.
func TestSuggestions(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}
	s.sh("new hero.pxo --size 6x4")
	for _, line := range []string{
		"ramp gne gem red", "ramp gne --json", "rext 1,1 2,2 ink", "palette lst", "lint fxi", "lint hero.pxo fxi", "lint zzz", "ramp zzz", "zzz",
		"layer list", "frame ls", "layer list --json",
		"anim wave sword -f hero.pxo", "ramp list -f hero.pxo", "ramp -f hero.pxo list --json", "palette lod db16 --remap --json", "tileset autotil grass -o a.pxo",
		"palette --dry-run lst", "ramp -- gne", "rext -f hero.pxo", "ramp -f hero.pxo", "ramp --jsno", "ramp --json=x",
		"rect 1,1 2,2 ink --fill", "ramp gen gem red --step 3", "lint --alframes", "undo --stp", "version --jsno", "rect 1,1 2,2 ink -q",
		"export a.png --scael 2", "look -zoom 4",
		"undo --all", "undo --ayn", "lint --fix", "rect 1,1 2,2 ink --filled", "highlight --region-light %face=left", "outline --region-lights none",
	} {
		s.sh(line)
	}
	s.in = "ramp gen gem red --setps 3\n"
	s.sh("run -")
	golden.Check(t, filepath.Join(testdata, "suggestions.golden"), []byte(s.out.String()))
}
