package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// TestShowANSITranscript drives `show --ansi` end to end: the plain frame,
// --region, --zoom, --bg, the --json form, NO_COLOR, a canvas that is
// cropped to its content, and the usage errors.
func TestShowANSITranscript(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}

	s.sh("new face.pxo --size 8x6 --json")
	s.sh("palette add h #ffffff80 haze") // r and b are in the default palette
	s.sh("rect 1,0 4,2 r")
	s.sh("rect 5,3 3,3 b")
	s.sh("px 0,5 h")
	s.sh("region set box 4,2 4,4")

	s.sh("show")
	s.sh("show --ansi")
	s.sh("show --ansi --bg dark")
	s.sh("show --ansi --bg light --zoom 2")
	s.sh("show --ansi --region %box")
	s.sh("show --ansi --region 0,0,3,2 --json")
	s.sh("show --ansi --json --bg dark")

	// A color request is not a color preference: NO_COLOR does not strip it.
	s.env["NO_COLOR"] = "1"
	s.sh("show --ansi --region 4,2,2,2")
	delete(s.env, "NO_COLOR")

	// A big canvas is cropped to its content, like the grid, unless --full.
	if err := os.Mkdir("big", 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir("big")
	s.sh("new big.pxo --size 70x70 --json")
	s.sh("rect 30,30 4,2 r")
	s.sh("show --ansi")
	s.sh("show --ansi --full --json")
	t.Chdir("..")

	// Errors write nothing and name the flag.
	s.sh("show --ansi --rulers")
	s.sh("show --ansi --grid")
	s.sh("show --ansi --legend --json")
	s.sh("show --ansi --zoom 0")
	s.sh("show --ansi --zoom 9 --json")
	s.sh("show --bg dark")
	s.sh("show --zoom 2 --json")
	s.sh("show --ansi --bg red")
	s.sh("show --ansi --region 20,20,2,2")

	golden.Check(t, filepath.Join(testdata, "show_ansi.golden"), []byte(strings.ReplaceAll(s.out.String(), "\x1b", `\e`)))
}

// TestShowANSIIgnoresNoColor: the bytes are the same with and without
// NO_COLOR, and they carry truecolor (D91).
func TestShowANSIIgnoresNoColor(t *testing.T) {
	t.Chdir(t.TempDir())
	writeDoc(t, "hero.pxo")
	out := func(env map[string]string) string {
		var stdout, stderr bytes.Buffer
		if code := execute(BuildInfo{}, testConfigWith(env), []string{"show", "hero.pxo", "--ansi"}, &stdout, &stderr); code != 0 {
			t.Fatalf("exit %d: %s", code, stderr.String())
		}
		return stdout.String()
	}
	plain, bare := out(nil), out(map[string]string{"NO_COLOR": "1", "TERM": "dumb"})
	if plain != bare || !strings.Contains(plain, "\x1b[38;2;") {
		t.Errorf("NO_COLOR changed show --ansi, or it has no truecolor:\n%q\n%q", plain, bare)
	}
}

func testConfigWith(env map[string]string) config {
	cfg := testConfig(env)
	cfg.ops = ops.Default
	return cfg
}
