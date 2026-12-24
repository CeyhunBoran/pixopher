package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/command"
	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/palettes"
)

// TestPaletteLibrary covers palette library in a directory without a document,
// and a document that starts from one of its palettes.
func TestPaletteLibrary(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}
	for _, l := range []string{
		"palette library",
		"palette library --json",
		"palette library gameboy",
		"palette library gameboy --json",
		"palette library db61",
		"palette library nothing-like-it --json",
		"palette library db16 db32",
		"palette library -f a.pxo",
		"new fox.pxo --size 8x8 --palette na16",
		"rect 1,1 6,6 fire",
		"lint",
		"palette load db15",
		"palette load ember --remap",
		"undo",
	} {
		s.sh(l)
	}
	golden.Check(t, filepath.Join(testdata, "library.golden"), []byte(s.out.String()))
}

// TestLibraryPaint: painting adds the colors and changes no text, for every
// palette.
func TestLibraryPaint(t *testing.T) {
	strip := func(s string) string {
		var b strings.Builder
		for i, part := range strings.Split(s, "\x1b[") {
			if i > 0 {
				_, part, _ = strings.Cut(part, "m")
			}
			b.WriteString(part)
		}
		return strings.Join(strings.Fields(b.String()), " ")
	}
	texts := map[string]func(bool) string{"all": command.PaletteLibrary().Text}
	for _, name := range palettes.Names() {
		p, err := command.LibraryEntry(name)
		if err != nil {
			t.Fatal(err)
		}
		texts[name] = p.Text
	}
	for name, text := range texts {
		plain, painted := text(false), text(true)
		if strings.Contains(plain, "\x1b") || !strings.Contains(painted, "\x1b[48;2;") {
			t.Errorf("%s: the colors are in the wrong form", name)
		}
		if strip(painted) != strings.Join(strings.Fields(plain), " ") {
			t.Errorf("%s: painting changes the text:\n%s", name, strip(painted))
		}
		if !strings.HasSuffix(plain, "\n") || !strings.HasSuffix(painted, "\n") {
			t.Errorf("%s: no line end", name)
		}
	}
}
