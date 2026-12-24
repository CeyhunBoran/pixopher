// Package palettes holds the built-in palettes, embedded in the binary
// (docs/palettes.md). Each one is a .pxo file whose palette and ramps are
// copied into a new document, and whose leading comment describes it.
package palettes

import (
	"embed"
	"fmt"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// Default is the palette of a new document when none is given.
const Default = "default"

//go:embed *.pxo
var files embed.FS

// Info describes a built-in palette. Its JSON form is part of the --json
// output of `pxo palette library` (docs/palettes.md#built-in-palette-library-done).
type Info struct {
	Name    string   `json:"name"`     // what --palette and palette load take
	Title   string   `json:"title"`    // what its author calls it
	Colors  int      `json:"colors"`   // without transparent
	Tags    []string `json:"tags"`     // from Tags
	GoodFor string   `json:"good_for"` // one line
	By      string   `json:"by"`       // its author
	Source  string   `json:"source"`   // a page of the author's, or that credits them
	License string   `json:"license"`  // the author's terms, or LicenseNone
}

// LicenseNone is the License of a palette whose author has published no terms.
const LicenseNone = "none stated"

// Tags is every tag a palette can have. The list is fixed, so that a request's
// style words find all the palettes that fit.
func Tags() []string {
	return []string{"warm", "cool", "muted", "bright", "pastel", "earthy", "high-contrast", "retro-console", "4-shade", "1-bit", "all-purpose"}
}

// Names returns the names of the built-in palettes: Default, then the others
// sorted.
func Names() []string {
	entries, err := files.ReadDir(".")
	if err != nil {
		panic(err) // embedded at build time
	}
	out := []string{Default}
	for _, e := range entries {
		if name := strings.TrimSuffix(e.Name(), path.Ext(e.Name())); name != Default {
			out = append(out, name)
		}
	}
	slices.Sort(out[1:])
	return out
}

// Closest returns the name of the built-in palette that text most likely means:
// one whose name or title it is but for case, spaces and dashes, else one whose
// name is a typo away, else "".
func Closest(text string) string {
	plain := func(s string) string {
		return strings.NewReplacer(" ", "", "-", "", "_", "").Replace(strings.ToLower(s))
	}
	for _, name := range Names() {
		if info, _ := Describe(name); plain(text) == name || plain(text) == plain(info.Title) {
			return name
		}
	}
	return color.Closest(strings.ToLower(text), Names())
}

// Load returns the built-in palette called name as a document that holds
// only its palette and ramps (key width 1), and false when there is none.
// Each call returns a fresh copy.
func Load(name string) (*doc.Doc, bool) {
	d, _, ok := load(name)
	return d, ok
}

// Describe returns what the library says about the built-in palette called
// name, and false when there is none.
func Describe(name string) (Info, bool) {
	_, info, ok := load(name)
	return info, ok
}

func load(name string) (*doc.Doc, Info, bool) {
	if !slices.Contains(Names(), name) {
		return nil, Info{}, false
	}
	data, err := files.ReadFile(name + ".pxo")
	if err != nil {
		panic(err)
	}
	d, err := pxofile.Parse(data)
	if err != nil {
		panic("palettes: " + name + ": " + err.Error()) // caught by the package tests
	}
	info, err := parseInfo(string(data))
	if err != nil {
		panic("palettes: " + name + ": " + err.Error())
	}
	info.Name, info.Colors = name, d.Palette.Len()-1
	return d, info, true
}

// parseInfo reads the `# field: value` lines of the comment that a palette file
// starts with. A comment, because a document has no such fields.
func parseInfo(text string) (Info, error) {
	var info Info
	var tags string
	fields := map[string]*string{
		"title": &info.Title, "by": &info.By, "source": &info.Source,
		"license": &info.License, "tags": &tags, "good for": &info.GoodFor,
	}
	for line := range strings.Lines(text) {
		line, comment := strings.CutPrefix(line, "#")
		if !comment {
			break
		}
		key, value, _ := strings.Cut(line, ":")
		if f := fields[strings.TrimSpace(key)]; f != nil {
			*f = strings.TrimSpace(value)
		}
	}
	for key, f := range fields {
		if *f == "" {
			return Info{}, fmt.Errorf("no %q in the leading comment", key)
		}
	}
	for tag := range strings.SplitSeq(tags, ",") {
		info.Tags = append(info.Tags, strings.TrimSpace(tag))
	}
	return info, nil
}

// Entries returns the entries of every built-in palette, in the order of
// Names. They are shared: don't change them.
var Entries = sync.OnceValue(func() [][]doc.Entry {
	var out [][]doc.Entry
	for _, name := range Names() {
		d, _ := Load(name)
		out = append(out, d.Palette.Entries)
	}
	return out
})
