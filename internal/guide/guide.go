package guide

import (
	"embed"
	"fmt"
	"slices"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/palettes"
)

//go:embed text/*.md
var texts embed.FS

// topics are the deeper sections, in the order they are listed.
var topics = []string{"scripts", "palettes", "shading", "animation", "tiles"}

// Topics returns the names Topic takes.
func Topics() []string { return slices.Clone(topics) }

// Topic returns a deeper section of the guide.
func Topic(name string) (string, bool) {
	if !slices.Contains(topics, name) {
		return "", false
	}
	return strings.Replace(read(name), "{{library}}\n", library(), 1), true
}

// library is the table of built-in palettes to choose from.
func library() string {
	var b strings.Builder
	b.WriteString("| Name | Colors | Tags | Good for |\n| --- | --- | --- | --- |\n")
	for _, name := range palettes.Names() {
		p, _ := palettes.Describe(name)
		fmt.Fprintf(&b, "| `%s` | %d | %s | %s |\n", p.Name, p.Colors, strings.Join(p.Tags, ", "), p.GoodFor)
	}
	return b.String()
}

// topicSummary is the first paragraph of a topic, below its title.
func topicSummary(text string) string {
	_, rest, _ := strings.Cut(text, "\n\n")
	p, _, _ := strings.Cut(rest, "\n\n")
	return strings.TrimSuffix(strings.Join(strings.Fields(p), " "), ".")
}

func read(name string) string {
	data, err := texts.ReadFile("text/" + name + ".md")
	if err != nil {
		panic(err) // the files are embedded, so only a wrong name can fail
	}
	return string(data)
}

// Guide returns the agent manual: the hand-written notes around the
// cheat sheet generated from the specs.
func (c *Catalog) Guide() string {
	return strings.Replace(read("guide"), "{{commands}}\n", c.cheatSheet(), 1)
}

// maxSheetFlags is how many flags a line of the cheat sheet spells out. A
// command with more points at its help page.
const maxSheetFlags = 12

// cheatSheet is one line per command, by group.
func (c *Catalog) cheatSheet() string {
	var b strings.Builder
	c.groups(func(group string, entries []Entry) {
		fmt.Fprintf(&b, "%s:\n", group)
		for _, e := range entries {
			b.WriteString("  " + sheetLine(e) + "\n")
		}
	})
	return b.String()
}

// sheetLine is e's line of the cheat sheet.
func sheetLine(e Entry) string {
	line := e.usage()
	var flags []string
	for _, a := range e.Spec.Args {
		switch {
		case a.Short != "" && strings.Contains(line, " -"+a.Short+" "):
			// a needed flag, which the usage line already has
		case a.Flag && !added(e.Spec, a.Name):
			flags = append(flags, sheetFlag(a))
		case !a.Flag && a.Kind == ops.KindEnum:
			line = strings.Replace(line, "<"+a.Name+">", "<"+strings.Join(a.Enum, "|")+">", 1)
		}
	}
	if len(flags) > maxSheetFlags {
		flags = []string{"[flags: pxo help " + e.Spec.Name + "]"}
	}
	line = strings.Join(append([]string{line}, flags...), " ")
	if e.Spec.Mask {
		line += " *"
	}
	return line
}

// GroupPage lists the commands whose names start with word (`layer`), or
// is empty when there are none.
func (c *Catalog) GroupPage(word string) string {
	var b strings.Builder
	for _, e := range c.Entries {
		if strings.HasPrefix(e.Spec.Name, word+" ") {
			fmt.Fprintf(&b, "- `pxo %s`: %s\n", strings.TrimSuffix(sheetLine(e), " *"), escape(e.Spec.Summary))
		}
	}
	if b.Len() == 0 {
		return ""
	}
	return "# " + word + "\n\n" + b.String() + "\n`pxo help " + word + " <name>` has the details of one.\n"
}

// added reports whether the registry gave the op the flag called name; the
// cheat sheet marks those with one star instead.
func added(s ops.Spec, name string) bool {
	return s.Sym && name == ops.NoSymArg.Name ||
		s.Mask && (name == ops.MaskArg.Name || name == ops.LayerArg.Name || name == ops.FrameArg.Name)
}

func sheetFlag(a ops.ArgSpec) string {
	name := "--" + a.Name
	if a.Short != "" {
		name = "-" + a.Short
	}
	switch {
	case a.Kind == ops.KindBool && a.Default == "true":
		name += "=false" // already on, so this is the only way to use it
	case a.Kind == ops.KindBool:
	case a.Kind == ops.KindEnum:
		name += " " + strings.Join(a.Enum, "|")
	case a.Default != "":
		name += " " + a.Default
	default:
		name += " " + a.Kind.String()
	}
	return "[" + name + "]"
}
