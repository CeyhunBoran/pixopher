package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// TestLayersTranscript drives the layer group end to end: adding, using and
// reordering layers, the active layer as the target of drawing and
// reading, info's active marker, layer ops in a run script that keep
// drawing on the right layer, the error codes, and undo.
func TestLayersTranscript(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}

	s.sh("new hero.pxo --size 6x4 --json")
	s.sh("layer add shine --json")
	s.sh("layer add shadow --below main")
	s.sh("info")

	// Draw on each layer in turn; show reads the active one.
	s.sh("px 0,0 o 1,0 o")
	s.sh("layer use shine --json")
	s.sh("px 2,1 w 3,1 w")
	s.sh("show")
	s.sh("layer use main")
	s.sh("show")
	s.sh("info --json")

	// Reorder, copy, rename: the pixels travel with their layer.
	s.sh("layer mv shine 0 --json")
	s.sh("layer dup main")
	s.sh("layer rename main_copy ghost")
	s.sh("layer opacity ghost 128")
	s.sh("layer blend ghost multiply")
	s.sh("layer hide shadow")
	s.sh("layer lock shine")
	s.sh("info")
	s.sh("info --json")
	s.sh("layer use shine")
	s.sh("px 4,3 r --json")
	s.sh("layer unlock shine")
	s.sh("layer show shadow")

	// A run script keeps drawing on the active layer while layers move.
	script := "--- clean up\n" +
		"layer use ghost\n" +
		"px 5,3 b\n" +
		"layer rm shadow\n" +
		"px 5,2 b\n"
	if err := os.WriteFile("tidy.pxs", []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	s.out.WriteString("$ cat tidy.pxs\n" + script + "\n")
	s.sh("run tidy.pxs --json")
	s.sh("info")
	s.sh("log --limit 2")

	// Errors name their argument and write nothing.
	s.sh("layer add main --json")
	s.sh("layer add 1up --json")
	s.sh("layer add x --below nope --json")
	s.sh("layer rm nope --json")
	s.sh("layer rm main_copy --json")
	s.sh("layer mv ghost 9 --json")
	s.sh("layer opacity ghost 300 --json")
	s.sh("layer blend ghost overlay --json")
	s.sh("layer rename ghost main --json")
	s.sh("layer lock ghost")
	s.sh("layer rm ghost --json")
	s.sh("px 0,0 o --json")

	// Undo walks back through the structural steps.
	s.sh("undo")
	s.sh("undo")
	s.sh("undo")
	s.sh("info")
	s.sh("redo")
	s.sh("info")

	golden.Check(t, filepath.Join(testdata, "layers.golden"), []byte(s.out.String()))
}
