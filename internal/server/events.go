package server

import (
	"bytes"
	"encoding/json"
	"sync"
	"sync/atomic"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/engine"
)

// The events of docs/live-view.md#event-model. Their JSON is public API.
const (
	typeOp     = "op"
	typeTx     = "tx"
	typeReload = "reload"
)

// reloadEvent says to read the document again.
type reloadEvent struct {
	Type string `json:"type"`
	File string `json:"file"`
	Rev  int    `json:"rev"`
}

// opEvent is what one call wrote to one cel, before the file is written. It
// carries the colors and the size, because the file may not have them yet.
type opEvent struct {
	Type   string            `json:"type"`
	File   string            `json:"file"`
	Rev    int               `json:"rev"`
	Op     string            `json:"op"`
	Size   [2]int            `json:"size"`
	Layer  string            `json:"layer,omitempty"` // absent when no pixel was written
	Frame  *int              `json:"frame,omitempty"`
	Pixels [][3]any          `json:"pixels"` // [x, y, key]
	Colors map[string]string `json:"colors,omitempty"`
}

// txEvent is one history entry that was written.
type txEvent struct {
	Type   string   `json:"type"`
	File   string   `json:"file"`
	Rev    int      `json:"rev"`
	Author string   `json:"author"`
	Kind   string   `json:"kind,omitempty"`   // undo, redo or checkpoint
	Target int      `json:"target,omitempty"` // the rev it reverted or re-applied
	Name   string   `json:"name,omitempty"`   // a checkpoint's name
	Msg    string   `json:"msg,omitempty"`
	Ops    []string `json:"ops"`
	BBox   []int    `json:"bbox,omitempty"`
	Step   int      `json:"step"`
	Steps  int      `json:"steps"`
}

// A subscriber that falls this far behind is dropped, so that a stalled
// viewer never holds up a transaction or the server's memory. It may connect
// again, and gets a reload.
const (
	queueEvents = 4096
	queueBytes  = 64 << 20
)

type subscriber struct {
	doc    *served     // nil: every document
	events chan []byte // closed when the subscriber is dropped
	queued atomic.Int64
}

// read says an event taken from events has been dealt with.
func (s *subscriber) read(event []byte) { s.queued.Add(int64(-len(event))) }

// hub hands the events of the documents to their subscribers. Publishing
// never blocks.
type hub struct {
	mu     sync.Mutex // guards subs, closed and every served.rev
	subs   map[*subscriber]bool
	closed bool
}

// subscribe adds a subscriber to d, or with nil to all docs. It starts with a
// reload of each, so a viewer knows where it is.
func (h *hub) subscribe(d *served, docs []*served) *subscriber {
	s := &subscriber{doc: d, events: make(chan []byte, queueEvents+len(docs))}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		close(s.events)
		return s
	}
	for _, each := range docs {
		if d == nil || d == each {
			data := encode(reloadEvent{typeReload, each.File, each.rev})
			s.queued.Add(int64(len(data)))
			s.events <- data
		}
	}
	if h.subs == nil {
		h.subs = map[*subscriber]bool{}
	}
	h.subs[s] = true
	return s
}

func (h *hub) unsubscribe(s *subscriber) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.drop(s)
}

// drop removes s; h.mu is held.
func (h *hub) drop(s *subscriber) {
	if h.subs[s] {
		delete(h.subs, s)
		close(s.events)
	}
}

// close drops every subscriber and takes no more.
func (h *hub) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for s := range h.subs {
		h.drop(s)
	}
}

// watched reports whether anyone would get an event of d.
func (h *hub) watched(d *served) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		if s.doc == nil || s.doc == d {
			return true
		}
	}
	return false
}

// send queues data for the subscribers of d; h.mu is held.
func (h *hub) send(d *served, data []byte) {
	for s := range h.subs {
		if s.doc != nil && s.doc != d {
			continue
		}
		// An event larger than the limit still goes to a subscriber that
		// has nothing queued.
		if n := s.queued.Add(int64(len(data))); n > queueBytes && n > int64(len(data)) {
			h.drop(s)
			continue
		}
		select {
		case s.events <- data:
		default:
			h.drop(s)
		}
	}
}

func (h *hub) publish(d *served, event any) {
	data := encode(event)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.send(d, data)
}

// reload tells viewers of d to read the file again, at the rev they know.
func (h *hub) reload(d *served) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.send(d, encode(reloadEvent{typeReload, d.File, d.rev}))
}

// edited is reload after the file was changed from outside, to rev.
func (h *hub) edited(d *served, rev int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	d.rev = rev
	h.send(d, encode(reloadEvent{typeReload, d.File, rev}))
}

// commit sends one tx event per history entry written, or a reload when the
// document was replaced and has none.
func (h *hub) commit(d *served, c engine.Commit) {
	events := make([][]byte, 0, len(c.Entries))
	for i, e := range c.Entries {
		ops := e.Ops
		if ops == nil {
			ops = []string{}
		}
		events = append(events, encode(txEvent{
			Type: typeTx, File: d.File, Rev: e.Rev, Author: e.Author, Kind: e.Kind, Target: e.Target, Name: e.Name,
			Msg: e.Msg, Ops: ops, BBox: e.BBox, Step: i + 1, Steps: len(c.Entries),
		}))
	}
	if len(events) == 0 {
		events = append(events, encode(reloadEvent{typeReload, d.File, c.Rev}))
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	d.rev = c.Rev
	for _, data := range events {
		h.send(d, data)
	}
}

// op sends what a call wrote, one event per cel. A call that wrote no pixel,
// such as a palette change, still gets one.
func (h *hub) op(d *served, e engine.OpEvent) {
	base := opEvent{Type: typeOp, File: d.File, Rev: e.Rev, Op: e.Op, Size: [2]int{e.Doc.W, e.Doc.H}, Pixels: [][3]any{}}
	event, sent := base, false
	layer, frame := -1, -1
	flush := func() {
		if len(event.Pixels) > 0 {
			h.publish(d, event)
			sent = true
		}
	}
	for _, p := range e.Pixels {
		// A call that removes a layer or frame, or shrinks the canvas,
		// also writes what is gone afterwards.
		if p.Layer >= len(e.Doc.Layers) || p.Frame >= len(e.Doc.Frames) || p.X >= e.Doc.W || p.Y >= e.Doc.H {
			continue
		}
		if p.Layer != layer || p.Frame != frame {
			flush()
			layer, frame = p.Layer, p.Frame
			f := frame
			event = base
			event.Layer, event.Frame = e.Doc.Layers[layer].Name, &f
			event.Pixels, event.Colors = [][3]any{}, map[string]string{}
		}
		entry := e.Doc.Palette.Entries[p.After]
		event.Pixels = append(event.Pixels, [3]any{p.X, p.Y, entry.Key})
		event.Colors[entry.Key] = color.Hex(entry.Color)
	}
	flush()
	if !sent {
		h.publish(d, base)
	}
}

// encode returns the event as one line of JSON.
func encode(event any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(event) // strings and numbers can't fail
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}
