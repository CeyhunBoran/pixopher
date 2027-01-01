package history

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// Chain is the effective history of a document: the log entries that led to
// its current rev, oldest first. Entries above the document's rev, and
// entries abandoned when a rollback made revs repeat, are not part of it.
type Chain struct {
	Entries []pxofile.Entry
	// Warnings say when the log and the document are out of step.
	Warnings []string

	undone map[int]bool // rev of a normal entry → currently undone
	view   map[int]bool // rev of a normal entry → it changes only view settings
}

// Build returns the chain of a document at rev from its log entries in file
// order. It reads the log backward from its end and keeps an entry only
// when its rev is below the last one kept, starting below rev+1. Revs in
// the chain therefore strictly grow, and a tx id names one transaction.
func Build(entries []pxofile.Entry, rev int) Chain {
	var c Chain
	bound, ahead := rev+1, 0
	for _, e := range slices.Backward(entries) {
		switch {
		case e.Rev >= 1 && e.Rev < bound:
			c.Entries = append(c.Entries, e)
			bound = e.Rev
		case len(c.Entries) == 0 && e.Rev > rev:
			ahead++
		}
	}
	slices.Reverse(c.Entries)
	if ahead > 0 {
		c.Warnings = append(c.Warnings, fmt.Sprintf(
			"the history log has %d %s above the document's rev %d; %s ignored",
			ahead, plural(ahead, "entry", "entries"), rev, plural(ahead, "it is", "they are")))
	}
	last := 0
	if n := len(c.Entries); n > 0 {
		last = c.Entries[n-1].Rev
	}
	if last < rev {
		what := "has no history"
		if last > 0 {
			what = fmt.Sprintf("its history ends at rev %d", last)
		}
		c.Warnings = append(c.Warnings, fmt.Sprintf(
			"the document is at rev %d but %s; later changes can't be undone", rev, what))
	}
	c.undone = map[int]bool{}
	c.view = map[int]bool{}
	normal, readable := map[int]bool{}, map[string]bool{}
	for _, e := range c.Entries {
		switch e.Kind {
		case "":
			normal[e.Rev] = true
			if viewOnly(e, readable) {
				c.view[e.Rev] = true
			}
		case pxofile.KindUndo, pxofile.KindRedo:
			if normal[e.Target] {
				c.undone[e.Target] = e.Kind == pxofile.KindUndo
			}
		}
	}
	return c
}

// Undone reports whether the normal entry at rev is currently undone.
func (c Chain) Undone(rev int) bool { return c.undone[rev] }

// Request says what to undo or redo (docs/cli.md#history-m1-m7).
type Request struct {
	Redo   bool   // redo instead of undo
	N      int    // how many transactions, or entries with Step; at least 1
	Step   bool   // count entries instead of transactions
	Any    bool   // undo anyone's transactions, not only Author's
	Force  bool   // revert pixels and headers that changed since
	Author string // who is undoing or redoing
}

// Step is one entry reverted (undo) or applied again (redo).
type Step struct {
	Target pxofile.Entry // the normal entry
	Change ops.Change    // what this step did to the document
}

// Conflict is the details of an undo_conflict caused by later changes.
type Conflict struct {
	Target int      `json:"target"` // rev of the entry being undone or redone
	Count  int      `json:"count"`  // pixels that changed since
	Pixels [][4]int `json:"pixels"` // the first MaxConflictPixels of them as [layer, frame, x, y], sorted
	Meta   bool     `json:"meta,omitempty"`
	Txs    []string `json:"txs"` // later transactions that changed them, oldest first
}

// MaxConflictPixels caps Conflict.Pixels.
const MaxConflictPixels = 64

// Run picks the entries req asks for and reverts or re-applies them on d,
// one Step per entry, in order. Before each step its deltas are checked
// against d, with the entries of the earlier steps counted as undone or
// redone: a delta that doesn't fit the document (canvas,
// layer or frame), a palette entry whose key or name was taken since, an
// entry still used elsewhere that the step removes, an entry removed since
// that the step restores, a cel left empty while another links to it, and a
// result that doesn't validate fail with undo_conflict even with Force; pixels, palette entries or the rest of the
// header that changed since fail unless Force is set. On error d is left half-changed and must be discarded.
func Run(d *doc.Doc, c Chain, req Request) ([]Step, error) {
	targets, err := c.targets(req)
	if err != nil {
		return nil, err
	}
	start := slices.Clone(d.Palette.Entries)
	var orig *doc.Doc // d before the first step, to rebuild earlier revs from
	if !req.Force && slices.ContainsFunc(targets, func(t pxofile.Entry) bool { return len(t.Undo.Shifted) > 0 }) {
		orig = d.Clone()
	}
	// The checks of a step read which entries are in effect, and the steps
	// before it changed that. c is a copy, but shares the map.
	c.undone = maps.Clone(c.undone)
	steps := make([]Step, 0, len(targets))
	for _, t := range targets {
		ch, err := c.apply(d, t, req, start, orig)
		if err != nil {
			return nil, err
		}
		steps = append(steps, Step{Target: t, Change: ch})
		c.undone[t.Rev] = !req.Redo
	}
	return steps, nil
}

// targets returns the entries to revert or re-apply, in order.
func (c Chain) targets(req Request) ([]pxofile.Entry, error) {
	if req.Redo {
		return c.redoTargets(req)
	}
	undone := maps.Clone(c.undone)
	txs := c.txs()
	var out []pxofile.Entry
	for k := range req.N {
		var picked []pxofile.Entry
		for _, tx := range slices.Backward(txs) {
			first := c.Entries[tx[0]]
			if first.Kind != "" || !req.Any && first.Author != req.Author || c.viewTx(tx) {
				continue
			}
			for _, i := range slices.Backward(tx) {
				if e := c.Entries[i]; !undone[e.Rev] {
					picked = append(picked, e)
				}
			}
			if len(picked) > 0 {
				break
			}
		}
		if len(picked) == 0 {
			return nil, c.nothingTo(req, k)
		}
		if req.Step {
			picked = picked[:1]
		}
		for _, e := range picked {
			undone[e.Rev] = true
		}
		out = append(out, picked...)
	}
	return out, nil
}

// redoTargets pops the author's redo stack: the entries the author undid,
// most recent first, cleared by each new normal entry of theirs. Without
// Step, one count re-applies the top entry and the entries of its
// transaction below it.
func (c Chain) redoTargets(req Request) ([]pxofile.Entry, error) {
	byRev := map[int]pxofile.Entry{}
	var stack []pxofile.Entry
	for _, e := range c.Entries {
		switch {
		case e.Kind == "":
			byRev[e.Rev] = e
			if e.Author == req.Author && !c.view[e.Rev] { // a view change keeps the redo stack
				stack = nil
			}
		case e.Author != req.Author:
		case e.Kind == pxofile.KindUndo:
			if t, ok := byRev[e.Target]; ok {
				stack = append(stack, t)
			}
		case e.Kind == pxofile.KindRedo:
			for i, t := range slices.Backward(stack) {
				if t.Rev == e.Target {
					stack = slices.Delete(stack, i, i+1)
					break
				}
			}
		}
	}
	stack = slices.DeleteFunc(stack, func(t pxofile.Entry) bool { return !c.undone[t.Rev] })
	var out []pxofile.Entry
	for k := range req.N {
		if len(stack) == 0 {
			return nil, c.nothingTo(req, k)
		}
		top := len(stack) - 1
		from := top
		if !req.Step {
			// A transaction counts once, however many undos reverted it.
			for from > 0 && stack[from-1].Tx == stack[top].Tx {
				from--
			}
		}
		for _, t := range slices.Backward(stack[from:]) {
			out = append(out, t)
		}
		stack = stack[:from]
	}
	return out, nil
}

// txs groups the chain into transactions: runs of consecutive entries with
// the same tx id, as indices into c.Entries.
func (c Chain) txs() [][]int {
	var out [][]int
	for i, e := range c.Entries {
		if n := len(out); n > 0 && c.Entries[out[n-1][0]].Tx == e.Tx {
			out[n-1] = append(out[n-1], i)
			continue
		}
		out = append(out, []int{i})
	}
	return out
}

func (c Chain) nothingTo(req Request, done int) error {
	verb, unit := "undo", plural(done, "transaction", "transactions")
	if req.Redo {
		verb = "redo"
	}
	if req.Step {
		unit = plural(done, "entry", "entries")
	}
	who := " by " + req.Author
	if req.Any {
		who = ""
	}
	var e *errs.Error
	if done == 0 {
		e = errs.New(errs.NoHistory, "nothing%s to %s", who, verb)
	} else {
		e = errs.New(errs.NoHistory, "only %d %s%s to %s, not %d", done, unit, who, verb, req.N)
	}
	latest := c.latestOther(req.Author)
	switch {
	case req.Redo:
		e = e.WithHint("redo only brings back what %s undid, until %s draws again", req.Author, req.Author)
	case !req.Any && latest.Rev > 0 && done > 0:
		e = e.WithHint("undo %d takes back what is yours; --any also reverts what others did, such as rev %d by %s", done, latest.Rev, latest.Author)
	case !req.Any && latest.Rev > 0:
		e = e.WithHint("the latest change is rev %d by %s: undo --any reverts it, whoever made it", latest.Rev, latest.Author)
	case c.hasViewOnly():
		e = e.WithHint("changes to the active layer or frame, solo and onion skin are skipped; run the command again to change them back")
	}
	return e
}

// latestOther returns the latest entry that undo --any would start with when
// author has nothing left to undo, or a zero one: the newest that isn't undone
// and changes more than view settings.
func (c Chain) latestOther(author string) pxofile.Entry {
	for _, e := range slices.Backward(c.Entries) {
		if e.Kind == "" && e.Author != author && !c.undone[e.Rev] && !c.view[e.Rev] {
			return e
		}
	}
	return pxofile.Entry{}
}

// pixKey names a pixel in a map. A step can touch every pixel of an animation, so
// it is half the size that it would be with int.
type pixKey struct{ layer, frame, x, y int32 }

func pixelKey(layer, frame, x, y int) pixKey {
	return pixKey{int32(layer), int32(frame), int32(x), int32(y)}
}

// roomFor is room for t, which can be much older than d: the document may have
// lost layers, frames or a part of its canvas since. That is a conflict for the
// checks that follow, and not a damaged entry.
func (c Chain) roomFor(t pxofile.Entry, d *doc.Doc, meta *doc.MetaDelta) int {
	limit := room(d, meta)
	if n, err := pxofile.CountPixels(t.Undo.Pixels); err != nil || n <= limit {
		return limit
	}
	for _, e := range c.Entries {
		if e.Rev <= t.Rev || len(e.Undo.Meta) == 0 {
			continue
		}
		if m, err := pxofile.DecodeMeta(e.Undo.Meta); err == nil && m != nil {
			limit = max(limit, room(d, m))
		}
	}
	return limit
}

// apply reverts t on d (re-applies it for a redo) and returns what changed.
// start is d's palette before the first step of this undo or redo, and orig
// is d itself then, set when an unforced step shifted cels.
func (c Chain) apply(d *doc.Doc, t pxofile.Entry, req Request, start []doc.Entry, orig *doc.Doc) (ops.Change, error) {
	verb := "undoing"
	if req.Redo {
		verb = "redoing"
	}
	name := fmt.Sprintf("rev %d (%s)", t.Rev, t.Tx)
	meta, err := pxofile.DecodeMeta(t.Undo.Meta)
	if err != nil {
		return ops.Change{}, err
	}
	pixels, width, err := pxofile.DecodePixelsWidth(t.Undo.Pixels, c.roomFor(t, d, meta))
	if err != nil {
		return ops.Change{}, err
	}
	mismatch := func(format string, a ...any) error {
		return errs.New(errs.UndoConflict, "%s doesn't match the document: %s", name, fmt.Sprintf(format, a...)).
			WithHint("the history log is out of step with the document; --force can't override this")
	}
	// canvas is the size the entry's pixels are written for: the document's,
	// or the larger of both sides when the step changed the size.
	// Such a step is only undone on the canvas it left.
	cw, rows := d.W, d.H
	var resized *doc.Doc // the header with the size to end up at, or nil
	if meta != nil && (meta.Before.W != meta.After.W || meta.Before.H != meta.After.H) {
		from, to := meta.After, meta.Before
		if req.Redo {
			from, to = to, from
		}
		if d.W != from.W || d.H != from.H {
			return ops.Change{}, mismatch("it left a %dx%d canvas, the document is %dx%d", from.W, from.H, d.W, d.H)
		}
		cw, rows = max(from.W, to.W), max(from.H, to.H)
		resized = to
	}
	if len(pixels) > 0 && width != cw {
		return ops.Change{}, mismatch("it was written for a canvas %d wide, the document is %d wide", width, d.W)
	}
	if len(pixels) > 0 {
		if err := c.checkLayers(d, t, meta, req.Redo); err != nil {
			return ops.Change{}, mismatch("%s", err)
		}
		if err := c.checkFrames(t); err != nil {
			return ops.Change{}, mismatch("%s", err)
		}
	}
	// A step that adds or removes layers (layer rm, dup, add) has pixels on
	// layers the document has only before or only after it, so the header
	// change counts too.
	layers, frames := len(d.Layers), len(d.Frames)
	if meta != nil {
		layers = max(layers, len(meta.Before.Layers), len(meta.After.Layers))
		frames = max(frames, len(meta.Before.Frames), len(meta.After.Frames))
	}
	for _, p := range pixels {
		switch {
		case p.Layer >= layers:
			return ops.Change{}, mismatch("layer %d doesn't exist", p.Layer)
		case p.Frame >= frames:
			return ops.Change{}, mismatch("frame %d doesn't exist", p.Frame)
		case p.Y >= rows:
			return ops.Change{}, mismatch("pixel %d,%d is outside the %dx%d canvas", p.X, p.Y, d.W, d.H)
		}
	}
	links := pxofile.DecodeLinks(t.Undo.Links)
	for _, l := range links {
		if l.Layer >= layers || l.Frame >= frames || l.Before >= frames || l.After >= frames {
			return ops.Change{}, mismatch("link of cel (layer %d, frame %d) is outside the document", l.Layer, l.Frame)
		}
		// The cel must still be linked as the step left it (as it was
		// before the step, for a redo); links aren't forced.
		if want := l.After; req.Redo {
			want = l.Before
			if d.LinkOf(l.Layer, l.Frame) != want {
				return ops.Change{}, mismatch("cel (layer %d, frame %d) is not linked as it was", l.Layer, l.Frame)
			}
		} else if d.LinkOf(l.Layer, l.Frame) != want {
			return ops.Change{}, mismatch("cel (layer %d, frame %d) is not linked as it was", l.Layer, l.Frame)
		}
	}
	// What another author did on the cels the step moved, before anything
	// here changes them.
	var displaced []doc.PixelDelta
	if shift := pxofile.DecodeShift(t.Undo.Shifted); !req.Force && !shift.Empty() {
		then, err := At(orig, c, c.lastApplied(t))
		if err != nil {
			return ops.Change{}, errs.New(errs.UndoConflict, "%s %s moves cels, and what was on them since can't be checked: %v", verb, name, err).
				WithHint("pass --force to %s anyway", strings.TrimSuffix(verb, "ing"))
		}
		if then.W != d.W || then.H != d.H {
			return ops.Change{}, mismatch("it moves cels of a %dx%d canvas, the document is %dx%d", then.W, then.H, d.W, d.H)
		}
		displaced = changedOn(d, then, shift)
	}
	// Links the step takes away go first, so the pixel checks below see the
	// cels as the step's pixels do. An error discards d anyway.
	d.ApplyLinks(links, !req.Redo, true)
	// stuck is a conflict --force can't override.
	stuck := func(format string, a ...any) *errs.Error {
		return errs.New(errs.UndoConflict, "%s %s %s", verb, name, fmt.Sprintf(format, a...))
	}

	// want is what the document holds if nothing changed since; to is what
	// the step sets. Both are indices into the palette the entry was
	// written against: wantPal and toPal.
	want := func(p doc.PixelDelta) doc.Index { return p.After }
	to := func(p doc.PixelDelta) doc.Index { return p.Before }
	if req.Redo {
		want, to = to, want
	}
	var plan *headerPlan
	var wantPal, toPal []doc.Entry
	curView, wantView, toView := d.View(), doc.View{}, doc.View{}
	if meta != nil {
		w, t := meta.After, meta.Before
		if req.Redo {
			w, t = t, w
		}
		if plan, err = planHeader(w, t, d); err != nil {
			return ops.Change{}, err
		}
		wantPal, toPal = w.Palette.Entries, t.Palette.Entries
		wantView, toView = w.View(), t.View()
	} else {
		if wantPal, err = c.paletteAt(t.Rev, start); err != nil {
			return ops.Change{}, err
		}
		toPal = wantPal
	}
	cur := d.Palette.Entries
	wantIn := newTranslator(wantPal, cur)
	if plan != nil && plan.whole {
		wantIn = identity
	}

	if plan != nil && !plan.whole {
		if e, c, ok := plan.clash(cur); ok {
			what := "name"
			if c.Key == e.Key {
				what = "key"
			}
			return ops.Change{}, stuck("would bring back palette entry %q (key %s), but entry %q (key %s) has taken its %s since",
				e.Name, e.Key, c.Name, c.Key, what).
				WithHint("restoring it would recolor that entry's pixels, so --force can't override this")
		}
	}

	// Cels on the layers and frames the restored header no longer has go with
	// them; the step's own pixels are cleared first, so what is left there was
	// drawn or linked since and would be lost.
	keepLayers, keepFrames := len(d.Layers), len(d.Frames)
	if plan != nil && (plan.whole || plan.changes(itemOther)) {
		keepLayers, keepFrames = len(plan.to.Layers), len(plan.to.Frames)
	}
	lostPix, lostLinks := lostCels(d, keepLayers, keepFrames, pixels)

	if !req.Force {
		conf := Conflict{Target: t.Rev, Pixels: [][4]int{}, Txs: []string{}}
		// The checks below overlap, and a pixel counts once.
		changed := map[pixKey]bool{}
		add := func(p doc.PixelDelta) {
			k := pixelKey(p.Layer, p.Frame, p.X, p.Y)
			if changed[k] {
				return
			}
			changed[k] = true
			if conf.Count++; conf.Count <= MaxConflictPixels {
				conf.Pixels = append(conf.Pixels, [4]int{p.Layer, p.Frame, p.X, p.Y})
			}
		}
		for _, p := range pixels {
			if w, ok := wantIn.index(want(p)); !ok || d.Pixel(p.Layer, p.Frame, p.X, p.Y) != w {
				add(p)
			}
		}
		// Pixels drawn since on the part of the canvas the step would cut
		// off aren't among its own, and would be lost.
		if resized != nil {
			for _, p := range cutOff(d, resized.W, resized.H, pixels) {
				add(p)
			}
		}
		// Likewise the pixels of a cel the step would link again.
		for _, p := range linkedOver(d, links, req.Redo, pixels) {
			add(p)
		}
		for _, p := range lostPix {
			add(p)
		}
		for _, p := range displaced {
			add(p)
		}
		var hit headerHit
		if plan != nil {
			if plan.whole {
				for _, p := range renamed(d, plan, pixels) {
					add(p)
				}
			}
			if keys := plan.reusedKeys(t.Ops); len(keys) > 0 {
				since, err := c.keysSince(t.Rev, start)
				if err != nil {
					return ops.Change{}, err
				}
				for _, p := range drawnSince(d, keys, since, pixels) {
					add(p)
				}
				if hit.items, err = plan.dependents(d, keys); err != nil {
					return ops.Change{}, err
				}
			}
		}
		if plan != nil {
			if plan.whole {
				head, err := headerText(d.WithoutView())
				if err != nil {
					return ops.Change{}, err
				}
				w, err := headerText(plan.want.WithoutView())
				if err != nil {
					return ops.Change{}, err
				}
				hit.whole = head != w
			} else {
				hit.keys = plan.changedKeys(cur)
				items, err := plan.changedItems(d)
				if err != nil {
					return ops.Change{}, err
				}
				moved, deps := plan.movedVariants(d)
				hit.items, hit.deps = append(append(hit.items, items...), moved...), deps
				slices.Sort(hit.items)
				hit.items = slices.Compact(hit.items)
			}
		}
		conf.Meta = hit.any()
		if conf.Count > 0 || conf.Meta {
			conf.Txs = c.blame(t, req.Redo, changed, hit)
			return ops.Change{}, conflictErr(verb, name, conf, hit)
		}
	}

	// A linked cel that goes is unlinked first, so that the step's pixels
	// on it are not written through the link to a cel that stays.
	linkedGone := map[doc.CelKey]bool{}
	for _, l := range lostLinks {
		linkedGone[doc.CelKey{Layer: l.Layer, Frame: l.Frame}] = true
		d.SetLink(l.Layer, l.Frame, -1)
	}
	var head *doc.Doc
	var headText string
	if plan != nil {
		head = d.Header()
		if headText, err = headerText(d); err != nil {
			return ops.Change{}, err
		}
	}
	// Writes that keep the index are recorded too: with a header change
	// the index may name another entry afterwards, and NetPixels keeps
	// those and drops the rest.
	var rec []doc.PixelDelta
	set := func(layer, frame, x, y int, v doc.Index) {
		rec = append(rec, doc.PixelDelta{Layer: layer, Frame: frame, X: x, Y: y, Before: d.Pixel(layer, frame, x, y), After: v})
		d.SetPixel(layer, frame, x, y, v)
	}
	if resized != nil {
		// Work on the canvas that holds both sizes, so that what the step
		// cuts off is read before it goes.
		d.Resize(cw, rows)
	}
	if plan != nil && plan.whole {
		h := plan.to.Header()
		h.W, h.H = d.W, d.H
		d.SetHeader(h)
		for _, p := range pixels {
			set(p.Layer, p.Frame, p.X, p.Y, to(p))
		}
	} else if err := c.merge(d, plan, pixels, to, toPal, set, stuck); err != nil {
		return ops.Change{}, err
	}
	if meta != nil {
		d.SetView(restoreView(d, curView, wantView, toView))
	}
	// What --force links over is recorded too.
	for _, p := range linkedOver(d, links, req.Redo, pixels) {
		set(p.Layer, p.Frame, p.X, p.Y, doc.Transparent)
	}
	if resized != nil {
		// What --force cuts off is recorded, so that the entry can be undone.
		for _, p := range cutOff(d, resized.W, resized.H, pixels) {
			set(p.Layer, p.Frame, p.X, p.Y, doc.Transparent)
		}
		d.Resize(resized.W, resized.H)
	}
	// What --force drops with a layer or frame is recorded too: the pixels of
	// the cels that hold their own, and the links of the others.
	for _, p := range lostPix {
		if !linkedGone[doc.CelKey{Layer: p.Layer, Frame: p.Frame}] {
			set(p.Layer, p.Frame, p.X, p.Y, doc.Transparent)
		}
	}
	d.ApplyLinks(links, !req.Redo, false) // new links after them
	d.TrimCels()
	if err := d.Validate(); err != nil {
		return ops.Change{}, stuck("would leave an invalid document: %s", err).
			WithHint("a later transaction depends on it; undo that one first. --force can't override this")
	}
	// A link to an emptied cel would be lost without a trace: the document is
	// written without it. Validate allows one while the cel is there.
	if dead := d.DeadLinks(); len(dead) > 0 {
		k := dead[0]
		return ops.Change{}, stuck("would empty the cel that cel (layer %d, frame %d) links to", k.Layer, k.Frame).
			WithHint("undo the link first (--any reaches another author's), or have another author cel unlink it. --force can't override this")
	}
	var ch ops.Change
	if plan != nil {
		after, err := headerText(d)
		if err != nil {
			return ops.Change{}, err
		}
		if after != headText {
			ch.Meta = &doc.MetaDelta{Before: head, After: d.Header()}
		}
	}
	for _, l := range links {
		l.Before, l.After = l.After, l.Before // what was applied is the inverse of the entry's
		if req.Redo {
			l.Before, l.After = l.After, l.Before
		}
		ch.Links = append(ch.Links, l)
	}
	ch.Links = append(ch.Links, lostLinks...)
	slices.SortFunc(ch.Links, func(a, b doc.LinkDelta) int {
		return cmp.Or(cmp.Compare(a.Layer, b.Layer), cmp.Compare(a.Frame, b.Frame))
	})
	ch.Pixels = ops.NetPixels([]ops.Change{{Pixels: rec, Meta: ch.Meta}})
	ch.BBox = ops.BBox(ch.Pixels)
	return ch, nil
}

// mergeItems returns now, one kind of header item by name, with those that
// plan changes as they are in back, or gone when back has none.
func mergeItems[V any](plan *headerPlan, kind string, now, back map[string]V) map[string]V {
	out := map[string]V{}
	for name, v := range now {
		if !plan.changes(kind + name) {
			out[name] = v
		}
	}
	for name, v := range back {
		if plan.changes(kind + name) {
			out[name] = v
		}
	}
	return out
}

// merge applies a step key by key: the palette entries it touched
// are merged into the document's palette, every cel, part and ramp is
// renumbered to match, each item of the rest of the header is restored only
// when the step changed it, and the step's pixels are set, carried from toPal into
// the new palette. Pixels, ramps or parts still using an entry the merge
// drops, and pixels restored to an entry that no longer exists, are
// conflicts --force can't override.
func (c Chain) merge(d *doc.Doc, plan *headerPlan, pixels []doc.PixelDelta, to func(doc.PixelDelta) doc.Index,
	toPal []doc.Entry, set func(layer, frame, x, y int, v doc.Index), stuck func(string, ...any) *errs.Error,
) error {
	cur := d.Palette.Entries
	pal := cur
	if plan != nil {
		pal = plan.palette(cur)
	}
	renum := newTranslator(cur, pal)
	inUse := func(v doc.Index, where string) error {
		return stuck("would remove palette entry %q (key %s), which %s still uses", cur[v].Name, cur[v].Key, where).
			WithHint("a later transaction depends on it; undo that one first. --force can't override this")
	}
	gone := func(e doc.Entry, where string) error {
		return stuck("would restore %s to palette entry %q (key %s), which has been removed since", where, e.Name, e.Key).
			WithHint("add the entry back with palette add first. --force can't override this")
	}

	if plan != nil {
		now, back := d.Header(), plan.to.Header()
		src := now
		if plan.changes(itemOther) {
			src = back
		}
		src.W, src.H = d.W, d.H // apply sets the size
		fromNow, fromBack := renum, newTranslator(back.Palette.Entries, pal)
		// carry renumbers the indices of the item called name, which it changes
		// in place: one restored from the palette it was written with, one that
		// stays from the palette it is in.
		carry := func(name, where string, at []doc.Index) error {
			restored := plan.changes(name)
			for i, v := range at {
				from := fromNow
				if restored {
					from = fromBack
				}
				n, ok := from.index(v)
				switch {
				case ok:
					at[i] = n
				case restored:
					return gone(back.Palette.Entries[v], where)
				default:
					return inUse(v, where)
				}
			}
			return nil
		}
		ramps := mergeItems(plan, itemRamp, now.Ramps, back.Ramps)
		for _, rn := range doc.SortedKeys(ramps) {
			if err := carry(itemRamp+rn, fmt.Sprintf("ramp %q", rn), ramps[rn].Steps); err != nil {
				return err
			}
		}
		parts := mergeItems(plan, itemPart, now.Parts, back.Parts)
		for _, pn := range doc.SortedKeys(parts) {
			if err := carry(itemPart+pn, fmt.Sprintf("part %q", pn), parts[pn].Pix); err != nil {
				return err
			}
		}
		variants := mergeItems(plan, itemVariant, now.Variants, back.Variants)
		config, allowed, from := now.Lint, now.Lint.AllowAlpha, fromNow
		if plan.changes(itemLint) {
			config = back.Lint
		}
		if plan.changes(itemAllow) {
			allowed, from = back.Lint.AllowAlpha, fromBack
		}
		// A permission restored for a color that has gone is dropped: it says
		// nothing any more. One given since to a color the step takes away is
		// a later change that depends on it, like a ramp's step.
		var allow []doc.Index
		for _, v := range allowed {
			if n, ok := from.index(v); ok {
				allow = append(allow, n)
			} else if !plan.changes(itemAllow) {
				return inUse(v, "the lint setting allow_alpha")
			}
		}
		slices.Sort(allow)
		config.AllowAlpha = allow
		src.Ramps, src.Parts, src.Variants, src.Lint = ramps, parts, variants, config
		// Data goes with what it is on. What was put on a part or an anchor
		// that the step takes away is a later change that depends on it.
		src.Data = mergeItems(plan, itemData, now.Data, back.Data)
		for _, on := range doc.SortedKeys(src.Data) {
			if src.HasDataTarget(on) {
				continue
			}
			if !plan.changes(itemData + on) {
				return stuck("would remove what the data on %q is on", on).
					WithHint("a later transaction depends on it; undo that one first, or remove the data with data rm. --force can't override this")
			}
			delete(src.Data, on)
		}
		src.Palette.Entries = pal
		d.SetHeader(src)
	}

	// The step's own pixels, in the new palette. Keys follow links, so a
	// pixel the step sets is never renumbered as well.
	toIn := newTranslator(toPal, pal)
	own := make(map[pixKey]doc.Index, len(pixels))
	for _, p := range pixels {
		v, ok := toIn.index(to(p))
		if !ok {
			if int(to(p)) >= len(toPal) {
				return stuck("would set pixel %d,%d to index %d, past the end of its palette", p.X, p.Y, to(p)).
					WithHint("the history log is out of step with the document; --force can't override this")
			}
			return gone(toPal[to(p)], fmt.Sprintf("pixel %d,%d", p.X, p.Y))
		}
		own[pixelKey(p.Layer, linkFrame(d, p.Layer, p.Frame), p.X, p.Y)] = v
	}
	if !renum.same {
		for _, ck := range d.CelKeys() {
			cel := d.Cels[ck]
			if cel.Linked {
				continue // shares the pixels of an unlinked cel, renumbered there
			}
			for i, v := range cel.Pix {
				x, y := i%d.W, i/d.W
				if _, ok := own[pixelKey(ck.Layer, ck.Frame, x, y)]; ok {
					continue
				}
				n, ok := renum.index(v)
				if !ok {
					return inUse(v, fmt.Sprintf("pixel %d,%d", x, y))
				}
				set(ck.Layer, ck.Frame, x, y, n)
			}
		}
	}
	for _, p := range pixels {
		set(p.Layer, p.Frame, p.X, p.Y, own[pixelKey(p.Layer, linkFrame(d, p.Layer, p.Frame), p.X, p.Y)])
	}
	return nil
}

// renamed returns the pixels of d, not among pixels, whose index names another
// key once plan restores the whole palette. The step wrote every pixel it
// renumbered, so these were drawn since, and would silently change color.
func renamed(d *doc.Doc, plan *headerPlan, pixels []doc.PixelDelta) []doc.PixelDelta {
	own := make(map[pixKey]bool, len(pixels))
	for _, p := range pixels {
		own[pixelKey(p.Layer, linkFrame(d, p.Layer, p.Frame), p.X, p.Y)] = true
	}
	from, to := d.Palette.Entries, plan.to.Palette.Entries
	var out []doc.PixelDelta
	for _, ck := range d.CelKeys() {
		cel := d.Cels[ck]
		if cel.Linked {
			continue
		}
		for i, v := range cel.Pix {
			x, y := i%d.W, i/d.W
			if (int(v) >= len(to) || !doc.SameKey(from[v].Key, to[v].Key)) &&
				!own[pixelKey(ck.Layer, ck.Frame, x, y)] {
				out = append(out, doc.PixelDelta{Layer: ck.Layer, Frame: ck.Frame, X: x, Y: y, Before: v})
			}
		}
	}
	return out
}

// drawnSince returns the pixels of d, not among pixels, that have one of keys
// and had another when the step was made. since is what keysSince returns.
func drawnSince(d *doc.Doc, keys []string, since map[pixKey]string, pixels []doc.PixelDelta) []doc.PixelDelta {
	own := make(map[pixKey]bool, len(pixels))
	for _, p := range pixels {
		own[pixelKey(p.Layer, linkFrame(d, p.Layer, p.Frame), p.X, p.Y)] = true
	}
	var out []doc.PixelDelta
	for _, ck := range d.CelKeys() {
		cel := d.Cels[ck]
		if cel.Linked {
			continue
		}
		for i, v := range cel.Pix {
			at := pixelKey(ck.Layer, ck.Frame, i%d.W, i/d.W)
			was, written := since[at]
			k := d.Palette.Entries[v].Key
			if written && !own[at] && slices.Contains(keys, k) && !doc.SameKey(was, k) {
				out = append(out, doc.PixelDelta{Layer: ck.Layer, Frame: ck.Frame, X: int(at.x), Y: int(at.y), Before: v})
			}
		}
	}
	return out
}

// cutOff returns the pixels of d beyond a w x h canvas that are not among
// pixels: the ones a change to that size would lose.
func cutOff(d *doc.Doc, w, h int, pixels []doc.PixelDelta) []doc.PixelDelta {
	own := make(map[pixKey]bool, len(pixels))
	for _, p := range pixels {
		own[pixelKey(p.Layer, linkFrame(d, p.Layer, p.Frame), p.X, p.Y)] = true
	}
	var out []doc.PixelDelta
	for _, ck := range d.CelKeys() {
		cel := d.Cels[ck]
		if cel.Linked {
			continue
		}
		for i, v := range cel.Pix {
			x, y := i%d.W, i/d.W
			if v != doc.Transparent && (x >= w || y >= h) && !own[pixelKey(ck.Layer, ck.Frame, x, y)] {
				out = append(out, doc.PixelDelta{Layer: ck.Layer, Frame: ck.Frame, X: x, Y: y})
			}
		}
	}
	return out
}

// linkedOver returns the pixels, not among pixels, of the cels the step
// would link again: they were drawn after it took the link away, and linking
// would lose them.
func linkedOver(d *doc.Doc, links []doc.LinkDelta, redo bool, pixels []doc.PixelDelta) []doc.PixelDelta {
	own := make(map[pixKey]bool, len(pixels))
	for _, p := range pixels {
		own[pixelKey(p.Layer, p.Frame, p.X, p.Y)] = true
	}
	var out []doc.PixelDelta
	for _, l := range links {
		to := l.Before
		if redo {
			to = l.After
		}
		cel := d.Cels[doc.CelKey{Layer: l.Layer, Frame: l.Frame}]
		if to < 0 || cel == nil || cel.Linked {
			continue
		}
		for i, v := range cel.Pix {
			x, y := i%d.W, i/d.W
			if v != doc.Transparent && !own[pixelKey(l.Layer, l.Frame, x, y)] {
				out = append(out, doc.PixelDelta{Layer: l.Layer, Frame: l.Frame, X: x, Y: y, Before: v})
			}
		}
	}
	return out
}

// lostCels returns what going down to layers layers and frames frames takes
// from d besides the step's own pixels: the pixels the cels beyond that show,
// and the links among those cels as deltas to "not linked". They were drawn
// or linked after the step, and go with the layer or frame.
func lostCels(d *doc.Doc, layers, frames int, pixels []doc.PixelDelta) ([]doc.PixelDelta, []doc.LinkDelta) {
	gone := func(k doc.CelKey) bool { return k.Layer >= layers || k.Frame >= frames }
	own := make(map[pixKey]bool, len(pixels))
	for _, p := range pixels {
		own[pixelKey(p.Layer, p.Frame, p.X, p.Y)] = true
	}
	var px []doc.PixelDelta
	var links []doc.LinkDelta
	for _, ck := range d.CelKeys() {
		if !gone(ck) {
			continue
		}
		cel := d.Cels[ck]
		src := ck
		if cel.Linked {
			src = doc.CelKey{Layer: ck.Layer, Frame: cel.LinkFrame}
		}
		shown := d.Cels[src]
		if shown == nil || shown.Linked {
			continue
		}
		n := 0
		for i, v := range shown.Pix {
			x, y := i%d.W, i/d.W
			// The step clears its own pixels on cels that go as well.
			if v != doc.Transparent && (!gone(src) || !own[pixelKey(src.Layer, src.Frame, x, y)]) {
				px = append(px, doc.PixelDelta{Layer: ck.Layer, Frame: ck.Frame, X: x, Y: y, Before: v})
				n++
			}
		}
		if cel.Linked && n > 0 {
			links = append(links, doc.LinkDelta{Layer: ck.Layer, Frame: ck.Frame, Before: cel.LinkFrame, After: -1})
		}
	}
	return px, links
}

// lastApplied returns the rev that last applied or reverted t: its own, a
// redo's or an undo's. The document then held what t left, or what undoing
// it left.
func (c Chain) lastApplied(t pxofile.Entry) int {
	rev := t.Rev
	for _, e := range c.Entries {
		if e.Kind != "" && e.Target == t.Rev {
			rev = e.Rev
		}
	}
	return rev
}

// changedOn returns the pixels in which d differs from then, the same
// document at the rev the step left, on the cels of the slots in shift and
// those linked into them. Undoing or redoing the step moves those slots and
// only the pixels it wrote itself, so what was drawn there since would end
// up on another layer or frame. Colors compare by palette key, and a cel
// whose link changed counts with all it shows.
func changedOn(d, then *doc.Doc, shift doc.Shift) []doc.PixelDelta {
	keys := map[doc.CelKey]bool{}
	for _, x := range []*doc.Doc{d, then} {
		for k := range x.Cels {
			if shift.Layers.Has(k.Layer) || shift.Frames.Has(k.Frame) ||
				shift.Frames.Has(x.LinkOf(k.Layer, k.Frame)) {
				keys[k] = true
			}
		}
	}
	in := newTranslator(then.Palette.Entries, d.Palette.Entries)
	var out []doc.PixelDelta
	for _, k := range slices.SortedFunc(maps.Keys(keys), func(a, b doc.CelKey) int {
		return cmp.Or(cmp.Compare(a.Layer, b.Layer), cmp.Compare(a.Frame, b.Frame))
	}) {
		relinked := d.LinkOf(k.Layer, k.Frame) != then.LinkOf(k.Layer, k.Frame)
		for i := range d.W * d.H {
			x, y := i%d.W, i/d.W
			got, was := d.Pixel(k.Layer, k.Frame, x, y), then.Pixel(k.Layer, k.Frame, x, y)
			w, ok := in.index(was)
			if !ok || got != w || relinked && (got != doc.Transparent || was != doc.Transparent) {
				out = append(out, doc.PixelDelta{Layer: k.Layer, Frame: k.Frame, X: x, Y: y, Before: got})
			}
		}
	}
	return out
}

// linkFrame is the frame whose cel holds the pixels of (layer, frame).
func linkFrame(d *doc.Doc, layer, frame int) int {
	if c := d.Cels[doc.CelKey{Layer: layer, Frame: frame}]; c != nil && c.Linked {
		return c.LinkFrame
	}
	return frame
}

// blame lists the transactions after t that changed the given pixels or
// the part of the header hit names, oldest first. For a redo the search
// starts at the latest undo of t. Entries of t's own transaction and normal
// entries that are currently undone don't count. Neither do undo and redo
// entries whose target comes after t: the target stands for their net
// effect.
func (c Chain) blame(t pxofile.Entry, redo bool, pixels map[pixKey]bool, hit headerHit) []string {
	own := map[int]bool{}
	start := -1
	for i, e := range c.Entries {
		if e.Tx == t.Tx && e.Kind == "" {
			own[e.Rev] = true
		}
		if e.Rev == t.Rev || redo && e.Kind == pxofile.KindUndo && e.Target == t.Rev {
			start = i
		}
	}
	out := []string{}
	for _, e := range c.Entries[start+1:] {
		if e.Tx == t.Tx || e.Kind != "" && (own[e.Target] || e.Target > t.Rev) || e.Kind == "" && c.undone[e.Rev] ||
			slices.Contains(out, e.Tx) {
			continue
		}
		if hit.touches(e) || len(pixels) > 0 && touchesPixels(e, pixels) {
			out = append(out, e.Tx)
		}
	}
	return out
}

func touchesPixels(e pxofile.Entry, pixels map[pixKey]bool) bool {
	hit := false
	_ = pxofile.EachPixel(e.Undo.Pixels, func(p doc.PixelDelta) {
		hit = hit || pixels[pixelKey(p.Layer, p.Frame, p.X, p.Y)]
	})
	if hit {
		return true
	}
	// A cel linked or unlinked since counts for the pixels it shows.
	return slices.ContainsFunc(pxofile.DecodeLinks(e.Undo.Links), func(l doc.LinkDelta) bool {
		for k := range pixels {
			if int(k.layer) == l.Layer && int(k.frame) == l.Frame {
				return true
			}
		}
		return false
	})
}

func conflictErr(verb, name string, conf Conflict, hit headerHit) error {
	var what []string
	if conf.Count > 0 {
		what = append(what, fmt.Sprintf("%d %s", conf.Count, plural(conf.Count, "pixel", "pixels")))
	}
	switch {
	case hit.whole:
		what = append(what, "the document header (palette, ramps, ...)")
	case len(hit.keys) > 0:
		what = append(what, plural(len(hit.keys), "palette entry ", "palette entries ")+strings.Join(hit.keys, ", "))
	}
	what = append(what, hit.items...)
	by := "outside the history log"
	if len(conf.Txs) > 0 {
		by = "by " + strings.Join(conf.Txs, ", ")
	}
	return errs.New(errs.UndoConflict, "%s %s would overwrite later changes to %s", verb, name, strings.Join(what, " and ")).
		WithHint("they were changed %s; pass --force to %s anyway", by, strings.TrimSuffix(verb, "ing")).
		WithDetails(conf)
}

// headerText is the canonical text of d's header, as meta snapshots store it.
func headerText(d *doc.Doc) (string, error) {
	b, err := pxofile.Serialize(d.Header())
	return string(b), err
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// checkLayers fails when the layers of d are not the ones the entry's pixel
// deltas index: they carry layer indices, and a later layer step
// (by another author, as plain undo skips those) may have renumbered them.
// A step that changed the layers expects its own result, the layers after
// it when undoing and before it when redoing. Any other step expects the
// layers as they were when it ran, which the first later step that changed
// the layers records as its before state. Without one nothing has changed.
func (c Chain) checkLayers(d *doc.Doc, t pxofile.Entry, meta *doc.MetaDelta, redo bool) error {
	var want []string
	if meta != nil && !slices.Equal(layerNames(meta.Before), layerNames(meta.After)) {
		want = layerNames(meta.After)
		if redo {
			want = layerNames(meta.Before)
		}
	} else {
		i := slices.IndexFunc(c.Entries, func(e pxofile.Entry) bool { return e.Rev == t.Rev })
		for _, e := range c.Entries[i+1:] {
			if len(e.Undo.Meta) == 0 {
				continue
			}
			m, err := pxofile.DecodeMeta(e.Undo.Meta)
			if err != nil {
				return err
			}
			if !slices.Equal(layerNames(m.Before), layerNames(m.After)) {
				want = layerNames(m.Before)
				break
			}
		}
	}
	if want != nil && !slices.Equal(want, layerNames(d)) {
		return fmt.Errorf("it was written for layers %s, the document has %s; undo the later layer changes first",
			strings.Join(want, ", "), strings.Join(layerNames(d), ", "))
	}
	return nil
}

// layerNames returns the names of d's layers, bottom first.
func layerNames(d *doc.Doc) []string {
	names := make([]string, len(d.Layers))
	for i, l := range d.Layers {
		names[i] = l.Name
	}
	return names
}

// checkFrames fails when a later step renumbered frames. Frames have no
// names to compare, so unlike checkLayers this looks at the log: a later
// normal entry in effect whose lines include frame add, rm or mv, or that
// changed the number of frames, as layer import --frames does. When
// that step has been undone it no longer counts, also when this run
// is what undid it, and one this run redid counts again.
func (c Chain) checkFrames(t pxofile.Entry) error {
	i := slices.IndexFunc(c.Entries, func(e pxofile.Entry) bool { return e.Rev == t.Rev })
	for _, e := range c.Entries[i+1:] {
		if e.Kind != "" || c.Undone(e.Rev) {
			continue
		}
		restacked := slices.ContainsFunc(e.Ops, ops.RestacksFrames)
		if !restacked && len(e.Undo.Meta) > 0 {
			m, err := pxofile.DecodeMeta(e.Undo.Meta)
			if err != nil {
				return err
			}
			restacked = len(m.Before.Frames) != len(m.After.Frames)
		}
		if restacked {
			return fmt.Errorf("a later step (rev %d, %s) added, removed or moved frames; undo it first", e.Rev, e.Tx)
		}
	}
	return nil
}
