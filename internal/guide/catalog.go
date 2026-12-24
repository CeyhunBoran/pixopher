// Package guide describes pixopher's commands: the JSON schema, one
// reference page per command, the published reference and the agent manual.
// Everything about a command comes from its ops.Spec, so none of it can
// drift from what the command takes. The craft notes in text/ are written by
// hand, and a test in cli runs every command they show.
package guide

import (
	"cmp"
	"slices"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// Kind says what a command does to a document.
type Kind string

// Command kinds.
const (
	Change  Kind = "change"  // an op that changes the document
	Read    Kind = "read"    // an op that only looks at it
	Create  Kind = "create"  // an op that makes a new document
	Command Kind = "command" // not an op: history, files, or running others
)

// KindOf returns the kind of an op's command.
func KindOf(s ops.Spec) Kind {
	switch {
	case s.Creates:
		return Create
	case s.Mutates:
		return Change
	}
	return Read
}

// Entry is one command.
type Entry struct {
	Spec ops.Spec
	Kind Kind
	// Common names the set of flags in Catalog.Common that the command
	// takes besides its own.
	Common string
	// Usage replaces the usage line made from Spec, without `pxo`.
	Usage string
}

// Catalog is every command that is described by a spec.
type Catalog struct {
	Entries []Entry
	// Common holds the sets of common flags by name.
	Common map[string][]ops.ArgSpec
	// tools is set when the reader calls tools and has no command line.
	tools map[string]Tool
}

// Tool is how a reader who calls tools runs a command that is a tool.
type Tool struct {
	Call    string        // the tool, in Markdown
	Fields  []ops.ArgSpec // all it takes
	Returns string        // a sentence or two
}

// ImportJSON is a sample of what import prints with --json.
const ImportJSON = "`{\"ok\":true,\"rev\":0,\"changed\":46,\"bbox\":[0,0,8,8],\"size\":[8,8],\"scale\":4,\"colors\":5,\"warnings\":[]}`"

// ForTools is c for a reader who has no command line and calls tools: tools
// describes the commands that are tools, by name, and change has the common
// fields of the ops that go in a script.
func (c *Catalog) ForTools(tools map[string]Tool, change []ops.ArgSpec) *Catalog {
	return &Catalog{Entries: c.Entries, Common: map[string][]ops.ArgSpec{string(Change): change}, tools: tools}
}

// groupOrder is the order groups are listed in, the way a sprite is made.
// Groups it doesn't name come last.
var groupOrder = []string{
	"document", "draw", "symmetry", "parts", "markers", "effects", "transforms", "palette",
	"layers", "frames", "cels", "tags", "observe", "batch", "history", "output",
}

// New returns the catalogue of entries, sorted by group and name.
func New(entries []Entry, common map[string][]ops.ArgSpec) *Catalog {
	entries = slices.Clone(entries)
	rank := func(g string) int {
		if i := slices.Index(groupOrder, g); i >= 0 {
			return i
		}
		return len(groupOrder)
	}
	slices.SortFunc(entries, func(a, b Entry) int {
		return cmp.Or(
			cmp.Compare(rank(a.Spec.Group), rank(b.Spec.Group)),
			strings.Compare(a.Spec.Group, b.Spec.Group),
			strings.Compare(a.Spec.Name, b.Spec.Name))
	})
	return &Catalog{Entries: entries, Common: common}
}

// Lookup returns the command called name.
func (c *Catalog) Lookup(name string) (Entry, bool) {
	i := slices.IndexFunc(c.Entries, func(e Entry) bool { return e.Spec.Name == name })
	if i < 0 {
		return Entry{}, false
	}
	return c.Entries[i], true
}

// Find returns the commands that words name, in the order given and each
// once, or all of them for no words. A two-word name may be quoted or not,
// and the first word of two-word names (`layer`) names them all, unless it
// is a command itself (`lint`).
func (c *Catalog) Find(words []string) ([]Entry, error) {
	if len(words) == 0 {
		return c.Entries, nil
	}
	words = strings.Fields(strings.Join(words, " "))
	var out []Entry
	add := func(e Entry) {
		if !slices.ContainsFunc(out, func(o Entry) bool { return o.Spec.Name == e.Spec.Name }) {
			out = append(out, e)
		}
	}
	group := "" // the word before, when it named a group
	for i := 0; i < len(words); i++ {
		before := group
		group = ""
		if i+1 < len(words) {
			if e, ok := c.Lookup(words[i] + " " + words[i+1]); ok {
				add(e)
				i++
				continue
			}
		}
		if e, ok := c.Lookup(words[i]); ok {
			add(e)
			continue
		}
		found := false
		for _, e := range c.Entries {
			if strings.HasPrefix(e.Spec.Name, words[i]+" ") {
				add(e)
				found = true
			}
		}
		if !found {
			return nil, c.Unknown(strings.TrimSpace(before + " " + words[i]))
		}
		group = words[i]
	}
	return out, nil
}

// Unknown is the error for a name that is no command, with a hint when
// one is close.
func (c *Catalog) Unknown(name string) *errs.Error {
	names := make([]string, len(c.Entries))
	for i, e := range c.Entries {
		names[i] = e.Spec.Name
	}
	err := errs.New(errs.Usage, "unknown command %q", name)
	for _, n := range names {
		if strings.HasSuffix(n, " "+name) { // the second word alone
			return err.WithHint("did you mean %q?", n)
		}
	}
	if best := color.Closest(name, names); best != "" {
		return err.WithHint("did you mean %q?", best)
	}
	return err.WithHint("`pxo guide` lists the commands")
}

// usage is e's usage line, without flags and `pxo`.
func (e Entry) usage() string {
	if e.Usage != "" {
		return e.Usage
	}
	return Usage(e.Spec.Name, e.Spec)
}

// groups calls f with each run of entries of one group.
func (c *Catalog) groups(f func(group string, entries []Entry)) {
	for i := 0; i < len(c.Entries); {
		j := i
		for j < len(c.Entries) && c.Entries[j].Spec.Group == c.Entries[i].Spec.Group {
			j++
		}
		f(c.Entries[i].Spec.Group, c.Entries[i:j])
		i = j
	}
}

// Usage is a usage line: `rect <rect> <color>`-style, with `[name]` for
// optional and `...` for repeated positionals. Flags are left out.
func Usage(name string, spec ops.Spec) string {
	parts := []string{name}
	var group, tail []string
	required, least := false, 0
	for _, a := range spec.Args {
		switch {
		case a.Flag:
		case a.Repeat:
			group = append(group, "<"+a.Name+">")
			required, least = a.Required, a.Min
		case len(group) > 0:
			tail = append(tail, "<"+a.Name+">")
		case a.Required:
			parts = append(parts, "<"+a.Name+">")
		default:
			parts = append(parts, "["+a.Name+"]")
		}
	}
	if len(group) > 0 {
		// A repeat group: `<at> <color> [<at> <color> ...]`, written
		// Min times when it has a minimum.
		one := strings.Join(group, " ")
		if required {
			for range max(least, 1) {
				parts = append(parts, one)
			}
		}
		parts = append(parts, "["+one+" ...]")
	}
	return strings.Join(append(parts, tail...), " ")
}
