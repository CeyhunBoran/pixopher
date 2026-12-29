package history

import (
	"slices"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// At returns a copy of d as it was at rev, by reverting the chain's entries
// above rev, newest first, with their own deltas. Undo and redo entries
// carry deltas too, so they revert like any other. d is the document
// the chain was built for, at the chain's rev, and is left unchanged.
//
// Every later entry has already been reverted when an entry is, so the
// document is exactly the state the entry left, and its pixel deltas can
// be written back as they are, with no conflict checks or palette
// translation. A rev the log can't reach is no_history.
func At(d *doc.Doc, c Chain, rev int) (*doc.Doc, error) {
	if rev < 0 || rev > d.Rev {
		return nil, errs.New(errs.OutOfBounds, "rev %d is not in 0..%d", rev, d.Rev).
			WithHint("the document is at rev %d", d.Rev).WithArg("since")
	}
	var back []pxofile.Entry // the entries to revert, oldest first
	for _, e := range c.Entries {
		if e.Rev > rev {
			back = append(back, e)
		}
	}
	// The chain must hold every rev from rev+1 to the document's, once.
	for i, e := range back {
		if e.Rev != rev+1+i {
			return nil, c.noReach(rev, d.Rev)
		}
	}
	if len(back) != d.Rev-rev {
		return nil, c.noReach(rev, d.Rev)
	}

	out := d.Clone()
	var metas pxofile.MetaReader
	for _, e := range slices.Backward(back) {
		if err := revert(out, e, &metas); err != nil {
			return nil, err
		}
	}
	out.Rev = rev
	if err := out.Validate(); err != nil {
		return nil, errs.New(errs.NoHistory, "rev %d can't be rebuilt from the history log: %v", rev, err).
			WithHint("the log is out of step with the document").WithArg("since")
	}
	return out, nil
}

// noReach is the error for a rev that the chain can't get to from last, the
// document's: an entry between them is missing.
func (c Chain) noReach(rev, last int) error {
	e := errs.New(errs.NoHistory, "the history log can't reach rev %d", rev).WithArg("since")
	oldest := c.Oldest(last)
	if n := len(c.Entries); n == 0 || c.Entries[n-1].Rev <= rev {
		return e.WithHint("the document has no history log for the revs after it")
	}
	if oldest == last {
		return e.WithHint("the log has no entry for rev %d, the document's, so no earlier rev can be rebuilt", last)
	}
	return e.WithHint("the log has no entry for rev %d; the oldest rev it reaches is %d", oldest, oldest)
}

// room is how many pixels a change of d can have at most: all of its cels, or
// those of the larger document when meta changes its size, layers or frames.
func room(d *doc.Doc, meta *doc.MetaDelta) int {
	w, h, layers, frames := d.W, d.H, len(d.Layers), len(d.Frames)
	if meta != nil {
		for _, m := range []*doc.Doc{meta.Before, meta.After} {
			w, h, layers, frames = max(w, m.W), max(h, m.H), max(layers, len(m.Layers)), max(frames, len(m.Frames))
		}
	}
	return w * h * layers * frames
}

// checkWidth fails with no_history when the pixels of e were packed for a canvas
// of another width than the one it was made on, d's or the wider one of a step
// that resized it: they would land in the wrong places.
func checkWidth(d *doc.Doc, e pxofile.Entry, meta *doc.MetaDelta, width int) error {
	want := d.W
	if meta != nil {
		want = max(meta.Before.W, meta.After.W)
	}
	if width == 0 || width == want {
		return nil
	}
	return errs.New(errs.NoHistory, "rev %d (%s) has pixels for a canvas %d wide, not %d", e.Rev, e.Tx, width, want).
		WithHint("the history log is out of step with the document").WithArg("since")
}

// revert undoes entry e on d, which holds the state e left.
func revert(d *doc.Doc, e pxofile.Entry, metas *pxofile.MetaReader) error {
	meta, err := metas.Decode(e.Undo.Meta)
	if err != nil {
		return err
	}
	pixels, width, err := pxofile.DecodePixelsWidth(e.Undo.Pixels, room(d, meta))
	if err != nil {
		return err
	}
	if err := checkWidth(d, e, meta, width); err != nil {
		return err
	}
	links := pxofile.DecodeLinks(e.Undo.Links)
	// The order of a step, in reverse: links the step made go
	// first, so no pixel is written through one by mistake, and the links
	// it took away come back after the pixels.
	d.ApplyLinks(links, true, true)
	if meta != nil {
		d.SetHeader(meta.Before)
	}
	for _, p := range slices.Backward(pixels) {
		// A step that grew the canvas has pixels off the one it started
		// from, where they were transparent.
		if (p.X >= d.W || p.Y >= d.H) && p.Before != doc.Transparent {
			return errs.New(errs.NoHistory, "rev %d (%s) has a pixel %d,%d outside the %dx%d canvas", e.Rev, e.Tx, p.X, p.Y, d.W, d.H).
				WithHint("the history log is out of step with the document").WithArg("since")
		}
		d.SetPixel(p.Layer, p.Frame, p.X, p.Y, p.Before)
	}
	d.ApplyLinks(links, true, false)
	d.TrimCels()
	return nil
}
