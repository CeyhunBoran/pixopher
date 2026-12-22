package guide

import "github.com/CeyhunBoran/pixopher/internal/ops"

// Schema is the output of `pxo schema` (docs/cli.md#describing-itself-done).
// Its shape is public API.
type Schema struct {
	OK       bool                   `json:"ok"`
	Types    map[string]string      `json:"types"`  // the syntax of each type used below
	Common   map[string][]SchemaArg `json:"common"` // sets of flags that commands share
	Commands []SchemaCommand        `json:"commands"`
}

// SchemaCommand is one command of a Schema.
type SchemaCommand struct {
	Name     string      `json:"name"`
	Group    string      `json:"group"`
	Kind     Kind        `json:"kind"`
	Script   bool        `json:"script"` // can be a line of a run script
	Summary  string      `json:"summary"`
	Usage    string      `json:"usage"`
	Args     []SchemaArg `json:"args"`   // positionals in order, then flags
	Common   string      `json:"common"` // the set in Schema.Common it takes too
	Examples []string    `json:"examples"`
}

// SchemaArg is one argument.
type SchemaArg struct {
	Name     string   `json:"name"` // a flag's without its dashes
	Type     string   `json:"type"`
	Flag     bool     `json:"flag"`
	Short    string   `json:"short,omitempty"`
	Required bool     `json:"required,omitempty"`
	Repeat   bool     `json:"repeat,omitempty"` // repeats, together with its neighbors that do
	Min      int      `json:"min,omitempty"`    // least repetitions, when over 1
	Default  string   `json:"default,omitempty"`
	Enum     []string `json:"enum,omitempty"`  // every allowed value
	Words    []string `json:"words,omitempty"` // words allowed besides values of the type
	Help     string   `json:"help,omitempty"`
}

// Schema describes entries, with only the types and flag sets they use.
func (c *Catalog) Schema(entries []Entry) Schema {
	s := Schema{OK: true, Types: map[string]string{}, Common: map[string][]SchemaArg{}, Commands: []SchemaCommand{}}
	args := func(specs []ops.ArgSpec) []SchemaArg {
		out := make([]SchemaArg, 0, len(specs))
		for _, flags := range []bool{false, true} {
			for _, a := range specs {
				if a.Flag == flags {
					s.Types[a.Kind.String()] = typeDocs[a.Kind].long
					out = append(out, schemaArg(a))
				}
			}
		}
		return out
	}
	for _, e := range entries {
		if _, ok := s.Common[e.Common]; !ok {
			s.Common[e.Common] = args(c.Common[e.Common])
		}
		s.Commands = append(s.Commands, SchemaCommand{
			Name: e.Spec.Name, Group: e.Spec.Group, Kind: e.Kind, Script: e.Kind == Change,
			Summary: e.Spec.Summary, Usage: "pxo " + e.usage(), Args: args(e.Spec.Args),
			Common: e.Common, Examples: e.examples(),
		})
	}
	return s
}

func schemaArg(a ops.ArgSpec) SchemaArg {
	out := SchemaArg{
		Name: a.Name, Type: a.Kind.String(), Flag: a.Flag, Short: a.Short, Required: a.Required,
		Repeat: a.Repeat, Min: a.Min, Default: a.Default, Help: a.Help,
	}
	if a.Kind == ops.KindEnum {
		out.Enum = a.Enum
	} else {
		out.Words = a.Enum
	}
	return out
}

func (e Entry) examples() []string {
	out := make([]string, len(e.Spec.Examples))
	for i, x := range e.Spec.Examples {
		out[i] = "pxo " + x
	}
	return out
}
