package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// TestViewOnlyTransactions covers D150: changes of the active layer and
// frame, solo and onion skin are not what undo, redo and diff mean by "the
// latest transaction", and undo leaves those settings alone.
func TestViewOnlyTransactions(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}

	// text is the document without its rev line.
	text := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for l := range strings.Lines(string(b)) {
			if !strings.HasPrefix(l, "rev = ") {
				out = append(out, l)
			}
		}
		return strings.Join(out, "")
	}
	need := func(name, what string, want bool) {
		t.Helper()
		if got := strings.Contains(text(name), what); got != want {
			t.Errorf("%s contains %q = %v, want %v:\n%s", name, what, got, want, text(name))
		}
	}

	// 1. undo --any reverts the frame add, then the layer add, then the
	// drawing: never the layer switch or the onion skin, which stay.
	s.sh("new a.pxo --size 8x8 --json")
	s.sh("px 1,1 #ef7d57 --json -m the-drawing")
	s.sh("layer add top --json")
	s.sh("layer use top --json")
	s.sh("frame add --json")
	s.sh("onion on --json")
	s.sh("undo --any --json") // the frame add
	need("a.pxo", "[[frames]]\nduration_ms = 100\n\n[[frames]]", false)
	need("a.pxo", `active_layer = "top"`, true)
	need("a.pxo", "onion_before = 1", true)
	need("a.pxo", "[[cels]]", true)
	s.sh("undo --any --json") // the layer add; the active layer falls back
	s.sh("undo --any --json") // the drawing
	need("a.pxo", "[[cels]]", false)
	need("a.pxo", "onion_before = 1", true)
	s.sh("undo --any --json") // only view changes left: no_history, with a hint
	s.sh("log --limit 6")

	// 2. The redo stack survives a view change.
	s.sh("new b.pxo --size 8x8 --json")
	s.sh("px 1,1 #ef7d57 -f b.pxo --json")
	s.sh("layer add top -f b.pxo --json")
	s.sh("undo -f b.pxo --json") // the layer add
	s.sh("undo -f b.pxo --json") // the pixel
	s.sh("layer use main -f b.pxo --json")
	s.sh("redo -f b.pxo --json")
	need("b.pxo", "[[cels]]", true)

	// 3. diff with no argument skips the view change after the batch.
	s.sh("new c.pxo --size 8x8 --json")
	s.sh("frame add -f c.pxo --json")
	s.sh("rect 0,0,3,3 #ef7d57 -f c.pxo --json")
	s.sh("frame use 1 -f c.pxo --json")
	s.sh("diff -f c.pxo --json")

	// 4. Another author's layer use doesn't block undoing an older header step.
	s.sh("new d.pxo --size 8x8 --json")
	s.sh("layer add top -f d.pxo --json")
	s.sh("layer opacity top 128 -f d.pxo --json")
	s.sh("layer use top -f d.pxo --as bot --json")
	s.sh("undo -f d.pxo --json")
	need("d.pxo", "opacity", false)
	need("d.pxo", `active_layer = "top"`, true)

	// 5. Undoing layer rm of the active layer gives the document back, with
	// and without a view change in between.
	for _, between := range []bool{false, true} {
		s.sh("new e.pxo --force --size 8x8 --json")
		s.sh("layer add top -f e.pxo --json")
		s.sh("px 2,2 #ef7d57 --layer top -f e.pxo --json")
		s.sh("layer use top -f e.pxo --json")
		before := text("e.pxo")
		s.sh("layer rm top -f e.pxo --json")
		need("e.pxo", `active_layer`, false)
		if between {
			s.sh("onion on -f e.pxo --as bot --json")
		}
		s.sh("undo -f e.pxo --json")
		want := before
		if between {
			want = strings.Replace(before, "[meta]\n", "[meta]\nonion_before = 1\nonion_after = 1\n", 1)
		}
		if got := text("e.pxo"); !onionOK(got, want, between) {
			t.Errorf("undo of layer rm (view change between: %v) gave\n%s\nwant\n%s", between, got, want)
		}
	}

	// 6. A run that switches layer and draws is one transaction, undone whole.
	s.sh("new f.pxo --size 8x8 --json")
	s.sh("layer add top -f f.pxo --json")
	s.in = "layer use top\nrect 0,0,2,2 #ef7d57\n"
	s.sh("run -f f.pxo --json")
	need("f.pxo", `active_layer = "top"`, true)
	s.sh("undo -f f.pxo --json")
	need("f.pxo", "active_layer", false)
	need("f.pxo", "[[cels]]", false)

	golden.Check(t, filepath.Join(testdata, "view_undo.golden"), []byte(s.out.String()))
}

// onionOK compares the document after an undo with the one expected, ignoring
// where the writer puts the onion lines.
func onionOK(got, want string, between bool) bool {
	if !between {
		return got == want
	}
	strip := func(s string) string {
		var out []string
		for l := range strings.Lines(s) {
			if !strings.HasPrefix(l, "onion_") {
				out = append(out, l)
			}
		}
		return strings.Join(out, "")
	}
	return strings.Contains(got, "onion_before = 1") && strip(got) == strip(want)
}
