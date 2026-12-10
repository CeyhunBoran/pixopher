package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/golden"
)

// gemScript draws a green gem on a stand, with a ramp generated for each
// and two recolor variants.
var gemScript = []string{
	"new gem.pxo --size 10x10 --palette none",
	"ramp gen gem #38b764 --steps 3 --keys 'e g G'",
	"ramp gen ruby #b13e53 --steps 3 --keys 'q r R'",
	"ramp gen wood #8a5a3b --steps 3 --keys 'u v V'",
	"palette add k #1a1c2c ink",
	"poly 5,1 9,4 5,8 1,4 g",
	"poly 5,1 5,4 1,4 G",
	"poly 5,8 5,4 9,4 e",
	"rect 3,8 4,2 v",
	"outline --color ink",
	"variant add ruby --swap gem=ruby",
	"variant add night --ramp 'gem=#29366f,#3b5dc9,#41a6f6 wood=#14141f,#262637,#3a3a52' --set 'ink=#000000'",
}

// words splits a command line as a shell would, for single quotes only.
func words(line string) []string {
	var out []string
	var b strings.Builder
	quoted := false
	for _, r := range line {
		switch {
		case r == '\'':
			quoted = !quoted
		case r == ' ' && !quoted:
			out = append(out, b.String())
			b.Reset()
		default:
			b.WriteRune(r)
		}
	}
	return append(out, b.String())
}

// TestVariantsTranscript is the done-when check of M6's second half: export
// --variants all writes one file per variant, covered by golden files with
// the rest of export's variant flags and look --variants (D122).
func TestVariantsTranscript(t *testing.T) {
	testdata, err := filepath.Abs(filepath.Join("testdata", "variants"))
	if err != nil {
		t.Fatal(err)
	}
	s, _ := lookSession(t, nil)
	for _, l := range gemScript {
		if code := s.run(l, words(l)...); code != 0 {
			t.Fatalf("%s exited %d:\n%s", l, code, s.out.String())
		}
	}
	s.out.Reset()
	pxo := readFile(t, "gem.pxo")
	check := func(name, path string) {
		t.Helper()
		golden.Check(t, filepath.Join(testdata, name), readFile(t, path))
	}

	s.sh("variant list")
	s.sh("export out/{name}-{variant}.png --variants all --json")
	files, err := filepath.Glob("out/*")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("--variants all of two variants wrote %v", files)
	}
	for _, f := range files {
		check(filepath.Base(f), f)
	}
	s.sh("export base.png")
	s.sh("export default.png --variant default")
	if !bytes.Equal(readFile(t, "base.png"), readFile(t, "default.png")) {
		t.Error("--variant default differs from no variant")
	}
	s.sh("export one.png --variant ruby --json")
	if !bytes.Equal(readFile(t, "one.png"), readFile(t, "out/gem-ruby.png")) {
		t.Error("--variant ruby differs from the file of --variants all")
	}
	s.sh("export list/{variant}.svg --variants default,night --css-vars --json")
	check("night.svg", "list/night.svg")
	s.sh("export sheet-{variant}.png --sheet row --atlas sheet-{variant}.json --variants all --json")
	check("sheet-night.json", "sheet-night.json")

	// Mistakes.
	s.sh("export none/x.png --variants all --json")
	s.sh("export none/{variant}.png --variants night,night --json")
	s.sh("export none/{variant}.png --variants all,night --json")
	s.sh("export none/x.png --variant nigh --json")
	s.sh("export none/x.png --variant ruby --variants all --json")
	s.sh("new plain.pxo --size 2x2")
	s.sh("export plain.pxo none/{variant}.png --variants all --json")
	s.sh("export gem.pxo plain.pxo --out none/{name}-{variant}.png --variants all --json")
	if _, err := os.Stat("none"); !os.IsNotExist(err) {
		t.Fatalf("a failed export left files behind (%v)", err)
	}

	s.sh("look gem.pxo --variants --json")
	check("look.png", ".pixopher/look.png")
	s.sh("look plain.pxo --variants --json")

	if !bytes.Equal(pxo, readFile(t, "gem.pxo")) {
		t.Error("export or look changed the document")
	}
	golden.Check(t, filepath.Join(testdata, "transcript.golden"), []byte(s.out.String()))
}
