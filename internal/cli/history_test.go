package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// TestHistoryTranscript is the M1 done-when flow: new, draw with the
// built-in ops, then undo back to the empty canvas, with log, redo and the
// history errors along the way.
func TestHistoryTranscript(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}

	s.sh("new hero.pxo --size 8x8 --palette none --json")
	fresh, err := os.ReadFile("hero.pxo")
	if err != nil {
		t.Fatal(err)
	}
	s.sh("undo --json")
	s.sh("rect 1,1 4,4 #ef7d57 --json")
	s.run("px 2,2 #1a1c2c 3,2 #1a1c2c --json -m 'the eyes'", "px", "2,2", "#1a1c2c", "3,2", "#1a1c2c", "--json", "-m", "the eyes")
	s.sh("line 0,7 7,7 #38b764 --as bot --json")
	s.sh("fill 6,0 #29366f --json")
	s.sh("show --grid --json")
	s.sh("export hero.png --scale 8 --json")
	s.sh("log")
	s.sh("log --limit 2 --json")

	// cli's undo skips bot's line. The line added a palette entry after the
	// px step, but undo only checks the entries a step changed, so
	// the px step can be undone. Once bot recolors the px step's own entry,
	// it conflicts.
	s.sh("undo --json")
	s.sh("undo 0")
	s.sh("undo 2 --dry-run")
	s.sh("palette set b #5d275d --as bot --json")
	s.sh("undo 2")
	s.sh("undo --json")
	s.sh("undo --any --as bot --json")
	s.sh("log")
	s.sh("redo --as bot")
	s.sh("redo 3 --json")
	s.sh("redo --json")
	s.sh("undo --any --step --expect-rev 1")
	s.sh("undo 6 --any")
	s.sh("log --limit -1")
	s.sh("undo --help")

	// Undo everything: the document is the fresh one again, apart from rev.
	s.sh("undo 5 --any --json")
	s.sh("show --grid")
	s.sh("log --limit 3")

	golden.Check(t, filepath.Join(testdata, "history.golden"), []byte(s.out.String()))
	data, err := os.ReadFile("hero.pxo.log")
	if err != nil {
		t.Fatal(err)
	}
	golden.Check(t, filepath.Join(testdata, "history.hero.pxo.log"), data)
	got, err := os.ReadFile("hero.pxo")
	if err != nil {
		t.Fatal(err)
	}
	strip := func(b []byte) string {
		var out []string
		for l := range strings.Lines(string(b)) {
			if !strings.HasPrefix(l, "rev = ") {
				out = append(out, l)
			}
		}
		return strings.Join(out, "")
	}
	if strip(got) != strip(fresh) {
		t.Fatalf("after undoing everything:\n%s\nwant:\n%s", got, fresh)
	}
}

// TestCheckpointRestoreTranscript: checkpoint names a rev, restore brings
// the document back to it (or to a rev) as one step that undo takes back,
// and log, --json and the errors say so.
func TestCheckpointRestoreTranscript(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}

	s.sh("new hero.pxo --size 6x6 --palette none --json")
	s.sh("rect 0,0 3,3 #ef7d57")
	s.run("checkpoint 'before eyes' -m 'body done'", "checkpoint", "before eyes", "-m", "body done")
	s.sh("layer add eyes")
	s.sh("layer use eyes")
	s.sh("px 1,1 #1a1c2c 4,1 #1a1c2c")
	s.sh("resize 8x4")
	s.sh("log")
	s.run("restore 'before eyes' --dry-run --json", "restore", "before eyes", "--dry-run", "--json")
	s.run("restore 'before eyes' --json", "restore", "before eyes", "--json")
	s.sh("show --grid")
	s.sh("info --json")
	s.sh("undo")
	s.sh("show --grid")
	s.sh("restore 0")
	s.sh("restore 0")
	s.sh("log --limit 3 --json")
	s.sh("restore 99")
	s.sh("restore later")
	s.sh("checkpoint 7")
	s.run("checkpoint ''", "checkpoint", "")
	s.run("checkpoint 'before eyes' --json", "checkpoint", "before eyes", "--json")
	s.sh("restore --help")

	// diff skips a checkpoint, which changes nothing, as it skips view
	// changes.
	s.sh("px 5,5 #1a1c2c")
	s.sh("checkpoint dot")
	s.sh("diff --json")

	golden.Check(t, filepath.Join(testdata, "checkpoint.golden"), []byte(s.out.String()))
}

// TestLogIsPrintableAndNamesGaps: what a log says can't reach the terminal as control
// characters, and an entry missing in the middle is warned about.
func TestLogIsPrintableAndNamesGaps(t *testing.T) {
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}
	for _, l := range []string{"new a.pxo --size 8x8", "px a.pxo 1,1 ink", "px a.pxo 2,1 ink", "px a.pxo 3,1 ink"} {
		if s.sh(l) != 0 {
			t.Fatal(s.out.String())
		}
	}
	data, err := os.ReadFile("a.pxo.log")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitAfter(string(data), "\n")
	lines[2] = strings.Replace(lines[2], `"author":"cli"`, `"author":"\u001b[2Jx\u009b","msg":"caf\u00e9\u0007"`, 1)
	if err := os.WriteFile("a.pxo.log", []byte("\ufeff"+lines[0]+lines[2]), 0o644); err != nil {
		t.Fatal(err)
	}
	s.out.Reset()
	s.sh("log a.pxo")
	out := s.out.String()
	for _, want := range []string{`\x1b[2Jx\u009b`, `café\a`, "no entry for rev 2"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if strings.ContainsAny(out, "\x1b\a\u009b") {
		t.Errorf("control characters in %q", out)
	}
	s.out.Reset()
	s.sh("restore a.pxo 0")
	if !strings.Contains(s.out.String(), "the oldest rev it reaches is 2") {
		t.Error(s.out.String())
	}
}
