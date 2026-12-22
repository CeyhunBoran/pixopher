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
	fmt.Fprintf(&b, "# %s\n\n%s.\n\n```\npxo %s [flags]\n```\n", e.Spec.Name, escape(e.Spec.Summary), e.usage())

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
	list("Arguments", e.Spec.Args, false)
	list("Flags", e.Spec.Args, true)
	list("Common flags", c.Common[e.Common], true)

	b.WriteString("\n## Values\n\n")
	for k := ops.KindString; k <= ops.KindMask; k++ {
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
	if len(e.Spec.Examples) > 0 {
		b.WriteString("\n## Examples\n\n```sh\n" + strings.Join(e.examples(), "\n") + "\n```\n")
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
	var s string
	switch {
	case e.Common == string(Change):
		s = "One line such as `ok rev 13  +24px  bbox 6,1 4,3`: the new rev, how many pixels changed and the rect around them. " +
			"With `--json`: `{\"ok\":true,\"rev\":13,\"changed\":24,\"bbox\":[6,1,4,3],\"warnings\":[]}`.\n"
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
