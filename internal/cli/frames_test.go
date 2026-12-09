package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// TestFramesTranscript drives frames and tags end to end: adding, copying
// and moving frames, the active frame as the target of drawing and reading,
// --layer and --frame on one call, tags and tag: references, a run script
// with @set frame=tag:, the error codes, and undo.
func TestFramesTranscript(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}

	s.sh("new walk.pxo --size 6x4 --json")
	s.sh("px 0,0 o 1,0 o")
	s.sh("frame add --dup --json")
	s.sh("frame use 1 --json")
	s.sh("px 2,1 r")
	s.sh("show")
	s.sh("frame add --after 0 --dup")
	s.sh("frame duration 2 250")
	s.sh("tag add idle 0-1")
	s.sh("tag add run 2 --dir pingpong --json")
	s.sh("tag list")
	s.sh("tag list --json")
	s.sh("info")
	s.sh("info --json")

	// Move frames: tags, the active frame and the pixels follow.
	s.sh("frame mv 2 0 --json")
	s.sh("tag list")
	s.sh("show")
	s.sh("frame use tag:run")
	s.sh("show")
	s.sh("layer add top")
	s.sh("px 5,3 b --layer top --frame 0")
	s.sh("px 4,3 b --frame tag:idle")
	s.sh("show")
	s.sh("frame use 0")
	s.sh("show")

	script := "--- second frame\n" +
		"@set frame=tag:run\n" +
		"px 3,3 w\n" +
		"frame rm 0\n" +
		"px 3,2 w\n"
	if err := os.WriteFile("anim.pxs", []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	s.out.WriteString("$ cat anim.pxs\n" + script + "\n")
	s.sh("run anim.pxs --json")
	s.sh("tag list")
	s.sh("info")
	s.sh("log --limit 1")

	// Errors name their argument and write nothing.
	s.sh("frame add --after 9 --json")
	s.sh("frame rm 7 --json")
	s.sh("frame mv 0 9 --json")
	s.sh("frame use tag:nope --json")
	s.sh("frame duration 0 0 --json")
	s.sh("tag add idle 0-1 --json")
	s.sh("tag add bad 2-1 --json")
	s.sh("tag add far 0-9 --json")
	s.sh("tag rm nope --json")
	s.sh("px 0,0 o --frame 9 --json")
	s.sh("px 0,0 o --layer nope --json")

	// Undo walks back through the structural steps.
	s.sh("undo")
	s.sh("undo")
	s.sh("info")
	s.sh("redo")
	s.sh("tag list")

	golden.Check(t, filepath.Join(testdata, "frames.golden"), []byte(s.out.String()))
}

// TestCelsTranscript drives linked cels and layer merge end to end: a
// background layer shared by every frame, drawing through the link,
// unlinking, moving linked layers and frames, merge, the error codes and
// undo of all of it.
func TestCelsTranscript(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}

	s.sh("new bob.pxo --size 6x3 --json")
	s.sh("rect 0,2 6,1 g")
	s.sh("frame add")
	s.sh("frame add")
	s.sh("layer add hero")
	s.sh("layer use hero")
	s.sh("px 1,0 o --frame 0")
	s.sh("px 2,0 o --frame 1")
	s.sh("px 3,0 o --frame 2")
	s.sh("cel link main 1-2 0 --json")
	s.sh("frame use 2")
	s.sh("layer use main")
	s.sh("show")
	s.sh("px 0,0 r")
	s.sh("frame use 0")
	s.sh("show")
	s.sh("info --json")
	s.sh("cel link main all 0")
	s.sh("cel unlink main 2 --json")
	s.sh("px 5,0 r --frame 2")
	s.sh("frame use 1")
	s.sh("show")
	s.sh("frame use 2")
	s.sh("show")

	// Moving things that hold links gives the cels their own pixels.
	s.sh("layer mv main 1 --json")
	s.sh("frame mv 0 2")
	s.sh("layer merge main --json")
	s.sh("frame use 0")
	s.sh("show")
	s.sh("frame use 2")
	s.sh("show")
	s.sh("info")

	s.sh("cel link main 9 0 --json")
	s.sh("cel link hero 1 5 --json")
	s.sh("cel link nope 1 0 --json")
	s.sh("layer merge hero --json")

	s.sh("undo")
	s.sh("undo")
	s.sh("undo")
	s.sh("info")
	s.sh("redo")
	s.sh("redo")
	s.sh("redo")
	s.sh("info")

	golden.Check(t, filepath.Join(testdata, "cels.golden"), []byte(s.out.String()))
}
