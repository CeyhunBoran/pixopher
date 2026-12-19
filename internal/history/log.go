package history

import (
	"slices"

	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// LogEntry is one entry of `log --json`: a history entry without its undo
// deltas, plus whether it is currently undone.
type LogEntry struct {
	Rev    int      `json:"rev"`
	Tx     string   `json:"tx"`
	TS     string   `json:"ts"`
	Author string   `json:"author"`
	Kind   string   `json:"kind,omitempty"`
	Target int      `json:"target,omitempty"`
	Name   string   `json:"name,omitempty"`
	Msg    string   `json:"msg,omitempty"`
	Ops    []string `json:"ops"`
	BBox   []int    `json:"bbox,omitempty"`
	Undone bool     `json:"undone,omitempty"`
}

// Log lists the chain's entries, newest first, at most limit of them (0 is
// all). The list is never nil.
func (c Chain) Log(limit int) []LogEntry {
	entries := []LogEntry{}
	for _, e := range slices.Backward(c.Entries) {
		if limit > 0 && len(entries) == limit {
			break
		}
		lines := e.Ops
		if lines == nil {
			lines = []string{}
		}
		entries = append(entries, LogEntry{
			Rev: e.Rev, Tx: e.Tx, TS: e.TS, Author: e.Author, Kind: e.Kind, Target: e.Target, Name: e.Name,
			Msg: e.Msg, Ops: lines, BBox: e.BBox, Undone: e.Kind == "" && c.Undone(e.Rev),
		})
	}
	return entries
}

// IsUndoRedo reports whether the entry is an undo or a redo.
func (e LogEntry) IsUndoRedo() bool {
	return e.Kind == pxofile.KindUndo || e.Kind == pxofile.KindRedo
}
