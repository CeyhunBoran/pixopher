package command

import (
	"fmt"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/palettes"
)

// PaletteLibrarySpec is palette library. It reads what pixopher ships with and no
// document, so it is a plain command and not an op.
var PaletteLibrarySpec = ops.Spec{
	Name:    "palette library",
	Group:   "palette",
	Summary: "List the built-in palettes, or show one with its colors and ramps",
	Args: []ops.ArgSpec{
		{Name: "name", Kind: ops.KindString, Help: "the palette to show; without it, all of them in short"},
	},
	Examples: []string{"palette library", "palette library db16", "palette library --json"},
}

// Library is the result of palette library: every built-in palette in short.
type Library struct {
	OK       bool             `json:"ok"`
	Palettes []LibrarySummary `json:"palettes"`
}

// LibrarySummary is a palette of a Library.
type LibrarySummary struct {
	palettes.Info
	RampNames []string `json:"ramp_names"` // sorted
	swatches  []doc.RGBA
}

// LibraryPalette is a built-in palette with its colors and ramps, in the form
// palette list has them.
type LibraryPalette struct {
	palettes.Info
	*ops.PaletteReport
	doc *doc.Doc
}

// PaletteLibrary describes every built-in palette.
func PaletteLibrary() *Library {
	l := &Library{OK: true}
	for _, name := range palettes.Names() {
		info, _ := palettes.Describe(name)
		d, _ := palettes.Load(name)
		l.Palettes = append(l.Palettes, LibrarySummary{Info: info, RampNames: doc.SortedKeys(d.Ramps), swatches: colorsOf(d)})
	}
	return l
}

// LibraryEntry returns the built-in palette called name.
func LibraryEntry(name string) (*LibraryPalette, error) {
	info, ok := palettes.Describe(name)
	if !ok {
		e := errs.New(errs.Usage, "no built-in palette %q", name).WithArg("name")
		if best := palettes.Closest(name); best != "" {
			return nil, e.WithHint("did you mean %q?", best)
		}
		return nil, e.WithHint("they are %s", strings.Join(palettes.Names(), ", "))
	}
	d, _ := palettes.Load(name)
	return &LibraryPalette{Info: info, PaletteReport: ops.ReportPalette(d), doc: d}, nil
}

func colorsOf(d *doc.Doc) []doc.RGBA {
	var out []doc.RGBA
	for _, e := range d.Palette.Entries[1:] {
		out = append(out, e.Color)
	}
	return out
}

// swatchRow is how many swatches a line of the terminal takes, two columns each.
const swatchRow = 32

// swatch is a color as two columns of a truecolor terminal.
func swatch(c doc.RGBA) string { return fmt.Sprintf("\x1b[48;2;%d;%d;%dm  \x1b[0m", c.R, c.G, c.B) }

func swatches(indent string, colors []doc.RGBA) string {
	var b strings.Builder
	for i, c := range colors {
		if i%swatchRow == 0 {
			b.WriteString(indent)
		}
		b.WriteString(swatch(c))
		if i%swatchRow == swatchRow-1 || i == len(colors)-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

// heading is the palette's name, size and tags.
func heading(i palettes.Info) string {
	return fmt.Sprintf("%s  %d colors  %s\n", i.Name, i.Colors, strings.Join(i.Tags, ", "))
}

// credit is who made the palette, and on what terms.
func credit(i palettes.Info) string {
	return fmt.Sprintf("%s by %s, license: %s, %s\n", i.Title, i.By, i.License, i.Source)
}

// Text is the form for reading. With paint, for a terminal, it shows the
// colors.
func (l *Library) Text(paint bool) string {
	var b strings.Builder
	for i, p := range l.Palettes {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(heading(p.Info))
		if paint {
			b.WriteString(swatches("  ", p.swatches))
		}
		fmt.Fprintf(&b, "  good for: %s\n  ramps: %s\n  %s", p.GoodFor, strings.Join(p.RampNames, ", "), credit(p.Info))
	}
	return b.String()
}

// Text is the form for reading: what the library says about the palette, then
// its colors and ramps as palette list has them. With paint, for a terminal,
// the colors are shown beside them.
func (p *LibraryPalette) Text(paint bool) string {
	text := heading(p.Info) + "good for: " + p.GoodFor + "\n" + credit(p.Info) + "\n"
	list := p.PaletteReport.Text()
	if !paint {
		return text + list
	}
	// One line per color, then one per ramp.
	lines := strings.SplitAfter(strings.TrimSuffix(list, "\n"), "\n")
	names := doc.SortedKeys(p.doc.Ramps)
	for i, line := range lines {
		if i < p.Colors {
			text += swatch(p.doc.Palette.Entries[i+1].Color) + "  " + line
			continue
		}
		var steps []doc.RGBA
		for _, s := range p.doc.Ramps[names[i-p.Colors]].Steps {
			steps = append(steps, p.doc.Palette.Entries[s].Color)
		}
		text += strings.TrimSuffix(line, "\n") + "  " + swatches("", steps)
	}
	return text
}
