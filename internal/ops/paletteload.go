package ops

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/fx"
	"github.com/CeyhunBoran/pixopher/internal/importer"
	"github.com/CeyhunBoran/pixopher/internal/lint"
	"github.com/CeyhunBoran/pixopher/palettes"
)

func init() { Default.Register(paletteLoadOp{}) }

// swatchText is the form of a palette in a command line:
// #1a1c2c=ink,#5d275d.
func swatchText(list []importer.Swatch) string {
	parts := make([]string, len(list))
	for i, s := range list {
		if parts[i] = color.Hex(s.Color); s.Name != "" {
			parts[i] += "=" + s.Name
		}
	}
	return strings.Join(parts, ",")
}

// source is a palette to load: a built-in one, or a list of colors.
type source struct {
	builtin *doc.Doc // its palette and ramps, or nil
	name    string   // of the built-in one
	list    []importer.Swatch
}

// paletteSource reads text: a list of #hex colors, each with an optional
// =name, or the name of a built-in palette. Colors that repeat an earlier one
// and fully transparent ones are left out. The hint for an unknown name also
// lists more, the other words that the command takes.
func paletteSource(arg, text string, more ...string) (source, error) {
	if !strings.HasPrefix(text, "#") {
		if importer.IsPaletteFile(text) {
			return source{}, errs.New(errs.Usage, "the palette file %q was not read", text).WithArg(arg)
		}
		pal, ok := palettes.Load(text)
		if !ok {
			if ext := filepath.Ext(text); ext != "" {
				return source{}, errs.New(errs.UnsupportedFormat, "can't read a palette from %q: unknown format %q", text, ext).
					WithHint("use a file ending in %s", importer.PaletteFiles).WithArg(arg)
			}
			e := errs.New(errs.Usage, "no built-in palette %q", text).WithArg(arg)
			if best := palettes.Closest(text); best != "" {
				return source{}, e.WithHint("did you mean %q?", best)
			}
			return source{}, e.WithHint("use %s, a file ending in %s, or a list such as '#1a1c2c=ink,#b13e53'", strings.Join(append(palettes.Names(), more...), ", "), importer.PaletteFiles)
		}
		return source{builtin: pal, name: text}, nil
	}
	var list []importer.Swatch
	seen := map[doc.RGBA]bool{}
	for part := range strings.SplitSeq(text, ",") {
		hex, name, named := strings.Cut(strings.TrimSpace(part), "=")
		c, err := hexArg(arg, hex)
		if err != nil {
			return source{}, err
		}
		if named {
			if err := nameArg(arg, name); err != nil {
				return source{}, err
			}
		}
		if c.A == 0 || seen[c] {
			continue
		}
		seen[c] = true
		list = append(list, importer.Swatch{Color: c, Name: name})
	}
	if len(list) == 0 {
		return source{}, errs.New(errs.Usage, "the palette has no visible color").WithArg(arg)
	}
	return source{list: list}, nil
}

// newPalette is the palette and ramps of a new document. A list of more
// colors than one-character keys can name starts the document at key width 2.
func (src source) newPalette(d *doc.Doc) error {
	if src.builtin != nil {
		d.Palette, d.Ramps = src.builtin.Palette, src.builtin.Ramps
		return nil
	}
	if len(src.list) > doc.MaxKeys(1) {
		d.Widen()
	}
	entries, _, err := loadEntries(d, src, nil)
	if err != nil {
		return err
	}
	d.Palette.Entries = entries
	nameNew(d)
	return nil
}

// nameNew names the entries that loadEntries left without a name after their
// color. The ramps must be settled by then: a generated name avoids theirs.
func nameNew(d *doc.Doc) {
	taken := takenNames(d)
	for i, e := range d.Palette.Entries {
		if e.Name == "" {
			d.Palette.Entries[i].Name = colorName(e.Color, taken)
		}
	}
}

// loadEntries is the palette a load gives d: the source's colors in its
// order, then the other entries of d that stay (keep). A color that d has
// already keeps its key, and its name when the source has none for it. A new
// one without a name in the source has an empty name (see nameNew). The
// source's names win over those of the other entries that stay, which get a
// number. It also returns to, which says what each entry of
// d becomes; one that goes becomes transparent.
func loadEntries(d *doc.Doc, src source, keep map[doc.Index]bool) (entries []doc.Entry, to []doc.Index, err error) {
	old := d.Palette.Entries
	swatches := src.list
	keys := map[string]string{} // the built-in's key of each name
	if src.builtin != nil {
		for _, e := range src.builtin.Palette.Entries[1:] {
			swatches = append(swatches, importer.Swatch{Color: e.Color, Name: e.Name})
			if k, ok := doc.KeyAt(e.Key, d.KeyWidth); ok {
				keys[e.Name] = k
			}
		}
	}
	// at[i] is the entry of d with the color of swatch i. Of two with one
	// color, the one that stays anyway is taken.
	at := make([]doc.Index, len(swatches))
	stays := make([]bool, len(old))
	for i, s := range swatches {
		for v := 1; v < len(old); v++ {
			if old[v].Color == s.Color && (at[i] == 0 || keep[doc.Index(v)] && !keep[at[i]]) {
				at[i] = doc.Index(v)
			}
		}
		stays[at[i]] = true
	}
	stays[0] = true
	for v := range keep {
		stays[v] = true
	}

	inSource := map[doc.Index]bool{}
	for _, v := range at {
		inSource[v] = true
	}
	count := len(swatches)
	taken := map[string]bool{} // names
	held := map[string]bool{}  // keys, by any entry of d
	var going []string         // keys of the entries that go
	for v := 1; v < len(old); v++ {
		held[old[v].Key] = true
		if !stays[v] {
			going = append(going, old[v].Key)
			continue
		}
		if !inSource[doc.Index(v)] {
			count++
		}
	}
	if count > doc.MaxKeys(d.KeyWidth) {
		e := errs.New(errs.PaletteFull, "the palette would have %d colors, and there are keys for %d", count, doc.MaxKeys(d.KeyWidth))
		if d.KeyWidth == 1 {
			e = e.WithHint("run palette widen first, which doubles every key (o becomes oo) and makes room for more, or load a smaller palette")
		}
		return nil, nil, e
	}

	to = make([]doc.Index, len(old))
	entries = append(entries, old[0])
	add := func(v doc.Index, name string) {
		to[v] = doc.Index(len(entries))
		e := old[v]
		e.Name = name
		entries = append(entries, e)
	}
	// Names go to the source's own first, then to its colors that d has, then
	// to the rest.
	names := make([]string, len(swatches))
	for i, s := range swatches {
		if s.Name != "" && !variantRamp(d, at[i], s.Name) {
			names[i] = freeName(s.Name, taken)
		}
	}
	for i := range swatches {
		if v := at[i]; v != 0 && names[i] == "" && !old[v].IsAuto() {
			names[i] = freeName(old[v].Name, taken)
		}
	}
	// The built-in's own keys are taken first, then the free ones in order. A
	// key of an entry that goes is only used when no other is left: a script
	// that still says r should fail, not draw in another color.
	own := make([]string, len(swatches))
	for i, s := range swatches {
		if k := keys[s.Name]; at[i] == 0 && k != "" && !held[k] {
			own[i], held[k] = k, true
		}
	}
	var free []string
	for k := range doc.AutoKeys(d.KeyWidth) {
		if len(free) == len(swatches) {
			break
		}
		if !held[k] {
			free = append(free, k)
		}
	}
	free = append(free, going...)
	for i, s := range swatches {
		if at[i] != 0 {
			add(at[i], names[i])
			continue
		}
		e := doc.Entry{Key: own[i], Name: names[i], Color: s.Color}
		if e.Key == "" {
			e.Key, free = free[0], free[1:] // count says there is one
		}
		entries = append(entries, e)
	}
	for v := 1; v < len(old); v++ {
		if stays[v] && !inSource[doc.Index(v)] {
			add(doc.Index(v), freeName(old[v].Name, taken))
		}
	}
	return entries, to, nil
}

// variantRamp reports whether a variant that recolors entry v also recolors a
// ramp called name. A variant can't hold one name twice, so the entry can't
// take it.
func variantRamp(d *doc.Doc, v doc.Index, name string) bool {
	return v != doc.Transparent && variantOf(d, func(vr doc.Variant) bool {
		_, entry := vr.Entries[d.Palette.Entries[v].Name]
		_, ramp := vr.Ramps[name]
		return entry && ramp
	}) != ""
}

type paletteLoadOp struct{}

func (paletteLoadOp) paletteArg() string { return "palette" }

func (paletteLoadOp) Spec() Spec {
	return Spec{
		Name: "palette load", Group: "palette", Mutates: true,
		Summary: "Replace the palette with another one; colors the drawing uses stay, unless --remap repaints them",
		Args: []ArgSpec{
			{Name: "palette", Kind: KindString, Required: true,
				Help: "a file ending in " + importer.PaletteFiles + ", a built-in palette (" + strings.Join(palettes.Names(), ", ") + "), or a list such as '#1a1c2c=ink,#b13e53'"},
			{Name: "remap", Kind: KindBool, Flag: true, Help: "repaint the drawing with the closest new colors, so that no old color is left"},
			{Name: "match-ramps", Kind: KindBool, Flag: true, Help: "with --remap and a built-in palette: a ramp of the drawing goes onto the palette's ramp of the same name, also when other colors are closer"},
			rampsArg,
		},
		Examples: []string{"palette load pico-8.hex", "palette load pico-8.hex --remap", "palette load db16 --remap --match-ramps", "palette load '#1a1c2c=ink,#b13e53,#ffcd75=gold'", "palette load default"},
	}
}

// Apply gives the document the palette's colors, in its order. What stays
// besides them depends on --remap:
//
//   - without it, every entry that a pixel uses or a variant recolors, so the
//     drawing looks the same, and every step of a ramp that two of them are in.
//     Another ramp stays when all its steps do.
//   - with it, nothing. A ramp the drawing uses is matched as a whole, the steps
//     it has pixels of first, so that its steps stay apart, and any other color goes to the closest new one. The
//     ramp goes along when its steps are still different colors from dark to
//     light. With --match-ramps, a ramp called like one of the palette's is
//     repainted with that one and gives way to it.
func (paletteLoadOp) Apply(ctx *Ctx, args Args) error {
	d := ctx.Doc
	src, err := paletteSource("palette", args.String("palette"))
	if err != nil {
		return err
	}
	remap, match := args.Bool("remap"), args.Bool("match-ramps")
	switch {
	case match && !remap:
		return errs.New(errs.Usage, "--match-ramps needs --remap").
			WithHint("without --remap the drawing keeps its colors and its ramps").WithArg("match-ramps")
	case match && src.builtin == nil:
		return errs.New(errs.Usage, "--match-ramps needs a built-in palette, because a file or a list has no ramps").
			WithHint("leave it out, or recolor the ramps after the load").WithArg("match-ramps")
	}
	used, keep := lint.InUse(d), map[doc.Index]bool{}
	if !remap {
		keep = withRamps(d, used)
	}
	entries, to, err := loadEntries(d, src, keep)
	if errs.CodeOf(err) == errs.PaletteFull && len(keep) > len(used) {
		// The steps nobody drew with are the first to give up.
		entries, to, err = loadEntries(d, src, used)
	}
	if err != nil {
		return withArg(err, "palette")
	}
	old := d.Palette.Entries
	matched := map[string]bool{} // ramps that the palette's of the same name replace
	if remap {
		m := newMatcher(entries)
		if match {
			matched = m.matchNamed(d, src, used, to)
			if len(matched) == 0 {
				ctx.Warn("no ramp of the drawing has the name of one of the palette's, so --match-ramps changes nothing: %s has %s",
					src.name, strings.Join(doc.SortedKeys(src.builtin.Ramps), ", "))
			}
		}
		for _, name := range doc.SortedKeys(d.Ramps) {
			steps := d.Ramps[name].Steps
			drawn := drawnSteps(d.Ramps[name], used)
			if len(drawn) > 0 {
				// The steps nobody drew with fit in around the others.
				m.matchRamp(drawn, m.goals(), rampApart, old, to)
				m.matchRamp(steps, m.goals(), rampApart, old, to)
			}
		}
		for v := 1; v < len(old); v++ {
			if to[v] == doc.Transparent {
				to[v] = m.closest(old[v].Color)
			}
		}
	}
	var lost []string                     // ramps the drawing uses that go
	lostSteps := map[string][]doc.Index{} // their drawn steps
	for _, name := range doc.SortedKeys(d.Ramps) {
		if matched[name] {
			if sameRamp(d.Ramps[name], src.builtin.Ramps[name], entries, src, to) {
				continue
			}
		} else if rampSurvives(d.Ramps[name], used, old, entries, to) {
			continue
		}
		if v := variantOf(d, func(v doc.Variant) bool { _, ok := v.Ramps[name]; return ok }); v != "" {
			return errs.New(errs.InUse, "ramp %q would go, and variant %q recolors it", name, v).
				WithHint("remove the variant first (variant rm %s), or load without %s", v, map[bool]string{true: "--match-ramps", false: "--remap"}[matched[name]]).WithArg("remap")
		}
		if drawn := drawnSteps(d.Ramps[name], used); len(drawn) > 0 && !matched[name] {
			lost, lostSteps[name] = append(lost, name), drawn
		}
		delete(d.Ramps, name)
	}
	for i := 1; i < len(old); i++ {
		name := old[i].Name
		if entries[to[i]].Key == old[i].Key {
			continue
		}
		if v := variantOf(d, func(v doc.Variant) bool { _, ok := v.Entries[name]; return ok }); v != "" {
			return errs.New(errs.InUse, "palette entry %q would go, and variant %q recolors it", name, v).
				WithHint("remove the variant first (variant rm %s), or load without --remap", v).WithArg("remap")
		}
	}
	ctx.setPalette(entries, to)
	if src.builtin != nil {
		if other := addRamps(d, src); len(other) > 0 {
			how := "; to repaint the drawing with them, undo and load with --remap --match-ramps"
			if variantOf(d, func(v doc.Variant) bool {
				return slices.ContainsFunc(doc.SortedKeys(v.Ramps), func(r string) bool { _, ok := src.builtin.Ramps[r]; return ok })
			}) != "" {
				how = "" // it would refuse
			}
			ctx.Warn("the drawing keeps its own ramps of these names, so the palette's are called: %s%s", strings.Join(other, ", "), how)
		}
	}
	nameNew(d)
	renamed := map[string]string{}
	for i := 1; i < len(old); i++ {
		renamed[old[i].Name] = d.Palette.Entries[to[i]].Name
	}
	for name, v := range d.Variants {
		entries := make(map[string]doc.RGBA, len(v.Entries))
		for e, c := range v.Entries {
			entries[renamed[e]] = c
		}
		if v.Entries != nil {
			v.Entries = entries
			d.Variants[name] = v
		}
	}
	if src.builtin != nil {
		warnKeys(ctx, src)
	}
	if merged := mergedColors(d, used, old, to); merged != "" {
		ctx.Warn("colors that became one: %s", merged)
	}
	// A built-in palette may have brought a ramp of the same name, which only
	// makes up for the old one when the colors are in a ramp again.
	inRamp := d.RampPositions()
	lost = slices.DeleteFunc(lost, func(name string) bool {
		if _, ok := d.Ramps[name]; !ok {
			return false
		}
		for _, s := range lostSteps[name] {
			if _, ok := inRamp[to[s]]; !ok {
				return false
			}
		}
		return true
	})
	if args.String("ramps") == rampsAuto {
		autoRamps(d)
	}
	if len(lost) > 0 {
		ctx.Warn("ramps that are gone though the drawing uses their colors: %s; make new ones with ramp add or --ramps auto", strings.Join(lost, ", "))
	}
	return nil
}

// warnKeys warns of the colors of src's palette, now the first entries of the
// document's, that have another key than palette library lists for them.
func warnKeys(ctx *Ctx, src source) {
	const most = 4
	d := ctx.Doc
	var other []string
	n := 0
	for i, e := range src.builtin.Palette.Entries {
		listed, ok := doc.KeyAt(e.Key, d.KeyWidth)
		if have := d.Palette.Entries[i]; ok && have.Key != listed {
			if n++; n <= most {
				other = append(other, fmt.Sprintf("%s is %s, not %s", have.Name, have.Key, listed))
			}
		}
	}
	if n == 0 {
		return
	}
	list := strings.Join(other, "; ")
	if n > most {
		list += fmt.Sprintf("; and %d more", n-most)
	}
	ctx.Warn("%s another key here than in palette library: %s; run palette list before you write a grid", have(n), list)
}

// have is the start of a sentence about n colors.
func have(n int) string {
	if n == 1 {
		return "1 color has"
	}
	return fmt.Sprintf("%d colors have", n)
}

// drawnSteps is the steps of r that are in used.
func drawnSteps(r doc.Ramp, used map[doc.Index]bool) []doc.Index {
	return slices.DeleteFunc(slices.Clone(r.Steps), func(s doc.Index) bool { return !used[s] })
}

// withRamps is used with all the steps of each ramp that the drawing has two or
// more steps of: it shades with that ramp, and would lose it with a step.
func withRamps(d *doc.Doc, used map[doc.Index]bool) map[doc.Index]bool {
	keep := maps.Clone(used)
	unused := lint.Unused(d)
	for _, r := range d.Ramps {
		drawn := 0
		for _, s := range r.Steps {
			if _, no := slices.BinarySearch(unused, s); !no {
				drawn++
			}
		}
		if drawn >= 2 {
			for _, s := range r.Steps {
				keep[s] = true
			}
		}
	}
	return keep
}

// rampApart is what matchRamp pays to keep two neighbors of a ramp apart, as a
// MatchDistance: more than the step to the next shade of a palette, and less
// than the way to another hue. A blue that has no second blue to go to is
// better lost than turned gray.
const rampApart = 8

// rampWhole is apart for a ramp that goes onto one of the same name: its steps
// share a color only when the other ramp has too few.
const rampWhole = 1e6

// goals is every entry that a color can go to.
func (m *matcher) goals() []doc.Index {
	var goals []doc.Index
	for i := 1; i < len(m.entries); i++ {
		goals = append(goals, doc.Index(i))
	}
	return goals
}

// matchNamed sets to for the drawn steps of the ramps of d that have the name
// of one of src's ramps, each to a step of that one, and returns their names.
// The new steps are the ones that look most like the old while they keep the
// order from dark to light and stay apart. A color of several ramps goes with
// the one that has the most drawn steps; of equal ones, with one whose base is
// drawn, then the shortest, then the first by name. When that ramp has no namesake, the color is left for
// matchRamp. So is the entry named ink: it is the line, and not a shade, and
// where the drawing has one no shade goes to the new ink.
func (m *matcher) matchNamed(d *doc.Doc, src source, used map[doc.Index]bool, to []doc.Index) map[string]bool {
	names := doc.SortedKeys(d.Ramps)
	slices.SortStableFunc(names, func(a, b string) int {
		ra, rb := d.Ramps[a], d.Ramps[b]
		unused := func(r doc.Ramp) int { // 1 when nothing has the base's color
			if used[r.Steps[r.Base]] {
				return 0
			}
			return 1
		}
		return cmp.Or(cmp.Compare(len(drawnSteps(rb, used)), len(drawnSteps(ra, used))),
			cmp.Compare(unused(ra), unused(rb)), cmp.Compare(len(ra.Steps), len(rb.Steps)))
	})
	owner := map[doc.Index]string{}
	for _, name := range names {
		for _, s := range d.Ramps[name].Steps {
			if _, ok := owner[s]; !ok {
				owner[s] = name
			}
		}
	}
	ink, hasInk := d.Palette.ByName(fx.InkName)
	line := hasInk && used[ink]
	matched := map[string]bool{}
	pinned := map[doc.Index]bool{} // colors that an earlier ramp has placed
	for _, name := range names {
		r, ok := src.builtin.Ramps[name]
		if !ok {
			continue
		}
		matched[name] = true
		goals := m.stepsOf(r, src)
		if line && len(goals) > 1 {
			// A shade in the color of the line would melt into it.
			goals = slices.DeleteFunc(goals, func(v doc.Index) bool { return m.entries[v].Name == fx.InkName })
		}
		var own, fixed []doc.Index
		for _, s := range drawnSteps(d.Ramps[name], used) {
			switch {
			case hasInk && s == ink:
			case owner[s] == name:
				own = append(own, s)
				to[s] = doc.Transparent // also when the palette has its very color elsewhere
			case pinned[s] && slices.Contains(goals, to[s]):
				fixed = append(fixed, s)
			}
		}
		if len(own) == 0 {
			continue
		}
		// The colors that this ramp shares with an earlier one keep their place,
		// and its own fit in around them, unless the order doesn't allow it.
		m.matchRamp(append(fixed, own...), goals, rampWhole, d.Palette.Entries, to)
		if to[own[0]] == doc.Transparent {
			m.matchRamp(own, goals, rampWhole, d.Palette.Entries, to)
		}
		for _, s := range own {
			pinned[s] = true
		}
	}
	return matched
}

// stepsOf is where the steps of r, a ramp of src's palette, are in m.
func (m *matcher) stepsOf(r doc.Ramp, src source) []doc.Index {
	out := make([]doc.Index, len(r.Steps))
	for i, s := range r.Steps {
		out[i] = m.known[src.builtin.Palette.Entries[s].Color]
	}
	return out
}

// matchRamp sets to for the steps of a ramp that have no new entry yet. It
// picks the goals that look most like the steps in all while they keep the
// order from dark to light, and gives two steps one entry only when keeping
// them apart would cost more than apart. A step that has an entry, because
// the new palette has its color or an earlier ramp has the step, keeps it.
func (m *matcher) matchRamp(steps, goals []doc.Index, apart float64, old []doc.Entry, to []doc.Index) {
	byLight := func(es []doc.Entry) func(a, b doc.Index) int {
		return func(a, b doc.Index) int {
			x, y := es[a].Color, es[b].Color
			return cmp.Or(cmp.Compare(color.ToLab(x).L, color.ToLab(y).L),
				cmp.Compare(x.R, y.R), cmp.Compare(x.G, y.G), cmp.Compare(x.B, y.B), cmp.Compare(x.A, y.A))
		}
	}
	steps = slices.SortedStableFunc(slices.Values(steps), byLight(old))
	goals = slices.Clone(goals)
	slices.SortStableFunc(goals, byLight(m.entries))

	// best[g] is the least cost of the steps so far with the last one at
	// goals[g], and from[i][g] the goal of the step before it then.
	best := make([]float64, len(goals))
	from := make([][]int, len(steps))
	for i, s := range steps {
		lab, c := color.ToLab(old[s].Color), old[s].Color
		merge := apart
		if i > 0 && old[steps[i-1]].Color == c {
			merge = 0 // nobody can tell them apart now
		}
		next := make([]float64, len(goals))
		from[i] = make([]int, len(goals))
		below, at := math.Inf(1), -1 // the best goal under g
		if i == 0 {
			below = 0
		}
		for g, v := range goals {
			cost, prev := below, at
			if i > 0 && best[g]+merge < cost {
				cost, prev = best[g]+merge, g
			}
			if to[s] != doc.Transparent && to[s] != v {
				cost = math.Inf(1)
			}
			next[g] = cost + color.MatchDistance(lab, m.labs[v], c.A, m.entries[v].Color.A)
			from[i][g] = prev
			if i > 0 && best[g] < below {
				below, at = best[g], g
			}
		}
		best = next
	}
	g := 0
	for i, c := range best {
		if c < best[g] {
			g = i
		}
	}
	if math.IsInf(best[g], 1) {
		return // the entries that steps have already are not in order
	}
	for i, s := range slices.Backward(steps) {
		to[s] = goals[g]
		g = from[i][g]
	}
}

// mergedColors lists the entries of old in use that share an entry of d now,
// such as "wood and wood_light -> brown; ...".
func mergedColors(d *doc.Doc, used map[doc.Index]bool, old []doc.Entry, to []doc.Index) string {
	from := make([][]string, d.Palette.Len())
	for i := 1; i < len(old); i++ {
		if used[doc.Index(i)] {
			from[to[i]] = append(from[to[i]], old[i].Name)
		}
	}
	var out []string
	for i, names := range from {
		if len(names) > 1 {
			out = append(out, strings.Join(names, " and ")+" -> "+d.Palette.Entries[i].Name)
		}
	}
	return strings.Join(out, "; ")
}

// variantOf returns the first variant, by name, that has reports true for.
func variantOf(d *doc.Doc, has func(doc.Variant) bool) string {
	for _, name := range doc.SortedKeys(d.Variants) {
		if has(d.Variants[name]) {
			return name
		}
	}
	return ""
}

// sameRamp reports whether r, a ramp of the drawing, becomes exactly the ramp
// named, of src's palette.
func sameRamp(r, named doc.Ramp, entries []doc.Entry, src source, to []doc.Index) bool {
	return r.Base == named.Base && slices.EqualFunc(r.Steps, named.Steps, func(s, n doc.Index) bool {
		return to[s] != doc.Transparent && entries[to[s]].Color == src.builtin.Palette.Entries[n].Color
	})
}

// rampSurvives reports whether the steps of r are still a ramp once each of
// the old entries has become to: no step is gone, no two are one color, and a
// step that moved to another color doesn't break the order from dark to light.
// A ramp that nothing uses only survives as it is: a ramp called blue in a
// palette of greens would mislead.
func rampSurvives(r doc.Ramp, used map[doc.Index]bool, old, entries []doc.Entry, to []doc.Index) bool {
	moved := func(s doc.Index) bool { return entries[to[s]].Key != old[s].Key }
	light := func(s doc.Index) float64 { return color.ToLab(entries[to[s]].Color).L }
	if slices.ContainsFunc(r.Steps, moved) && !slices.ContainsFunc(r.Steps, func(s doc.Index) bool { return used[s] }) {
		return false
	}
	seen := map[doc.Index]bool{}
	for i, s := range r.Steps {
		if to[s] == doc.Transparent || seen[to[s]] {
			return false
		}
		seen[to[s]] = true
		if i > 0 {
			if prev := r.Steps[i-1]; (moved(s) || moved(prev)) && light(s) < light(prev) {
				return false
			}
		}
	}
	return true
}

// addRamps adds the ramps of a built-in palette, whose colors are all in the
// palette of d by now. One whose name d has for other steps is called after the
// palette too (fire_db16); those names are returned.
func addRamps(d *doc.Doc, src source) []string {
	var other []string
	for _, name := range doc.SortedKeys(src.builtin.Ramps) {
		r := src.builtin.Ramps[name]
		steps := make([]doc.Index, len(r.Steps))
		for i, s := range r.Steps {
			steps[i], _ = d.Palette.ByColor(src.builtin.Palette.Entries[s].Color)
		}
		as := name
		if have, ok := d.Ramps[as]; ok {
			if slices.Equal(have.Steps, steps) {
				continue
			}
			as = name + "_" + src.name
			if have, ok := d.Ramps[as]; ok && slices.Equal(have.Steps, steps) {
				continue
			}
			as = freeName(as, takenNames(d))
			other = append(other, as)
		}
		d.Ramps[as] = doc.Ramp{Steps: steps, Base: r.Base}
	}
	return other
}
