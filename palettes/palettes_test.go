package palettes

import (
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
)

func TestBuiltins(t *testing.T) {
	want := []string{
		"default", "1bit", "aap64", "apollo", "axulart32", "citadelia", "db16", "db32", "ember", "endesga32", "endesga64",
		"frost", "gameboy", "na16", "pastel", "pico8", "resurrect64",
	}
	if got := Names(); !slices.Equal(got, want) {
		t.Fatalf("names %v", got)
	}
	for _, name := range Names() {
		d, ok := Load(name)
		if !ok {
			t.Fatalf("%s: not found", name)
		}
		if err := d.Validate(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		// A palette file holds a palette and ramps, nothing else.
		empty, _ := doc.New(1, 1)
		empty.Palette, empty.Ramps = d.Palette, d.Ramps
		if d.KeyWidth != 1 || d.Rev != 0 || len(d.Cels) != 0 || !slices.EqualFunc(d.Layers, empty.Layers, func(a, b doc.Layer) bool { return a == b }) ||
			len(d.Regions)+len(d.Anchors)+len(d.Parts)+len(d.Variants)+len(d.Tags) != 0 || !reflect.DeepEqual(d.Meta, empty.Meta) {
			t.Fatalf("%s: holds more than a palette and ramps", name)
		}
	}
	if _, ok := Load("nosuch"); ok {
		t.Fatal("Load(nosuch) found a palette")
	}
	if _, ok := Describe("nosuch"); ok {
		t.Fatal("Describe(nosuch) found a palette")
	}
	a, _ := Load(Default)
	a.Palette.Entries[1].Name = "changed"
	if b, _ := Load(Default); b.Palette.Entries[1].Name != "ink" {
		t.Fatal("Load does not return a fresh copy")
	}
}

// TestColors: every color of a palette is solid and there once, has a name of its
// own, and a key that needs no quotes in a shell. Every palette has a ramp, and
// a ramp goes from dark to light, has a base that shade finds it by, and is not called like an entry, except in the
// default palette.
func TestColors(t *testing.T) {
	for _, name := range Names() {
		d, _ := Load(name)
		info, _ := Describe(name)
		if m := regexp.MustCompile(`[0-9]+$`).FindString(name); m != "" && len(d.Palette.Entries) != 1+map[string]int{"8": 16, "16": 16, "32": 32, "64": 64}[m] {
			t.Errorf("%s has %d colors", name, info.Colors)
		}
		seen := map[doc.RGBA]bool{}
		for _, e := range d.Palette.Entries[1:] {
			if seen[e.Color] || e.Color.A != 255 {
				t.Errorf("%s: %s repeats a color or is not solid", name, e.Name)
			}
			seen[e.Color] = true
			if !regexp.MustCompile(`^[A-Za-z0-9^/]$`).MatchString(e.Key) {
				t.Errorf("%s: key %q", name, e.Key)
			}
			if _, clash := d.Ramps[e.Name]; clash && name != Default {
				t.Errorf("%s: %s is an entry and a ramp", name, e.Name)
			}
		}
		if _, ok := d.Palette.ByName("ink"); !ok {
			t.Errorf("%s has no ink for outlines", name)
		}
		if len(d.Ramps) == 0 {
			t.Errorf("%s has no ramp", name)
		}
		for ramp, r := range d.Ramps {
			// shade takes a color in several ramps as a step of the one whose base it is.
			if got := d.RampPositions()[r.Steps[r.Base]].Name; got != ramp {
				t.Errorf("%s: the base of ramp %s is that of %s too, so shade would light it as that", name, ramp, got)
			}
			for i, s := range r.Steps[1:] {
				a, b := d.Palette.Entries[r.Steps[i]], d.Palette.Entries[s]
				if color.ToLab(a.Color).L >= color.ToLab(b.Color).L {
					t.Errorf("%s: ramp %s: %s is not darker than %s", name, ramp, a.Name, b.Name)
				}
			}
		}
	}
}

// TestDescriptions: every palette says what it is for, with tags of the list in
// docs/palettes.md, and README.md credits it on the same terms.
func TestDescriptions(t *testing.T) {
	spec, err := os.ReadFile("../docs/palettes.md")
	if err != nil {
		t.Fatal(err)
	}
	_, list, _ := strings.Cut(string(spec), "**Tags** are a fixed list: ")
	list, _, _ = strings.Cut(list, ".")
	var documented []string
	for _, m := range regexp.MustCompile("`([^`]+)`").FindAllStringSubmatch(list, -1) {
		documented = append(documented, m[1])
	}
	if !slices.Equal(documented, Tags()) {
		t.Errorf("docs/palettes.md lists the tags %v, the code %v", documented, Tags())
	}
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for _, name := range Names() {
		p, ok := Describe(name)
		if !ok || p.Name != name || strings.ContainsAny(p.GoodFor, "|\n") || len(p.GoodFor) > 90 || !strings.HasPrefix(p.Source, "https://") {
			t.Errorf("%s: %+v", name, p)
		}
		for _, tag := range p.Tags {
			if !slices.Contains(Tags(), tag) {
				t.Errorf("%s: unknown tag %q", name, tag)
			}
			used[tag] = true
		}
		row := "| `" + name + "` | "
		_, line, found := strings.Cut(string(readme), row)
		line, _, _ = strings.Cut(line, "\n")
		if !found || !strings.Contains(line, p.By) || !strings.Contains(line, p.License) || !strings.Contains(line, p.Source) {
			t.Errorf("%s: README.md has no row with its author, license and source: %q", name, line)
		}
	}
	for _, tag := range Tags() {
		if !used[tag] {
			t.Errorf("no palette has the tag %s", tag)
		}
	}
}

func TestClosest(t *testing.T) {
	for text, want := range map[string]string{"NA16": "na16", "pico-8": "pico8", "Sweetie 16": "default", "sweetie16": "default", "db61": "db16", "PASTAL": "pastel", "nothing-like-it": ""} {
		if got := Closest(text); got != want {
			t.Errorf("Closest(%s) = %q, want %q", text, got, want)
		}
	}
}

// TestRampsShade: every base has a darker step under it, so that shade shows on a
// shape filled with any ramp.
func TestRampsShade(t *testing.T) {
	for _, name := range Names() {
		d, _ := Load(name)
		for ramp, r := range d.Ramps {
			if r.Base == 0 {
				t.Errorf("%s: ramp %s has its darkest step as the base", name, ramp)
			}
		}
	}
}

func TestParseInfo(t *testing.T) {
	full := "# A palette.\n#\n# title: T\n# by: B\n# source: https://x\n# license: L\n# tags: warm, muted\n# good for: a: b\npixopher = 1\n"
	got, err := parseInfo(full)
	want := Info{Title: "T", By: "B", Source: "https://x", License: "L", Tags: []string{"warm", "muted"}, GoodFor: "a: b"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v", got, err)
	}
	if _, err := parseInfo(strings.Replace(full, "# by: B\n", "", 1) + "# by: late\n"); err == nil {
		t.Error("a field that is missing from the leading comment is not reported")
	}
}
