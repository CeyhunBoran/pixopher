package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// TestLintTranscript drives lint end to end: findings in both forms, the
// exit codes of --fail-on (5, with the findings on stdout, or in the error
// envelope with --json), rule selection, [lint] disable and the
// usage errors. checkContract runs on every line.
func TestLintTranscript(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}

	s.sh("new hero.pxo --size 7x5 --palette none")
	s.sh("lint")
	s.sh("lint --json")
	s.sh("palette add s #e0a080 skin")
	s.sh("palette add k #905040 skin_dark")
	s.sh("fill 0,0 s")
	s.sh("px 3,2 k")
	s.sh("px 6,4 #00ff00")
	s.sh("lint")
	s.sh("lint --json")
	s.sh("lint --rule orphan-pixel --json")
	s.sh("lint --layer main --frame 0")

	// --fail-on: exit 5 when something is that serious, and 0 when not.
	s.sh("lint --fail-on error")
	s.sh("lint --fail-on warn")
	s.sh("lint --fail-on warn --json")
	s.sh("lint --fail-on info --rule off-palette --json")
	s.sh("lint --fail-on warn --rule unused-color")

	// The usage errors.
	s.sh("lint --rule nope --json")
	s.sh("lint --layer main --composite --json")
	s.sh("lint --fail-on fatal --json")
	s.sh("lint --layer nope --json")
	s.sh("lint --frame 4 --json")

	// Lint reads and never writes: rev stays where it was.
	s.sh("info --json")

	// The style rules: two colors a shade apart, a ramp whose steps
	// look the same, a line with a bump, and a doubled corner. The pixels
	// are drawn by hand, because pixopher's own lines have none of these.
	s.sh("new art.pxo --size 16x8 --palette none")
	s.sh("use art.pxo")
	s.sh("palette add i #202030 ink")
	s.sh("palette add j #222232 ink2")
	s.sh("palette add s #e0a080 skin1")
	s.sh("palette add t #e2a282 skin2")
	s.sh("ramp add skin s t")
	s.sh("px 0,0 i 1,0 i 2,0 i 3,1 i 4,1 i 5,1 i 6,2 i 7,3 i 8,3 i 9,3 i 10,4 i 11,4 i 12,4 i")
	s.sh("px 14,6 i 15,6 i 15,7 i 0,7 j 2,7 s 4,7 t")
	s.sh("lint")
	s.sh("lint --json")
	s.sh("lint --rule jaggy-line,doubled-line --fail-on warn")
	s.sh("lint --rule near-duplicate-color,low-contrast-ramp --json")

	// [lint] thresholds loosen a rule for this document. They are written
	// by hand, so the file is edited here.
	data, err := os.ReadFile("art.pxo")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("art.pxo", append(data, "\n[lint]\nnear_duplicate_delta_e = 0.5\nlow_contrast_delta_e = 0.5\njaggy_tolerance = 2\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
	s.sh("lint")

	// Slice 3: alpha and symmetry rules, --region and --all-frames, and lint fix.
	// A half-see-through color with an opaque twin, a haze under half
	// opaque, an orphan, and a pixel drawn off symmetry.
	s.sh("new fix.pxo --size 8x6 --palette none")
	s.sh("use fix.pxo")
	s.sh("palette add s #e0a080 skin")
	s.sh("palette add k #905040 skin_dark")
	s.sh("palette add g #60a0e080 glass")
	s.sh("palette add t #60a0e0 sky")
	s.sh("palette add h #ffffff28 haze")
	s.sh("fill 0,0 s")
	s.sh("px 3,3 k 1,1 glass 2,1 glass 6,5 haze")
	s.sh("frame add")
	s.sh("frame use 1")
	s.sh("px 0,0 glass")
	s.sh("frame use 0")
	s.sh("lint")
	s.sh("lint --all-frames")
	s.sh("lint --all-frames --json --rule stray-alpha,orphan-pixel")
	s.sh("lint --region 0,0,4,4")
	s.sh("lint --region 0,0,4,4 --json --all-frames --rule stray-alpha")
	s.sh("lint --region 20,20,2,2 --json")
	s.sh("lint --all-frames --frame 0 --json")
	s.sh("sym x")
	s.sh("px 7,0 k --no-sym")
	s.sh("lint --rule symmetry-break")
	s.sh("lint --rule symmetry-break --json")
	s.sh("sym off")
	s.sh("lint --rule symmetry-break")

	// lint fix is its own mutating op: the usual flags, one undoable step,
	// and nothing is written the second time.
	s.sh("lint fix --rule jaggy-line --json")
	s.sh("lint fix --dry-run")
	s.sh("info --json")
	s.sh("lint fix -m tidy")
	s.sh("lint --fail-on warn --rule orphan-pixel,stray-alpha,near-duplicate-color,doubled-line")
	s.sh("show")
	s.sh("lint fix")
	s.sh("info --json")
	s.sh("undo")
	s.sh("show")
	s.sh("lint --rule orphan-pixel,stray-alpha")
	s.sh("lint fix --rule unused-color --json")

	golden.Check(t, filepath.Join(testdata, "lint.golden"), []byte(s.out.String()))
}

// TestLintConfigTranscript drives the lint settings end to end: a hint names
// the command, the command silences the finding, info shows the setting, and
// undo takes it back. Then lint fix --all-frames, which leaves the allowed
// color alone, in one undoable step.
func TestLintConfigTranscript(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}

	s.sh("new jar.pxo --size 6x4 --palette none")
	s.sh("palette add g #60a0e080 glass")
	s.sh("palette add h #ffffff28 haze")
	s.sh("rect 1,1 4,2 g")
	s.sh("px 0,0 h")
	s.sh("lint --rule stray-alpha")
	s.sh("lint config set allow_alpha glass")
	s.sh("lint")
	s.sh("lint config disable stray-alpha --json")
	s.sh("lint config set max_colors 1")
	s.sh("info")
	s.sh("info --json")
	s.sh("lint")
	s.sh("undo")
	s.sh("lint config enable stray-alpha")
	s.sh("frame add --dup")
	s.sh("lint --all-frames")
	s.sh("lint fix --all-frames")
	s.sh("lint --all-frames")
	s.sh("undo")
	s.sh("lint --all-frames")
	s.sh("diff 0 --json")

	s.sh("lint fix --all-frames --frame 1 --json")
	s.sh("lint config set max_colour 3 --json")
	s.sh("lint config set stray-alpha off --json")
	s.sh("lint config reset stray-alpha --json")
	s.sh("lint config disable glare --json")
	s.sh("lint config disable bandng --json")
	s.sh("lint config off banding --json")

	golden.Check(t, filepath.Join(testdata, "lint-config.golden"), []byte(s.out.String()))
}
