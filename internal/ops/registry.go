package ops

import (
	"fmt"
	"slices"
	"strings"
)

// Registry holds ops by name.
type Registry struct {
	ops map[string]Op
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry { return &Registry{ops: map[string]Op{}} }

// Default is the registry of built-in ops. The CLI, batch scripts, MCP,
// schema and guide are generated from it.
var Default = NewRegistry()

// Register adds op. It panics on an invalid spec, an op whose kind doesn't
// match its spec, or a duplicate name, since all are programming errors
// caught by any test that loads the registry.
func (r *Registry) Register(op Op) {
	s := op.Spec()
	if err := s.check(); err != nil {
		panic(err)
	}
	if err := checkKind(op, s); err != nil {
		panic(err)
	}
	if _, dup := r.ops[s.Name]; dup {
		panic(fmt.Sprintf("ops: duplicate op %q", s.Name))
	}
	if s.Sym || s.Mask {
		if !s.Mutates || s.Creates {
			panic(fmt.Sprintf("ops: %s: only a mutating op that changes a document can take symmetry or a mask", s.Name))
		}
		for _, a := range []struct {
			on  bool
			arg ArgSpec
		}{{s.Sym, NoSymArg}, {s.Mask, MaskArg}, {s.Mask, LayerArg}, {s.Mask, FrameArg}} {
			if _, ok := s.Arg(a.arg.Name); a.on && ok {
				panic(fmt.Sprintf("ops: %s: the registry adds %q to this op", s.Name, a.arg.Name))
			}
		}
		op = flagOp{Mutator: op.(Mutator), sym: s.Sym, mask: s.Mask}
	}
	r.ops[s.Name] = op
}

// Lookup returns the op called name.
func (r *Registry) Lookup(name string) (Op, bool) {
	op, ok := r.ops[name]
	return op, ok
}

// All returns every op, sorted by group and then name.
func (r *Registry) All() []Op {
	all := make([]Op, 0, len(r.ops))
	for _, op := range r.ops {
		all = append(all, op)
	}
	slices.SortFunc(all, func(a, b Op) int {
		sa, sb := a.Spec(), b.Spec()
		if c := strings.Compare(sa.Group, sb.Group); c != 0 {
			return c
		}
		return strings.Compare(sa.Name, sb.Name)
	})
	return all
}

// checkKind checks that op implements the interface its spec asks for:
// Mutator when it mutates, Creator when it creates, Observer otherwise.
func checkKind(op Op, s Spec) error {
	_, mut := op.(Mutator)
	_, obs := op.(Observer)
	_, cre := op.(Creator)
	switch {
	case mut && obs:
		return fmt.Errorf("ops: %s: an op is a Mutator or an Observer, not both", s.Name)
	case s.Mutates && !mut:
		return fmt.Errorf("ops: %s: a mutating op must implement Mutator", s.Name)
	case !s.Mutates && !obs:
		return fmt.Errorf("ops: %s: an observation op must implement Observer", s.Name)
	case s.Creates && !cre:
		return fmt.Errorf("ops: %s: a creating op must implement Creator", s.Name)
	}
	return nil
}

// check reports spec mistakes that would break CLI or schema generation.
func (s *Spec) check() error {
	if s.Name == "" || s.Group == "" || s.Summary == "" {
		return fmt.Errorf("ops: spec %q needs a name, group and summary", s.Name)
	}
	seen := map[string]bool{}
	optional, repeat, tail := false, false, false
	for i, a := range s.Args {
		switch {
		case a.Name == "":
			return fmt.Errorf("ops: %s: argument %d has no name", s.Name, i)
		case seen[a.Name]:
			return fmt.Errorf("ops: %s: duplicate argument %q", s.Name, a.Name)
		case a.Kind < KindString || a.Kind > KindFile:
			return fmt.Errorf("ops: %s: argument %q has an unknown kind", s.Name, a.Name)
		case a.Kind == KindEnum && len(a.Enum) == 0:
			return fmt.Errorf("ops: %s: enum argument %q has no values", s.Name, a.Name)
		case a.Flag && (a.Required || a.Repeat):
			return fmt.Errorf("ops: %s: flag %q cannot be required or repeated", s.Name, a.Name)
		case !a.Flag && a.Short != "":
			return fmt.Errorf("ops: %s: positional %q cannot have a short flag", s.Name, a.Name)
		case !a.Flag && a.Kind == KindBool:
			return fmt.Errorf("ops: %s: bool argument %q must be a flag", s.Name, a.Name)
		case len(a.Short) > 1 || a.Short != "" && isDigit(a.Short[0]):
			return fmt.Errorf("ops: %s: short flag %q must be one non-digit character", s.Name, a.Short)
		case a.Default != "" && a.Required:
			return fmt.Errorf("ops: %s: required argument %q cannot have a default", s.Name, a.Name)
		case a.Min < 0 || a.Min > 0 && !a.Repeat:
			return fmt.Errorf("ops: %s: only a repeated positional may have a minimum, and it is not negative", s.Name)
		}
		if a.Default != "" {
			toks := strings.Fields(a.Default)
			if a.Flag {
				toks = []string{a.Default}
			}
			if _, n, err := parseValue(a, toks); err != nil || n != len(toks) {
				return fmt.Errorf("ops: %s: bad default %q for %q", s.Name, a.Default, a.Name)
			}
		}
		seen[a.Name] = true
		if a.Flag {
			continue
		}
		if a.Required && optional {
			return fmt.Errorf("ops: %s: required positional %q follows an optional one", s.Name, a.Name)
		}
		if !a.Required {
			optional = true
		}
		switch {
		case a.Repeat && tail:
			return fmt.Errorf("ops: %s: positionals repeat as one group, but %q starts a second", s.Name, a.Name)
		case a.Repeat:
			repeat = true
		case repeat:
			// A fixed positional after the group (polyline's color) is
			// taken from the end of the line, one token each.
			tail = true
			if a.Kind == KindRect || a.Kind == KindArea || !a.Required {
				return fmt.Errorf("ops: %s: positional %q after a repeat group must be required and take one token", s.Name, a.Name)
			}
		}
	}
	return s.checkGroup()
}

// checkGroup checks the repeat group: its members are all required
// or all optional, only a one-member group may have a default or a
// minimum, and a group with a minimum is required.
func (s *Spec) checkGroup() error {
	group, _ := s.group()
	for _, a := range group {
		if a.Required != group[0].Required {
			return fmt.Errorf("ops: %s: repeated positionals must all be required or all optional", s.Name)
		}
		if (a.Default != "" || a.Min > 0) && len(group) > 1 {
			return fmt.Errorf("ops: %s: repeated positional %q in a group cannot have a default or a minimum", s.Name, a.Name)
		}
		if a.Min > 0 && !a.Required {
			return fmt.Errorf("ops: %s: repeated positional %q with a minimum must be required", s.Name, a.Name)
		}
	}
	if s.Creates {
		pos := s.positionals()
		i := slices.IndexFunc(pos, func(a ArgSpec) bool { return a.Name == "file" })
		if !s.Mutates || i < 0 || pos[i].Kind != KindString || !pos[i].Required || pos[i].Repeat {
			return fmt.Errorf("ops: %s: a creating op mutates and takes a required string positional \"file\"", s.Name)
		}
	}
	return nil
}

// positionals returns the positional arguments in order.
func (s *Spec) positionals() []ArgSpec {
	var out []ArgSpec
	for _, a := range s.Args {
		if !a.Flag {
			out = append(out, a)
		}
	}
	return out
}

// group returns the repeat group (the positionals marked Repeat, which
// are next to each other) and the fixed positionals after it, the tail.
// Both are empty when nothing repeats.
func (s *Spec) group() (group, tail []ArgSpec) {
	pos := s.positionals()
	i := slices.IndexFunc(pos, func(a ArgSpec) bool { return a.Repeat })
	if i < 0 {
		return nil, nil
	}
	j := i
	for j < len(pos) && pos[j].Repeat {
		j++
	}
	return pos[i:j], pos[j:]
}

// head returns the fixed positionals before the repeat group, or all of
// them when nothing repeats.
func (s *Spec) head() []ArgSpec {
	pos := s.positionals()
	group, tail := s.group()
	return pos[:len(pos)-len(group)-len(tail)]
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
