package ops

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// Parse parses command-line style tokens (positionals and flags) into Args
// for the arguments in specs. It is Split followed by Build.
func Parse(specs []ArgSpec, tokens []string) (Args, error) {
	pos, flags, err := Split(specs, tokens)
	if err != nil {
		return nil, err
	}
	return Build(specs, pos, flags)
}

// Split separates tokens into positional tokens and raw flag values keyed by
// flag name. Flags are `--name value`, `--name=value`, `-s value` and
// `-s=value`; a bool flag takes no separate value (`--fill`, `--fill=false`).
// A token starting with `-` and a digit is a positional (a negative
// coordinate), and every token after `--` is a positional. Unknown flags and
// flags given twice are usage errors.
func Split(specs []ArgSpec, tokens []string) (pos []string, flags map[string]string, err error) {
	long := map[string]ArgSpec{}
	short := map[string]ArgSpec{}
	for _, a := range specs {
		if !a.Flag {
			continue
		}
		long[a.Name] = a
		if a.Short != "" {
			short[a.Short] = a
		}
	}
	flags = map[string]string{}
	for i := 0; i < len(tokens); i++ {
		t := tokens[i]
		if t == "--" {
			return append(pos, tokens[i+1:]...), flags, nil
		}
		if !isFlag(t) {
			pos = append(pos, t)
			continue
		}
		var (
			a  ArgSpec
			ok bool
		)
		name, val, hasVal := strings.Cut(strings.TrimPrefix(t[1:], "-"), "=")
		if strings.HasPrefix(t, "--") {
			a, ok = long[name]
		} else {
			a, ok = short[name]
		}
		if !ok {
			return nil, nil, unknownFlag(specs, strings.SplitN(t, "=", 2)[0])
		}
		if _, dup := flags[a.Name]; dup {
			e := errs.New(errs.Usage, "--%s is given twice", a.Name).WithArg(a.Name)
			if a.Several != "" {
				e = e.WithHint("put them all in one value: --%s '%s'", a.Name, a.Several)
			}
			return nil, nil, e
		}
		if !hasVal && a.Kind != KindBool {
			if i+1 == len(tokens) {
				return nil, nil, errs.New(errs.Usage, "--%s needs a %s value", a.Name, a.Kind).WithArg(a.Name)
			}
			i++
			val = tokens[i]
		} else if !hasVal {
			val = "true"
		}
		flags[a.Name] = val
	}
	return pos, flags, nil
}

// unknownFlag is the error for a flag, as written, that specs doesn't have.
func unknownFlag(specs []ArgSpec, flag string) error {
	var names []string
	for _, a := range specs {
		if a.Flag {
			names = append(names, a.Name)
		}
	}
	e := errs.New(errs.Usage, "unknown flag %s", flag)
	e.Hint = FlagHint(flag, names)
	return e
}

// FlagHint is the hint for flag, as written, that a command with the long flags
// names doesn't have: the flag it is likely a typo of, or the command that does
// what it asks for. It is "" for anything else.
func FlagHint(flag string, names []string) string {
	switch name := strings.TrimLeft(flag, "-"); {
	case name == "fix" && slices.Contains(names, "fail-on"):
		return "`lint fix` repairs what lint finds"
	case strings.HasPrefix(name, "region-light") && slices.Contains(names, "no-region-lights") && !slices.Contains(names, "region-light"):
		return "`shade --region-light` sets the light of a region, and this command follows it"
	}
	if best := closestFlag(flag, names); best != "" {
		return "did you mean " + best + "?"
	}
	return ""
}

// closestFlag returns the long flag that flag, as written, is likely a typo of,
// with its dashes, or "". names are the long flags without dashes. A long flag
// written with one dash is one too, and so is the start of one flag's name.
func closestFlag(flag string, names []string) string {
	name := strings.TrimLeft(flag, "-")
	if len(name) < 2 {
		return "" // a short flag is close to every other one
	}
	if slices.Contains(names, name) {
		return "--" + name
	}
	var longer []string
	for _, n := range names {
		if strings.HasPrefix(n, name) {
			longer = append(longer, n)
		}
	}
	if len(longer) == 1 {
		return "--" + longer[0]
	}
	// One slip, or two in a long name: a wrong guess is worse than none, as
	// flags such as --any and --file do something else entirely.
	best := color.Closest(name, names)
	if best != "" && (len(name) > 7 || oneSlip(name, best)) {
		return "--" + best
	}
	return ""
}

// oneSlip reports whether a is b with one letter changed, added, left out, or
// swapped with the next one.
func oneSlip(a, b string) bool {
	i := 0
	for i < min(len(a), len(b)) && a[i] == b[i] {
		i++
	}
	ra, rb := a[i:], b[i:]
	tail := func(s string, n int) string { return s[min(n, len(s)):] }
	return tail(ra, 1) == tail(rb, 1) || tail(ra, 1) == rb || ra == tail(rb, 1) ||
		len(ra) > 1 && len(rb) > 1 && ra[0] == rb[1] && ra[1] == rb[0] && ra[2:] == rb[2:]
}

func isFlag(t string) bool {
	return len(t) > 1 && t[0] == '-' && !isDigit(t[1])
}

// Build parses positional tokens and raw flag values (as returned by Split)
// into Args. Missing arguments with a Default get the parsed default; other
// missing optional arguments are absent. A KindRect or KindArea positional
// also accepts the two-token form `x,y w,h`: it takes the next token
// whenever that is a size, so specs don't put a point or size right after
// one. The trailing repeat group
// is parsed by whole repetitions. Malformed values, missing required
// positionals and extra positionals are usage errors naming the argument.
// Flags in flags that specs doesn't declare are ignored.
func Build(specs []ArgSpec, pos []string, flags map[string]string) (Args, error) {
	out := Args{}
	for _, a := range specs {
		if !a.Flag {
			continue
		}
		text, ok := flags[a.Name]
		if !ok {
			if a.Default == "" {
				continue
			}
			text = a.Default
		}
		v, n, err := parseValue(a, []string{text})
		if err != nil {
			return nil, err
		}
		if n != 1 {
			return nil, badValue(a, text)
		}
		out[a.Name] = v
	}
	spec := Spec{Args: specs}
	group, tail := spec.group()
	fixed := spec.head()
	i := 0
	for _, a := range fixed {
		if i == len(pos) {
			if a.Required {
				return nil, missing(a)
			}
			if a.Default != "" {
				v, _, err := parseValue(a, strings.Fields(a.Default))
				if err != nil {
					return nil, err
				}
				out[a.Name] = v
			}
			continue
		}
		v, n, err := parseValue(a, pos[i:])
		if err != nil {
			return nil, err
		}
		out[a.Name] = v
		i += n
	}
	if len(group) > 0 {
		// The tail takes one token each from the end of the line.
		rest := pos[i:]
		if len(rest) < len(tail) {
			rest = nil
		}
		if len(rest) == 1 && len(tail) == 1 && group[0].Required {
			// One token for two arguments is the first, when it can't be the last.
			_, _, first := parseValue(group[0], rest)
			if _, _, last := parseValue(tail[0], rest); first == nil && last != nil {
				e := errs.New(errs.Usage, "missing argument <%s>", tail[0].Name).WithArg(tail[0].Name)
				return nil, e.WithHint("the form is %s", lineForm(fixed, group, tail))
			}
		}
		if err := buildGroup(out, group, rest[:len(rest)-min(len(rest), len(tail))]); err != nil {
			return nil, err
		}
		if n := groupLen(out, group); n < group[0].Min {
			return nil, errs.New(errs.Usage, "need at least %d <%s>, got %d", group[0].Min, group[0].Name, n).
				WithHint("the form is %s", lineForm(fixed, group, tail)).WithArg(group[0].Name)
		}
		for j, a := range tail {
			v, _, err := parseValue(a, rest[len(rest)-len(tail)+j:])
			if err != nil {
				return nil, err
			}
			out[a.Name] = v
		}
		i = len(pos)
	}
	if i < len(pos) {
		return nil, errs.New(errs.Usage, "unexpected argument %q", pos[i])
	}
	return out, nil
}

// buildGroup parses the trailing repeat group from pos: whole
// repetitions of every member in order, each member's values in a slice.
// A partial last repetition is an error, and so is an empty required
// group. An empty optional group gets its default, if it has one.
func buildGroup(out Args, group []ArgSpec, pos []string) error {
	if len(pos) == 0 {
		a := group[0]
		if a.Required {
			return missing(a)
		}
		if a.Default != "" {
			v, _, err := parseValue(a, strings.Fields(a.Default))
			if err != nil {
				return err
			}
			out[a.Name] = appendValue(a.Kind, nil, v)
		}
		return nil
	}
	lists := make([]any, len(group))
	for i := 0; i < len(pos); {
		for j, a := range group {
			if i == len(pos) {
				return errs.New(errs.Usage, "missing argument <%s> to complete the last group", a.Name).
					WithHint("%s repeats as a group: %s", a.Name, groupForm(group)).WithArg(a.Name)
			}
			v, n, err := parseValue(a, pos[i:])
			if err != nil {
				return err
			}
			lists[j] = appendValue(a.Kind, lists[j], v)
			i += n
		}
	}
	for j, a := range group {
		out[a.Name] = lists[j]
	}
	return nil
}

// groupLen returns how many repetitions of group out holds.
func groupLen(out Args, group []ArgSpec) int {
	v, ok := out[group[0].Name]
	if !ok {
		return 0
	}
	return reflect.ValueOf(v).Len()
}

// lineForm returns the positionals' form, such as
// "<point> <point> [<point> ...] <color>".
func lineForm(fixed, group, tail []ArgSpec) string {
	var parts []string
	for _, a := range fixed {
		parts = append(parts, "<"+a.Name+">")
	}
	one := "<" + group[0].Name + ">"
	for range max(group[0].Min, 1) {
		parts = append(parts, one)
	}
	parts = append(parts, "["+one+" ...]")
	for _, a := range tail {
		parts = append(parts, "<"+a.Name+">")
	}
	return strings.Join(parts, " ")
}

func groupForm(group []ArgSpec) string {
	names := make([]string, len(group))
	for i, a := range group {
		names[i] = "<" + a.Name + ">"
	}
	one := strings.Join(names, " ")
	return one + " [" + one + " ...]"
}

func missing(a ArgSpec) error {
	return errs.New(errs.Usage, "missing argument <%s>", a.Name).WithArg(a.Name)
}

// Missing reports whether err is Build's error for the missing required
// positional called name. The CLI then reads a grid from stdin.
func Missing(err error, name string) bool {
	e, ok := errors.AsType[*errs.Error](err)
	return ok && e.Code == errs.Usage && e.Arg == name && e.Message == "missing argument <"+name+">"
}

// parseValue parses the value of a from the start of tokens and returns how
// many tokens it used: one, or two for the `x,y w,h` rect form.
func parseValue(a ArgSpec, tokens []string) (any, int, error) {
	t := tokens[0]
	switch a.Kind {
	case KindPoint, KindRect, KindArea, KindHalfPoint, KindMask:
		if isRef(t) {
			return parseRef(a, tokens)
		}
	}
	// A rect argument may take words in place of a rect (crop auto).
	if a.Kind == KindRect && slices.Contains(a.Enum, t) {
		return t, 1, nil
	}
	switch a.Kind {
	case KindString:
		return t, 1, nil
	case KindFile:
		if t == "" {
			return nil, 0, errs.New(errs.Usage, "empty path for %s", a.Name).WithArg(a.Name)
		}
		return &File{Path: t}, 1, nil
	case KindMask:
		// A layer: an index or a name. Whether it exists is checked when
		// the call runs.
		if !isIndex(t) && !doc.ValidName(t) {
			return nil, 0, badValue(a, t)
		}
		return t, 1, nil
	case KindColor:
		if t == "" {
			return nil, 0, errs.New(errs.Usage, "empty color for %s", a.Name).WithArg(a.Name)
		}
		return t, 1, nil
	case KindEnum:
		if slices.Contains(a.Enum, t) {
			return t, 1, nil
		}
		return nil, 0, errs.New(errs.Usage, "bad %s %q", a.Name, t).
			WithHint("use one of: %s", strings.Join(a.Enum, ", ")).WithArg(a.Name)
	case KindInt:
		n, err := strconv.Atoi(t)
		if err != nil {
			return nil, 0, badValue(a, t)
		}
		return n, 1, nil
	case KindBool:
		b, err := strconv.ParseBool(t)
		if err != nil {
			return nil, 0, badValue(a, t)
		}
		return b, 1, nil
	case KindPoint:
		n, ok := ints(t, 2)
		if !ok {
			return nil, 0, badValue(a, t)
		}
		return doc.Point{X: n[0], Y: n[1]}, 1, nil
	case KindSize:
		s, ok := parseSize(t)
		if !ok {
			return nil, 0, badValue(a, t)
		}
		return s, 1, nil
	case KindRect:
		if n, ok := ints(t, 4); ok && n[2] > 0 && n[3] > 0 {
			return doc.Rect{X: n[0], Y: n[1], W: n[2], H: n[3]}, 1, nil
		}
		n, ok := ints(t, 2)
		if !ok || a.Flag || len(tokens) < 2 {
			return nil, 0, badValue(a, t)
		}
		s, ok := parseSize(tokens[1])
		if !ok {
			return nil, 0, badValue(a, t+" "+tokens[1])
		}
		return doc.Rect{X: n[0], Y: n[1], W: s.W, H: s.H}, 2, nil
	case KindArea:
		if n, ok := ints(t, 4); ok && n[2] > 0 && n[3] > 0 {
			return doc.Rect{X: n[0], Y: n[1], W: n[2], H: n[3]}, 1, nil
		}
		n, ok := ints(t, 2)
		if !ok {
			return nil, 0, badValue(a, t)
		}
		r := doc.Rect{X: n[0], Y: n[1], W: 1, H: 1}
		if a.Flag || len(tokens) < 2 {
			return r, 1, nil
		}
		// `x,y w,h` when a size follows, otherwise the single pixel x,y.
		if s, ok := parseSize(tokens[1]); ok {
			r.W, r.H = s.W, s.H
			return r, 2, nil
		}
		return r, 1, nil
	case KindHalfPoint:
		x, y, found := strings.Cut(t, ",")
		x2, okx := parseHalf(x)
		y2, oky := parseHalf(y)
		if !found || !okx || !oky {
			return nil, 0, badValue(a, t)
		}
		return HalfPoint{X2: x2, Y2: y2}, 1, nil
	case KindNumber:
		n, ok := parseNumber(t)
		if !ok {
			return nil, 0, badValue(a, t)
		}
		return n, 1, nil
	}
	if a.Kind != KindGrid {
		panic("ops: no parser for kind " + a.Kind.String())
	}
	// KindGrid: rows joined by GridSep. The op checks the shape and the
	// cells against the document.
	if t == "" {
		return nil, 0, emptyGrid().WithArg(a.Name)
	}
	return t, 1, nil
}

var kindForms = map[ArgKind]string{
	KindInt:       "an integer",
	KindBool:      "true or false",
	KindPoint:     "x,y",
	KindSize:      "w,h or wxh, whole numbers of at least 1",
	KindRect:      "x,y,w,h or x,y w,h, with w and h at least 1",
	KindArea:      "x,y,w,h, x,y w,h, or x,y for one pixel, with w and h at least 1",
	KindHalfPoint: "x,y, each a whole number or a .5 (16.5,12 or -0.5,3)",
	KindNumber:    "a decimal number with at most 4 digits after the point (0.5)",
	KindMask:      "a %region, or a layer name or index",
}

func badValue(a ArgSpec, t string) error {
	hint := fmt.Sprintf("%s is %s", a.Name, kindForms[a.Kind])
	switch a.Kind {
	case KindPoint, KindSize, KindRect, KindArea, KindHalfPoint, KindNumber:
		hint += fmt.Sprintf(", numbers within -%d..%d", MaxCoord, MaxCoord)
	}
	return errs.New(errs.Usage, "bad %s %q for %s", a.Kind, t, a.Name).WithHint("%s", hint).WithArg(a.Name)
}

// MaxCoord bounds every number in a point, size or rect argument. Shapes
// may reach off the canvas, but not without limit, so drawing stays fast
// and coordinate math can't overflow.
const MaxCoord = 1 << 20

// ints parses exactly n comma-separated integers within ±MaxCoord.
func ints(t string, n int) ([]int, bool) {
	parts := strings.Split(t, ",")
	if len(parts) != n {
		return nil, false
	}
	out := make([]int, n)
	for i, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil || v < -MaxCoord || v > MaxCoord {
			return nil, false
		}
		out[i] = v
	}
	return out, true
}

func parseSize(t string) (Size, bool) {
	n, ok := ints(t, 2)
	if !ok {
		w, h, found := strings.Cut(t, "x")
		if !found {
			return Size{}, false
		}
		if n, ok = ints(w+","+h, 2); !ok {
			return Size{}, false
		}
	}
	if n[0] < 1 || n[1] < 1 {
		return Size{}, false
	}
	return Size{W: n[0], H: n[1]}, true
}

// parseHalf parses a whole number or a .5 within ±MaxCoord, such as 16,
// 16.5, 16.0 or -0.5, and returns it doubled. The whole part has at least
// one digit, so the text never starts with "-." and reads as a flag.
func parseHalf(t string) (int, bool) {
	neg := strings.HasPrefix(t, "-")
	whole, frac, hasFrac := strings.Cut(strings.TrimPrefix(t, "-"), ".")
	if !digits(whole) || hasFrac && frac != "0" && frac != "5" {
		return 0, false
	}
	n, err := strconv.Atoi(whole)
	if err != nil || n > MaxCoord {
		return 0, false
	}
	v := 2 * n
	if frac == "5" {
		if n == MaxCoord {
			return 0, false
		}
		v++
	}
	if neg {
		v = -v
	}
	return v, true
}

// parseNumber parses a decimal number within ±MaxCoord with at most 4
// digits after the point, such as 0.5, 1 or -2.25.
func parseNumber(t string) (Number, bool) {
	neg := strings.HasPrefix(t, "-")
	whole, frac, hasFrac := strings.Cut(strings.TrimPrefix(t, "-"), ".")
	if !digits(whole) || hasFrac && (!digits(frac) || len(frac) > 4) {
		return 0, false
	}
	n, err := strconv.Atoi(whole)
	if err != nil || n > MaxCoord {
		return 0, false
	}
	v := Number(n) * NumberScale
	if hasFrac {
		f, _ := strconv.Atoi((frac + "000")[:4])
		v += Number(f)
	}
	if v > MaxCoord*NumberScale {
		return 0, false
	}
	if neg {
		v = -v
	}
	return v, true
}

// digits reports whether t is one or more ASCII digits.
func digits(t string) bool {
	if t == "" {
		return false
	}
	for i := range len(t) {
		if !isDigit(t[i]) {
			return false
		}
	}
	return true
}

// appendValue appends v to list, a slice of the kind's element type (nil
// for an empty list). A list with a Ref in it is a []any until Resolve
// gives it its element type.
func appendValue(k ArgKind, list, v any) any {
	if _, ref := v.(Ref); ref {
		return append(anyList(list), v)
	}
	if l, ok := list.([]any); ok {
		return append(l, v)
	}
	switch k {
	case KindInt:
		l, _ := list.([]int)
		return append(l, v.(int))
	case KindPoint:
		l, _ := list.([]doc.Point)
		return append(l, v.(doc.Point))
	case KindSize:
		l, _ := list.([]Size)
		return append(l, v.(Size))
	case KindRect, KindArea:
		l, _ := list.([]doc.Rect)
		return append(l, v.(doc.Rect))
	case KindHalfPoint:
		l, _ := list.([]HalfPoint)
		return append(l, v.(HalfPoint))
	case KindNumber:
		l, _ := list.([]Number)
		return append(l, v.(Number))
	default:
		l, _ := list.([]string)
		return append(l, v.(string))
	}
}
