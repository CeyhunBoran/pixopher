package guide

import (
	"fmt"
	"slices"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// Page is the full reference of one command in Markdown. `pxo help` prints
// it, and it is the command's page in the published reference.
func (c *Catalog) Page(e Entry) string {
	var b strings.Builder
	tool, isTool := c.tools[e.Spec.Name]
	switch {
	case isTool:
		fmt.Fprintf(&b, "# %s\n\n%s.\n\nCall %s.\n", e.Spec.Name, escape(e.Spec.Summary), tool.Call)
	case c.tools != nil:
		fmt.Fprintf(&b, "# %s\n\n%s.\n\n```\n%s [flags]\n```\n", e.Spec.Name, escape(e.Spec.Summary), e.usage())
	default:
		fmt.Fprintf(&b, "# %s\n\n%s.\n\n```\npxo %s [flags]\n```\n", e.Spec.Name, escape(e.Spec.Summary), e.usage())
	}

	kinds := map[ops.ArgKind]bool{}
	list := func(title string, specs []ops.ArgSpec, flag bool) {
		first := true
		for _, a := range specs {
			if a.Flag != flag {
				continue
			}
			if first {
				fmt.Fprintf(&b, "\n## %s\n\n", title)
				first = false
			}
			kinds[a.Kind] = true
			b.WriteString(argLine(a))
		}
	}
	if isTool {
		b.WriteString("\n## Fields\n\n")
		for _, a := range tool.Fields {
			kinds[a.Kind] = true
			b.WriteString(fieldLine(a))
		}
	} else {
		list("Arguments", e.Spec.Args, false)
		list("Flags", e.Spec.Args, true)
	}
	switch {
	case c.tools == nil:
		list("Common flags", c.Common[e.Common], true)
	case !isTool && e.Common == string(Change):
		b.WriteString("\n## Fields of pixopher_run\n\nThese are for the whole script:\n\n")
		for _, a := range c.Common[e.Common] {
			b.WriteString(fieldLine(a))
		}
	}

	b.WriteString("\n## Values\n\n")
	for k := ops.KindString; k <= ops.KindFile; k++ {
		if kinds[k] && k != ops.KindString && k != ops.KindInt && k != ops.KindBool && k != ops.KindEnum {
			fmt.Fprintf(&b, "- `%s`: %s\n", k, escape(typeDocs[k].long))
		}
	}
	if strings.HasSuffix(b.String(), "## Values\n\n") {
		s := strings.TrimSuffix(b.String(), "\n## Values\n\n")
		b.Reset()
		b.WriteString(s)
	}

	b.WriteString("\n## Output\n\n" + c.output(e))
	if examples := e.examples(); len(examples) > 0 && !isTool {
		if c.tools != nil {
			for i, l := range examples {
				examples[i] = strings.TrimPrefix(strings.ReplaceAll(l, " --json", ""), "pxo ")
			}
		}
		b.WriteString("\n## Examples\n\n```sh\n" + strings.Join(examples, "\n") + "\n```\n")
	}
	var related []string
	for _, o := range c.Entries {
		if o.Spec.Group == e.Spec.Group && o.Spec.Name != e.Spec.Name {
			related = append(related, "`"+o.Spec.Name+"`")
		}
	}
	if len(related) > 0 {
		fmt.Fprintf(&b, "\nRelated: %s\n", strings.Join(related, ", "))
	}
	return b.String()
}

// output says what the command prints and whether scripts can use it.
func (c *Catalog) output(e Entry) string {
	if c.tools != nil {
		return c.toolOutput(e)
	}
	var s string
	switch {
	case e.Spec.Name == "ramp gen":
		s = "One line such as `ok rev 13  +0px`, then the ramp as `palette list` shows it, with the base step in brackets: `ramp gem  b [c] d e`. " +
			"With `--json`: `{\"ok\":true,\"rev\":13,\"changed\":0,\"ramp\":{\"steps\":[\"b\",\"c\",\"d\",\"e\"],\"base\":1},\"warnings\":[]}`, " +
			"where `base` counts from 0. `run` doesn't report the ramps its script makes; `palette list` shows them.\n"
	case e.Common == string(Change):
		s = "One line such as `ok rev 13  +24px  bbox 6,1 4,3`: the new rev, how many pixels changed and the rect around them. " +
			"With `--json`: `{\"ok\":true,\"rev\":13,\"changed\":24,\"bbox\":[6,1,4,3],\"warnings\":[]}`.\n"
	case e.Spec.Name == "import":
		s = "One line such as `ok rev 0  +46px  bbox 0,0 8,8  size 8x8  scale 4  colors 5`. With `--json`: " + ImportJSON +
			". The scale is there with `--detect-scale`.\n"
	case e.Kind == Create:
		s = "One line such as `ok rev 0  +0px`. With `--json`: `{\"ok\":true,\"rev\":0,\"changed\":0,\"warnings\":[]}`.\n"
	case slices.ContainsFunc(c.Common[e.Common], func(a ops.ArgSpec) bool { return a.Name == "json" }):
		s = "Text for reading. With `--json`, one line of JSON that starts with `\"ok\":true`.\n"
	default:
		s = "Draws in the terminal; there is no `--json`.\n"
	}
	if e.Kind == Change {
		s += "\nIn a `pxo run` script, write the same line without `pxo` and without the common flags.\n"
	}
	return s
}

// toolOutput is output for a reader who calls tools.
func (c *Catalog) toolOutput(e Entry) string {
	if t, ok := c.tools[e.Spec.Name]; ok {
		return t.Returns + "\n"
	}
	switch e.Kind {
	case Change:
		return "It is a line in the script of `pixopher_run`, which returns one line of JSON: the new rev, how many pixels changed and the rect around them.\n"
	case Read:
		return "Give it to `pixopher_read` as its `command`. It returns one line of JSON that starts with `\"ok\":true`.\n"
	}
	return "It needs a terminal, so there is no tool for it.\n"
}

// fieldLine describes the field of a tool.
func fieldLine(a ops.ArgSpec) string {
	parts := []string{TypeText(a)}
	if a.Required {
		parts = append(parts, "required")
	}
	if a.Help != "" {
		parts = append(parts, a.Help)
	}
	line := "- `" + strings.ReplaceAll(a.Name, "-", "_") + "`: " + escape(strings.Join(parts, "; "))
	if a.Default != "" {
		line += " (default `" + a.Default + "`)"
	}
	return line + "\n"
}

func argLine(a ops.ArgSpec) string {
	name := "<" + a.Name + ">"
	if a.Flag {
		name = "--" + a.Name
		if a.Kind != ops.KindBool {
			name += " <" + a.Kind.String() + ">"
		}
		if a.Short != "" {
			name = "-" + a.Short + ", " + name
		}
	}
	var parts []string
	if !a.Flag || a.Kind == ops.KindEnum {
		parts = append(parts, TypeText(a))
	}
	if a.Help != "" {
		parts = append(parts, a.Help)
	}
	if !a.Flag && !a.Required && a.Default == "" {
		parts = append(parts, "optional")
	}
	if a.Repeat {
		parts = append(parts, "can repeat")
	}
	line := "- `" + name + "`"
	if len(parts) > 0 {
		line += ": " + escape(strings.Join(parts, "; "))
	}
	if a.Default != "" {
		line += " (default `" + a.Default + "`)"
	}
	return line + "\n"
}

// escape keeps Markdown from reading `<name>` in prose as an HTML tag and
// `*` as emphasis, by putting words that hold them in code spans. Words
// that are already in a code span are left alone.
func escape(s string) string {
	parts := strings.Split(s, "`")
	for i := 0; i < len(parts); i += 2 {
		words := strings.Split(parts[i], " ")
		for j, w := range words {
			if !strings.ContainsAny(w, "<*") {
				continue
			}
			core := strings.TrimRight(w, ".,;:)")
			lead := core[:len(core)-len(strings.TrimLeft(core, "("))]
			words[j] = lead + "`" + core[len(lead):] + "`" + w[len(core):]
		}
		parts[i] = strings.Join(words, " ")
	}
	return strings.Join(parts, "`")
}
