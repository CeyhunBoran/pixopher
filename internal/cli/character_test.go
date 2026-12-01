package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// characterRuns are the M2 done-when scripts, in order, in testdata/character.
var characterRuns = []string{"1-structure.pxs", "2-body.pxs", "3-texture.pxs", "4-details.pxs"}

// maxCharacterRuns is the M2 done-when limit on `run` calls (docs/roadmap.md).
const maxCharacterRuns = 5

// TestCharacter is the M2 done-when: a symmetric 32x32 character drawn in at
// most 5 run calls, using only the left half, regions, anchors and stamped
// parts. The golden holds the scripts and the result. The test checks each
// claim of the criterion instead of leaving it to the eye:
//   - the scripts are at most 5 runs and use symmetry, regions, anchors,
//     parts, stamp and --mask, and none of mirror or --no-sym;
//   - the result is mirror-symmetric;
//   - with symmetry off, the same scripts paint only x < 16, and that is the
//     left half of the result.
func TestCharacter(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	scripts := make([]string, len(characterRuns))
	for i, name := range characterRuns {
		b, err := os.ReadFile(filepath.Join(testdata, "character", name))
		if err != nil {
			t.Fatal(err)
		}
		scripts[i] = string(b)
	}
	if len(scripts) > maxCharacterRuns {
		t.Fatalf("%d runs, the limit is %d", len(scripts), maxCharacterRuns)
	}
	all := strings.Join(scripts, "\n")
	if !strings.Contains(scripts[0], "sym x\n") {
		t.Fatal("the first script must turn symmetry on with sym x")
	}
	for _, want := range []string{"sym x", "region set ", "anchor set ", "part add ", "stamp ", "--mask %", " %", " @"} {
		if !strings.Contains(all, want) {
			t.Errorf("the scripts never use %q", want)
		}
	}
	for line := range strings.SplitSeq(all, "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		for _, bad := range []string{"mirror ", "--no-sym", "sym off"} {
			if strings.Contains(line, bad) {
				t.Errorf("%q sidesteps the criterion", line)
			}
		}
	}

	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}
	s.sh("new hero.pxo --size 32x32")
	for i, name := range characterRuns {
		if err := os.WriteFile(name, []byte(scripts[i]), 0o644); err != nil {
			t.Fatal(err)
		}
		s.out.WriteString("$ cat " + name + "\n" + scripts[i] + "\n")
		if code := s.sh("run " + name + " -m " + strings.TrimSuffix(strings.SplitN(name, "-", 2)[1], ".pxs")); code != 0 {
			t.Fatalf("run %s exited %d\n%s", name, code, s.out.String())
		}
	}
	s.sh("show")
	golden.Check(t, filepath.Join(testdata, "character.golden"), []byte(s.out.String()))

	hero := readDoc(t, "hero.pxo")
	for y := range hero.H {
		for x := range hero.W / 2 {
			if a, b := hero.Pixel(0, 0, x, y), hero.Pixel(0, 0, hero.W-1-x, y); a != b {
				t.Fatalf("not symmetric at %d,%d (%d) and %d,%d (%d)", x, y, a, hero.W-1-x, y, b)
			}
		}
	}

	// The same scripts with the symmetry off draw the left half alone.
	s.sh("new half.pxo --size 32x32")
	for i, name := range characterRuns {
		off := strings.Replace(scripts[i], "sym x\n", "sym off\n", 1)
		if err := os.WriteFile("off-"+name, []byte(off), 0o644); err != nil {
			t.Fatal(err)
		}
		if code := s.sh("run off-" + name + " -f half.pxo"); code != 0 {
			t.Fatalf("run off-%s exited %d", name, code)
		}
	}
	half := readDoc(t, "half.pxo")
	painted := 0
	for y := range half.H {
		for x := range half.W {
			v := half.Pixel(0, 0, x, y)
			if v != doc.Transparent {
				painted++
				if x >= half.W/2 {
					t.Fatalf("without symmetry the scripts paint %d,%d, in the right half", x, y)
				}
			}
			if x < half.W/2 && hero.Pixel(0, 0, x, y) != v {
				t.Fatalf("left half differs at %d,%d: %d with symmetry, %d without", x, y, hero.Pixel(0, 0, x, y), v)
			}
		}
	}
	if painted < 150 {
		t.Errorf("the character has only %d pixels on its left half", painted)
	}
}

func readDoc(t *testing.T, path string) *doc.Doc {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	d, err := pxofile.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return d
}
