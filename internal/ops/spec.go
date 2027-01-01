package ops

// ArgKind is the type of an op argument. The CLI, batch parser, MCP schema
// and guide all derive their parsing and docs from it.
type ArgKind int

// Argument kinds. The text forms are in docs/cli.md (coordinates and
// geometry) and docs/palettes.md (colors).
const (
	KindString    ArgKind = iota // free text
	KindInt                      // integer
	KindBool                     // flag without a value
	KindEnum                     // one of ArgSpec.Enum
	KindPoint                    // x,y
	KindSize                     // w,h or wxh
	KindRect                     // x,y,w,h
	KindColor                    // color syntax, resolved against the document by the op
	KindGrid                     // a letter grid block
	KindArea                     // x,y,w,h, x,y w,h, or x,y for one pixel
	KindHalfPoint                // x,y where each number is whole or .5
	KindNumber                   // a decimal number with at most 4 fractional digits
	KindMask                     // a %region, or a layer name or index
	KindFile                     // the path of a file to read (File)
)

var kindNames = [...]string{"string", "int", "bool", "enum", "point", "size", "rect", "color", "grid", "area", "halfpoint", "number", "mask", "file"}

// String returns the kind's schema name, such as "point".
func (k ArgKind) String() string {
	if k < 0 || int(k) >= len(kindNames) {
		return "unknown"
	}
	return kindNames[k]
}

// ArgSpec describes one argument. Positional arguments are taken in the order
// they appear in Spec.Args; flags are named.
type ArgSpec struct {
	Name     string
	Kind     ArgKind
	Flag     bool     // --name; otherwise positional
	Short    string   // one-letter flag alias, optional
	Required bool     // only for positionals; flags are always optional
	Repeat   bool     // repeated positionals repeat together as one group
	Min      int      // least number of repetitions of a one-member repeat group
	Default  string   // default in text form, shown in help and omitted from logged lines
	Enum     []string // allowed values for KindEnum; for KindRect, words taken in place of a rect
	Help     string
	// Several is an example value of a flag that takes several items in one
	// value, for the hint when the flag is given twice.
	Several string
	// Source says that the value names another document, and what the op takes
	// from it.
	Source Source
}

// Source is what an argument takes from another document (see Inline).
type Source int

// The sources of an argument.
const (
	SourceNone    Source = iota
	SourcePart           // a string that is, or may be, a part of one: house.pxo:door
	SourceParts          // a file: its parts and its palette
	SourcePalette        // a file: its palette
)

// Spec describes an op. It is the single source for the op's CLI command,
// batch syntax, MCP tool, schema entry and guide section.
type Spec struct {
	Name     string // "rect"
	Group    string // "draw"
	Summary  string
	Args     []ArgSpec
	Examples []string
	Mutates  bool // false for observation ops such as show and get
	// Creates marks an op that makes a new document instead of changing one.
	// It has a required positional called file, the document; the op
	// implements Creator.
	Creates bool
	// Sym marks a drawing op that the document's symmetry mirrors
	// (docs/drawing.md#symmetry-done). The registry gives it the --no-sym flag,
	// and Run mirrors the pixels each call writes.
	Sym bool
	// Mask marks an op that writes pixels of the target cel and so takes
	// --mask. The registry adds the flag, and Run limits the call's
	// writes to the mask.
	Mask bool
}

// Arg returns the spec of the argument called name.
func (s *Spec) Arg(name string) (ArgSpec, bool) {
	for _, a := range s.Args {
		if a.Name == name {
			return a, true
		}
	}
	return ArgSpec{}, false
}
