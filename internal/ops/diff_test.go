package ops

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/golden"
)

// diffCases are TestDiffGolden's cases: the fixture is the base, the lines
// (script lines) turn a copy of it into the document, and line is the diff.
var diffCases = []struct {
	name, fixture string
	changes       []string
	line          string
}{
	{"pixels", "potion", []string{"px 0,0 o 1,0 o", "erase 6,1"}, "diff"},
	{"pixels-grid", "potion", []string{"px 0,0 o 1,0 o", "erase 6,1"}, "diff --grid"},
	{"none", "potion", []string{"px 0,0 ."}, "diff"},
	{"many", "potion", []string{"rect 0,0 12,12 o"}, "diff"},
	{"many-grid", "potion", []string{"rect 0,0 12,12 o"}, "diff --grid"},
	{"recolor", "potion", []string{"palette set glass #00ff00"}, "diff"},
	{"header", "potion", []string{
		"palette add k #ffcc99 skin", "palette rename ink outline", "layer add shine2", "layer hide body",
		"layer opacity body 100", "frame add", "tag add rest 0-1", "anchor set eye 2,3",
	}, "diff"},
	{"light", "potion", []string{"highlight --light right"}, "diff"},
	{"other-cel", "potion", []string{"px 1,1 o --layer shine"}, "diff"},
	{"composite", "blended", []string{"px 0,0 o --layer shine", "px 6,0 . --layer body"}, "diff --composite --grid"},
	{"layer-frame", "anim", []string{"px 5,6 o --layer shine --frame 1", "px 6,5 . --layer shine --frame 2"}, "diff --layer shine --frame 1"},
	{"kw2", "kw2", []string{"px 3,1 g1 4,2 oo"}, "diff --grid"},
}

func diffOf(t *testing.T, base, cur *doc.Doc, label, line string) *DiffReport {
	t.Helper()
	op, rest := lookupLine(t, line)
	args, err := Parse(op.Spec().Args, rest)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := ObserveAgainst(op.(Comparer), cur, Base{Doc: base, Label: label}, args)
	if err != nil {
		t.Fatal(err)
	}
	return rep.(*DiffReport)
}

func mutated(t *testing.T, base *doc.Doc, lines []string) *doc.Doc {
	t.Helper()
	cur := base.Clone()
	l, f := Target(cur)
	ctx := NewCtx(cur, l, f)
	runLines(t, ctx, lines...)
	ctx.Finish()
	cur.Rev = base.Rev + 1
	return cur
}

// TestDiffGolden compares diff's JSON and human forms with golden files, and
// checks that it leaves both documents unchanged.
func TestDiffGolden(t *testing.T) {
	for _, tt := range diffCases {
		t.Run(tt.name, func(t *testing.T) {
			base := observeFixture(t, tt.fixture)
			cur := mutated(t, base, tt.changes)
			beforeBase, beforeCur := serialize(t, base), serialize(t, cur)
			rep := diffOf(t, base, cur, fmt.Sprintf("rev %d", base.Rev), tt.line)
			var buf bytes.Buffer
			buf.WriteString("$ " + tt.line + "\n")
			enc := json.NewEncoder(&buf)
			enc.SetEscapeHTML(false)
			if err := enc.Encode(rep); err != nil {
				t.Fatal(err)
			}
			buf.WriteString("---\n" + rep.Text())
			golden.Check(t, filepath.Join("testdata", "diff", tt.name+".golden"), buf.Bytes())
			if !bytes.Equal(serialize(t, base), beforeBase) || !bytes.Equal(serialize(t, cur), beforeCur) {
				t.Fatal("diff changed a document")
			}
		})
	}
}

// TestDiffSelf: a document compared with itself has nothing to report.
func TestDiffSelf(t *testing.T) {
	d := observeFixture(t, "anim")
	rep := diffOf(t, d, d.Clone(), "rev 0", "diff")
	if rep.Changed != 0 || len(rep.Cels) != 0 || len(rep.Header) != 0 || len(rep.Cells) != 0 {
		t.Fatalf("diff of a document with itself: %+v", rep)
	}
}

// TestDiffByColor: pixels are compared by color, so a recolored entry
// changes every pixel that uses it, and a pixel recolored to the same color
// under another key does not.
func TestDiffByColor(t *testing.T) {
	base := observeFixture(t, "potion")
	cur := base.Clone()
	for i := range cur.Palette.Entries {
		if cur.Palette.Entries[i].Name == "ink" {
			cur.Palette.Entries[i].Color = doc.RGBA{R: 1, G: 2, B: 3, A: 0xff}
		}
	}
	n := 0
	for _, v := range cur.Pixels(cur.ActiveLayer(), cur.ActiveFrame()) {
		if cur.Palette.Entries[v].Name == "ink" {
			n++
		}
	}
	if n == 0 {
		t.Fatal("fixture has no ink pixels")
	}
	if rep := diffOf(t, base, cur, "rev 0", "diff"); rep.Changed != n {
		t.Fatalf("recolor changed %d pixels, want %d", rep.Changed, n)
	}
}

// TestDiffSizes: documents of different sizes compare over the larger canvas.
func TestDiffSizes(t *testing.T) {
	small, err := doc.New(4, 4)
	if err != nil {
		t.Fatal(err)
	}
	small.Palette.Entries = append(small.Palette.Entries, doc.Entry{Key: "o", Name: "ink", Color: doc.RGBA{A: 0xff}})
	big, err := doc.New(6, 5)
	if err != nil {
		t.Fatal(err)
	}
	big.Palette.Entries = append(big.Palette.Entries, small.Palette.Entries[1])
	big.SetPixel(0, 0, 5, 4, 1)
	small.SetPixel(0, 0, 0, 0, 1)
	big.SetPixel(0, 0, 0, 0, 1)
	rep := diffOf(t, small, big, "rev 0", "diff")
	if rep.Changed != 1 || rep.BBox[0] != 5 || rep.BBox[1] != 4 {
		t.Fatalf("report = %+v", rep)
	}
	if got := strings.Join(rep.Header, "|"); got != "size 4x4 -> 6x5" {
		t.Fatalf("header = %q", got)
	}
	// And the other way round: the pixel outside the small canvas is gone.
	rep = diffOf(t, big, small, "rev 0", "diff")
	if rep.Changed != 1 || rep.Cells[0].After != "." || rep.Cells[0].Before != "o" {
		t.Fatalf("report = %+v", rep)
	}
}

// TestDiffErrors: --layer and --frame are checked against the document, and
// Observe without a base is a usage error.
func TestDiffErrors(t *testing.T) {
	d := observeFixture(t, "potion")
	op, _ := lookupLine(t, "diff")
	for _, tt := range []struct {
		line string
		code errs.Code
	}{
		{"diff --layer nope", errs.UnknownLayer},
		{"diff --frame 9", errs.UnknownFrame},
		{"diff --layer body --composite", errs.Usage},
	} {
		_, rest := lookupLine(t, tt.line)
		args, err := Parse(op.Spec().Args, rest)
		if err != nil {
			t.Fatal(err)
		}
		_, err = ObserveAgainst(op.(Comparer), d, Base{Doc: d, Label: "rev 0"}, args)
		if e, ok := errors.AsType[*errs.Error](err); !ok || e.Code != tt.code {
			t.Errorf("%s: err = %v, want %s", tt.line, err, tt.code)
		}
	}
	if _, err := op.(Observer).Observe(d, Args{}); err == nil {
		t.Error("Observe without a base succeeded")
	}
}

// TestDiffAllowAlphaByKey: diff compares the colors allow_alpha lists, not
// where they are in the palette.
func TestDiffAllowAlphaByKey(t *testing.T) {
	changed := func(b, d *doc.Doc) bool {
		return slices.Contains(headerChanges(b, d), "lint settings changed")
	}
	build := func(allow string) *doc.Doc {
		d := fixture(t, "lintfix")
		run(t, d, "lint config set allow_alpha "+allow)
		return d
	}
	base, moved := build("glass"), build("glass")
	run(t, moved, "palette rm skin_dark --replace skin", "palette rename glass pane")
	if changed(base, moved) {
		t.Error("an allowed color that moved and was renamed counts as a change")
	}
	// haze takes the index glass has in base.
	other := build("haze")
	run(t, other, "palette rm skin_dark --replace skin")
	if base.Lint.AllowAlpha[0] != other.Lint.AllowAlpha[0] || !changed(base, other) {
		t.Error("another allowed color at the same index is no change")
	}
}
