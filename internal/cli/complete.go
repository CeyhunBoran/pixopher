package cli

import (
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// completeArgs completes the values of a command that ops.Split parses, from what
// its specs allow and what the document has. cobra completes the names of the
// flags, and values only for the flags that it parses itself.
func (st *state) completeArgs(own, common []ops.ArgSpec) cobra.CompletionFunc {
	specs := append(slices.Clone(own), common...)
	return func(_ *cobra.Command, tokens []string, word string) ([]cobra.Completion, cobra.ShellCompDirective) {
		const values = cobra.ShellCompDirectiveNoFileComp
		if waiting := waitingFlag(specs, tokens); waiting != nil {
			return st.completeValue(*waiting, specs, tokens[:len(tokens)-1])
		}
		if name, _, ok := strings.Cut(word, "="); ok && strings.HasPrefix(word, "--") {
			for _, a := range specs {
				if a.Flag && "--"+a.Name == name {
					list, dir := st.completeValue(a, specs, tokens)
					for i := range list {
						list[i] = name + "=" + list[i]
					}
					return list, dir
				}
			}
			return nil, values
		}
		if strings.HasPrefix(word, "-") {
			return nil, values // cobra adds the names of the flags
		}
		pos, _, err := ops.Split(specs, tokens)
		if err != nil {
			return nil, cobra.ShellCompDirectiveDefault
		}
		if len(pos) > 0 && strings.HasSuffix(pos[0], engine.Ext) {
			pos = pos[1:]
		}
		for _, a := range own {
			if a.Flag {
				continue
			}
			if len(pos) == 0 {
				list, dir := st.completeValue(a, specs, tokens)
				if len(tokens) == 0 {
					dir = cobra.ShellCompDirectiveDefault // the document can come first
				}
				return list, dir
			}
			pos = pos[taken(a, pos):]
		}
		return nil, cobra.ShellCompDirectiveDefault
	}
}

// waitingFlag returns the last flag of tokens when its value is still to come.
func waitingFlag(specs []ops.ArgSpec, tokens []string) (waiting *ops.ArgSpec) {
	for _, t := range tokens {
		if waiting != nil {
			waiting = nil // t is its value
			continue
		}
		if t == "--" {
			break
		}
		for i, a := range specs {
			if a.Flag && a.Kind != ops.KindBool && (t == "--"+a.Name || a.Short != "" && t == "-"+a.Short) {
				waiting = &specs[i]
			}
		}
	}
	return waiting
}

// taken is how many of the positionals pos the argument a takes: a rect can be
// written as one token or as two, `2,1 8,8`.
func taken(a ops.ArgSpec, pos []string) int {
	if (a.Kind == ops.KindRect || a.Kind == ops.KindArea) && len(pos) > 1 &&
		strings.Count(pos[0], ",") < 3 && !strings.HasPrefix(pos[0], "%") && strings.Contains(pos[1], ",") {
		return 2
	}
	return 1
}

// completeValue completes the value of a. tokens is the command line without it,
// which names the document.
func (st *state) completeValue(a ops.ArgSpec, specs []ops.ArgSpec, tokens []string) ([]cobra.Completion, cobra.ShellCompDirective) {
	const values = cobra.ShellCompDirectiveNoFileComp
	switch a.Kind {
	case ops.KindEnum:
		return a.Enum, values
	case ops.KindFile:
		return nil, cobra.ShellCompDirectiveDefault
	case ops.KindColor, ops.KindMask:
	case ops.KindString:
		if a.Name != ops.LayerArg.Name {
			return nil, cobra.ShellCompDirectiveDefault // may be a file
		}
	default:
		return nil, values
	}
	d := st.completionDoc(specs, tokens)
	if d == nil {
		return nil, values
	}
	var out []cobra.Completion
	if a.Kind == ops.KindColor {
		for _, e := range d.Palette.Entries {
			out = append(out, e.Name)
		}
		return out, values
	}
	if a.Kind == ops.KindMask {
		for _, name := range doc.SortedKeys(d.Regions) {
			out = append(out, "%"+name)
		}
	}
	for _, l := range d.Layers {
		out = append(out, l.Name)
	}
	return out, values
}

// completionDoc is the document that the command line so far is about, or nil.
func (st *state) completionDoc(specs []ops.ArgSpec, tokens []string) *doc.Doc {
	pos, flags, err := ops.Split(specs, tokens)
	if err != nil {
		return nil
	}
	file := flags["file"]
	if file == "" && len(pos) > 0 && strings.HasSuffix(pos[0], engine.Ext) {
		file = pos[0]
	}
	path, err := engine.ResolveFile(file, st.cfg.getenv("PIXOPHER_FILE"))
	if err != nil {
		return nil
	}
	d, err := engine.Direct{}.Load(path)
	if err != nil {
		return nil
	}
	return d
}
