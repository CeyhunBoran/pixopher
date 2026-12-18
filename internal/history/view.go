package history

import (
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// View-only transactions (D150). The active layer and frame, the solo layer
// and the onion skin are stored in the header and logged like any step, but
// they are not what a person means by "undo what was just done": undo skips
// them, and leaves those settings alone when it restores the rest of a header.

// viewOnly reports whether e changes nothing but view settings: it has no
// pixel, link or shifted-slot deltas, and the header snapshots of its meta
// delta are the same once the view settings are set aside. An entry that
// can't be read is not view-only.
func viewOnly(e pxofile.Entry) bool {
	u := e.Undo
	if e.Kind != "" || u.Pixels != "" || len(u.Links) > 0 || len(u.Shifted) > 0 || len(u.Meta) == 0 {
		return false
	}
	m, err := pxofile.DecodeMeta(u.Meta)
	if err != nil || m == nil {
		return false
	}
	before, err1 := headerText(m.Before.WithoutView())
	after, err2 := headerText(m.After.WithoutView())
	return err1 == nil && err2 == nil && before == after
}

// ViewOnly reports whether the normal entry at rev changes only view
// settings (D150).
func (c Chain) ViewOnly(rev int) bool { return c.view[rev] }

// viewTx reports whether every entry of the transaction tx (indices into
// c.Entries) is view-only.
func (c Chain) viewTx(tx []int) bool {
	for _, i := range tx {
		if !c.view[c.Entries[i].Rev] {
			return false
		}
	}
	return true
}

// hasViewOnly reports whether the chain holds a view-only entry.
func (c Chain) hasViewOnly() bool {
	for _, v := range c.view {
		if v {
			return true
		}
	}
	return false
}

// restoreView returns the view settings an undo or redo ends with. cur is
// what the document held before it, want what the step left (what it started
// from, for a redo) and to what the step restores. A setting goes back to
// its value in to only while it still has its value in want, so another
// author's later change to it stays; and one that names a layer or frame the
// document no longer has falls back (the bottom layer, no solo, the last
// frame).
func restoreView(d *doc.Doc, cur, want, to doc.View) doc.View {
	pick := func(c, w, t string) string {
		if c == w {
			return t
		}
		return c
	}
	pickN := func(c, w, t int) int {
		if c == w {
			return t
		}
		return c
	}
	v := doc.View{
		ActiveLayer: pick(cur.ActiveLayer, want.ActiveLayer, to.ActiveLayer),
		ActiveFrame: pickN(cur.ActiveFrame, want.ActiveFrame, to.ActiveFrame),
		SoloLayer:   pick(cur.SoloLayer, want.SoloLayer, to.SoloLayer),
		OnionBefore: pickN(cur.OnionBefore, want.OnionBefore, to.OnionBefore),
		OnionAfter:  pickN(cur.OnionAfter, want.OnionAfter, to.OnionAfter),
	}
	if v.ActiveLayer != "" && d.LayerIndex(v.ActiveLayer) < 0 {
		v.ActiveLayer = ""
	}
	if v.SoloLayer != "" && d.LayerIndex(v.SoloLayer) < 0 {
		v.SoloLayer = ""
	}
	if v.ActiveFrame >= len(d.Frames) {
		v.ActiveFrame = max(len(d.Frames)-1, 0)
	}
	return v
}
