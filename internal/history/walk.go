package history

import (
	"slices"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// Oldest returns the oldest rev the chain can rebuild the document at: the
// rev before its first entry, when its entries run without a gap up to the
// document's rev, or the document's rev itself otherwise.
func (c Chain) Oldest(rev int) int {
	oldest := rev
	for _, e := range slices.Backward(c.Entries) {
		if e.Rev != oldest {
			break
		}
		oldest--
	}
	return oldest
}

// Walker steps a copy of a document forward through its history, one entry
// at a time, from the deltas of the log. It costs one At for the
// start and one entry's deltas per step, where calling At for each rev
// would walk the chain again every time.
type Walker struct {
	// Doc is the document at the rev of the last step taken. It is the
	// walker's own copy; Step changes it in place.
	Doc     *doc.Doc
	entries []pxofile.Entry // the entries still to apply, oldest first
	metas   pxofile.MetaReader
}

// Walk starts a walker at rev from of d, the document the chain was built
// for, that can step up to rev to. A rev the log can't reach is no_history,
// as for At.
func Walk(d *doc.Doc, c Chain, from, to int) (*Walker, error) {
	if to < from || to > d.Rev {
		return nil, errs.New(errs.OutOfBounds, "rev %d is not in %d..%d", to, from, d.Rev).WithArg("to")
	}
	start, err := At(d, c, from)
	if err != nil {
		return nil, err
	}
	w := &Walker{Doc: start}
	for _, e := range c.Entries {
		if e.Rev > from && e.Rev <= to {
			w.entries = append(w.entries, e)
		}
	}
	return w, nil
}

// Next returns the entry Step applies next, and false when there is none.
func (w *Walker) Next() (pxofile.Entry, bool) {
	if len(w.entries) == 0 {
		return pxofile.Entry{}, false
	}
	return w.entries[0], true
}

// Step applies the next entry and returns it. Pixels, when set, is called
// after each of its pixels is written, with how many it has written so far
// and how many there are, so a caller can show a step being drawn; the
// header, which can change the canvas, is in place before the first.
func (w *Walker) Step(pixels func(n, of int)) (pxofile.Entry, error) {
	e, ok := w.Next()
	if !ok {
		return e, errs.New(errs.NoHistory, "no entry left to step through")
	}
	w.entries = w.entries[1:]
	if err := forward(w.Doc, e, &w.metas, pixels); err != nil {
		return e, err
	}
	w.Doc.Rev = e.Rev
	return e, nil
}

// PixelCount returns how many pixel deltas entry e has.
func PixelCount(e pxofile.Entry) (int, error) {
	return pxofile.CountPixels(e.Undo.Pixels)
}

// forward applies entry e to d, which holds the state before it: the
// mirror of revert, in the order of ops.Reapply. Every earlier entry
// has been applied, so the After values are written as they are.
func forward(d *doc.Doc, e pxofile.Entry, metas *pxofile.MetaReader, each func(n, of int)) error {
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
	if meta != nil {
		d.SetHeader(meta.After)
	}
	d.ApplyLinks(links, false, true)
	for i, p := range pixels {
		// A step that shrank the canvas has pixels off the one it left,
		// where they are transparent.
		if (p.X >= d.W || p.Y >= d.H) && p.After != doc.Transparent {
			return errs.New(errs.NoHistory, "rev %d (%s) has a pixel %d,%d outside the %dx%d canvas", e.Rev, e.Tx, p.X, p.Y, d.W, d.H).
				WithHint("the history log is out of step with the document").WithArg("since")
		}
		d.SetPixel(p.Layer, p.Frame, p.X, p.Y, p.After)
		if each != nil {
			each(i+1, len(pixels))
		}
	}
	d.ApplyLinks(links, false, false)
	d.TrimCels()
	return nil
}
