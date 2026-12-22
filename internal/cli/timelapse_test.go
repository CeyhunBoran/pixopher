package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// TestTimelapse is the second half of M7's criterion: a timelapse GIF of
// the M2 golden scripts (testdata/character) matches its golden file. The
// captioned one also covers the Spleen font. The transcript has the
// flags' errors.
func TestTimelapse(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}
	s.sh("new hero.pxo --size 32x32")
	for _, name := range characterRuns {
		b, err := os.ReadFile(filepath.Join(testdata, "character", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, b, 0o644); err != nil {
			t.Fatal(err)
		}
		if code := s.sh("run " + name + " -m " + strings.TrimSuffix(strings.SplitN(name, "-", 2)[1], ".pxs")); code != 0 {
			t.Fatalf("run %s exited %d\n%s", name, code, s.out.String())
		}
	}
	gifs := []string{"captions.gif", "per-pixel.gif", "per-tx.gif", "range.gif"}
	s.sh("export --timelapse captions.gif --scale 8 --captions --json")
	s.sh("export --timelapse per-pixel.gif --scale 2 --per-pixel --duration 3s --hold-last 1s")
	s.sh("checkpoint done")
	s.sh("export --timelapse per-tx.gif --per-tx --fps 4 --loop 1 --captions --scale 4")
	s.sh("export --timelapse range.gif --from 2 --to 3 --hold-last 0 --frame 0 --format gif")

	s.sh("export --timelapse out.png")
	s.sh("export --timelapse out.gif --tag idle")
	s.sh("export out.gif --fps 3")
	s.sh("export --timelapse out.gif --per-tx --per-pixel")
	s.sh("export --timelapse out.gif --fps 0")
	s.sh("export --timelapse out.gif --from 4 --to 2")
	s.sh("export --timelapse out.gif --to 9")
	s.sh("export --timelapse out.gif --duration 1h")
	s.sh("export --timelapse out.gif --hold-last soon")
	s.sh("export --timelapse out.gif --frame tag:idle")
	s.sh("export --timelapse out.gif --scale 300")
	s.sh("export --timelapse --out out.gif hero.pxo")
	s.sh("new wide.pxo --size 200x10")
	s.sh("export --timelapse wide.gif -f wide.pxo --scale 64")

	golden.Check(t, filepath.Join(testdata, "timelapse.golden"), []byte(s.out.String()))
	for _, g := range gifs {
		data, err := os.ReadFile(g)
		if err != nil {
			t.Fatal(err)
		}
		golden.Check(t, filepath.Join(testdata, "timelapse", g), data)
	}
}

// TestTimelapsePlaceholders checks that a timelapse fills in its path like
// any other export.
func TestTimelapsePlaceholders(t *testing.T) {
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}
	s.sh("new hero.pxo --size 8x8")
	s.sh("px 1,1 ink")
	for _, c := range []struct{ line, file string }{
		{"export --timelapse out/{name}@{scale}x.gif --scale 2", "out/hero@2x.gif"},
		{"export --timelapse {name}-{frame}-{tag}-{layer}-{variant}.gif", "hero-all-all-composite-default.gif"},
		{"export --timelapse {name}-{frame}.gif --frame 0", "hero-0.gif"},
	} {
		if code := s.sh(c.line); code != 0 {
			t.Errorf("%s: exit %d", c.line, code)
		}
		if _, err := os.Stat(c.file); err != nil {
			t.Errorf("%s did not write %s", c.line, c.file)
		}
	}
	if code := s.sh("export --timelapse {nam}.gif"); code != 1 {
		t.Errorf("an unknown placeholder exits with %d, want 1", code)
	}
	if code := s.sh("export hero.pxo {name}.pxo --timelapse --format gif"); code != 2 {
		t.Errorf("a timelapse over the document exits with %d, want 2", code)
	}
}
