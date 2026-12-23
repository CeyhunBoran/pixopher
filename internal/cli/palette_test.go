package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// TestPaletteTranscript walks through the palette files and commands: load
// with and without --remap, tidy, widen, save in every format, and a new
// document from a file.
func TestPaletteTranscript(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if err := os.Mkdir("sub", 0o755); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"moon.hex":     "0f380f\n306230\n8bac0f\n9bbc0f\n",
		"bad.gpl":      "GIMP Palette\n1 2\n",
		"tidy.pxs":     "palette load moon.hex\npalette tidy --unused\n",
		"load.pxs":     "ramp gen sky #41a6f6\n---\npalette load moon.hex\n--- by night\npalette load sub/moon.hex\npx 0,0 #9bbc0f\n",
		"sub/moon.hex": "0f380f\n306230\n8bac0f\n9bbc0f\n",
	} {
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}
	for _, l := range []string{
		"new s.pxo --size 6x4",
		"rect 1,1 4,2 green",
		"px 0,0 #7a1f33 5,3 #ffffff80",
		"palette load moon.hex",
		"palette list",
		"show",
		"undo",
		"palette load moon.hex --remap --json",
		"palette list --json",
		"undo",
		"lint --rule off-palette",
		"lint fix --rule off-palette",
		"palette tidy",
		"palette save out/s.gpl",
		"palette save s.hex --json",
		"palette save s.pal",
		"palette save s.ase",
		"palette save s.txt",
		"palette widen",
		"show --legend",
		"px 0,0 g",
		"px 0,0 gg",
		"diff 1",
		"run tidy.pxs",
		"new gpl.pxo --palette out/s.gpl --size 4x4",
		"palette list -f gpl.pxo",
		"palette load bad.gpl -f s.pxo",
		"palette load missing.gpl -f s.pxo --json",
		"palette load moon.png -f s.pxo",
		"new ramps.pxo",
		"ramp gen gem #c02840 -f ramps.pxo",
		"ramp gen moss green --steps 3 --json -f ramps.pxo",
		"run load.pxs -f ramps.pxo",
		"run load.pxs -m moonlight -f ramps.pxo --dry-run",
		"palette load sub/moon.hex -m moonlight -f ramps.pxo",
		"palette load sub/moon.hex --remap -f ramps.pxo",
		"palette set lime_2 #ffffff -f ramps.pxo",
		"log -f ramps.pxo",
		"new none.pxo --palette none",
		"palette save none.hex -f none.pxo",
		"log -f s.pxo",
	} {
		s.run(l, words(l)...)
	}
	out := s.out.String()
	for _, f := range []string{"out/s.gpl", "s.hex", "s.pal"} {
		out += "--- " + f + "\n" + strings.ReplaceAll(string(readFile(t, f)), "\r\n", "\\r\\n\n")
	}
	golden.Check(t, filepath.Join(testdata, "palette.golden"), []byte(out))
}

// TestRunReports: run says which ramps its lines made and what they fixed.
func TestRunReports(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}
	s.sh("new s.pxo --size 8x8")
	script := "ramp gen gem #c02840 --steps 3\nramp gen moss green --steps 3\nramp gen gone blue --steps 2\nramp rm gone\n" +
		"rect 1,1 6,6 gem\npx 3,3 ink\nlint fix --rule orphan-pixel\npx 5,5 ink\nlint fix --rule orphan-pixel\n"
	for _, flags := range []string{" --dry-run --json", ""} {
		s.in = script
		s.sh("run -" + flags)
	}
	s.in = "px 0,0 gem\nlint fix --rule orphan-pixel\n"
	s.sh("run - --json")
	s.sh("lint fix --rule orphan-pixel --json")
	// Only what is left at the end is warned about, once.
	s.sh("layer add hat")
	s.in = "rect 1,1 6,6 red --layer hat\npx 3,3 ink --layer hat\npx 5,5 ink --layer main\nlint fix --layer main\nlint fix --layer hat\n"
	s.sh("run -")
	s.in = "px 3,3 ink --layer hat\nlint fix --layer main\nlint fix --layer main\n"
	s.sh("run -")
	golden.Check(t, filepath.Join(testdata, "run-reports.golden"), []byte(s.out.String()))
}
