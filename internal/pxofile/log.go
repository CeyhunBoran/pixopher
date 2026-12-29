package pxofile

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// LogPath returns the history log path of the document at path.
func LogPath(path string) string { return path + ".log" }

// Entry is one history log line: one step, with its rev and caption
// (docs/file-format.md#history-log-done). Field order is the JSON key order.
type Entry struct {
	Rev    int      `json:"rev"`
	Tx     string   `json:"tx"`
	TS     string   `json:"ts"` // UTC, RFC 3339, whole seconds
	Author string   `json:"author"`
	Kind   string   `json:"kind,omitempty"`   // "" for a normal step, KindUndo, KindRedo or KindCheckpoint
	Target int      `json:"target,omitempty"` // for undo and redo: the rev of the entry reverted or re-applied
	Name   string   `json:"name,omitempty"`   // for a checkpoint: its name
	Msg    string   `json:"msg,omitempty"`
	Ops    []string `json:"ops"`
	BBox   []int    `json:"bbox,omitempty"` // [x, y, w, h] of the changed pixels
	Undo   Undo     `json:"undo"`
}

// Entry kinds. A normal step has no kind.
const (
	KindUndo = "undo" // reverts the entry whose rev is Target
	KindRedo = "redo" // applies the entry whose rev is Target again
	// KindCheckpoint names the document as it is, and changes nothing.
	// Undo and redo skip it.
	KindCheckpoint = "checkpoint"
)

// Undo holds an entry's deltas in both directions, so it can be undone and
// redone without snapshots.
type Undo struct {
	Pixels string     `json:"pixels"` // EncodePixels; "" when no pixel changed
	Meta   []MetaSnap `json:"meta"`   // empty, or one header snapshot pair
	// Links are the cels linked or unlinked, as [layer, frame, before,
	// after] with -1 for "not linked". Left out when there are none.
	Links [][4]int `json:"links,omitempty"`
	// Shifted are the slots whose cels the step moved, as [layer from,
	// layer to, frame from, frame to], half-open. Left out when the
	// step restacked nothing.
	Shifted []int `json:"shifted,omitempty"`
}

// MetaSnap is a header change: the canonical .pxo text of the document
// header (no cels, rev 0) before and after the step.
type MetaSnap struct {
	Before string `json:"before"`
	After  string `json:"after"`
}

// EncodeMeta returns the log form of m, which may be nil.
func EncodeMeta(m *doc.MetaDelta) ([]MetaSnap, error) {
	if m == nil {
		return []MetaSnap{}, nil
	}
	before, err := Serialize(m.Before)
	if err != nil {
		return nil, err
	}
	after, err := Serialize(m.After)
	if err != nil {
		return nil, err
	}
	return []MetaSnap{{Before: string(before), After: string(after)}}, nil
}

// DecodeMeta parses the log form of a meta delta. It returns nil when snaps
// is empty.
func DecodeMeta(snaps []MetaSnap) (*doc.MetaDelta, error) {
	switch len(snaps) {
	case 0:
		return nil, nil
	case 1:
	default:
		return nil, invalid("history entry has %d meta snapshots, want at most 1", len(snaps))
	}
	before, err := Parse([]byte(snaps[0].Before))
	if err != nil {
		return nil, err
	}
	after, err := Parse([]byte(snaps[0].After))
	if err != nil {
		return nil, err
	}
	return &doc.MetaDelta{Before: before.Header(), After: after.Header()}, nil
}

// MetaReader is DecodeMeta for walking a log. A step's header is mostly the one
// the step before it left, so it keeps the last two it parsed. The documents it
// returns are shared: they must not be changed.
type MetaReader struct {
	last [2]struct {
		text   string
		header *doc.Doc
	}
}

// Decode is DecodeMeta, with headers that may be shared.
func (r *MetaReader) Decode(snaps []MetaSnap) (*doc.MetaDelta, error) {
	if len(snaps) != 1 {
		return DecodeMeta(snaps)
	}
	before, err := r.header(snaps[0].Before)
	if err != nil {
		return nil, err
	}
	after, err := r.header(snaps[0].After)
	if err != nil {
		return nil, err
	}
	r.last[0].text, r.last[0].header = snaps[0].Before, before
	r.last[1].text, r.last[1].header = snaps[0].After, after
	return &doc.MetaDelta{Before: before, After: after}, nil
}

func (r *MetaReader) header(text string) (*doc.Doc, error) {
	for _, l := range r.last {
		if l.header != nil && l.text == text {
			return l.header, nil
		}
	}
	d, err := Parse([]byte(text))
	if err != nil {
		return nil, err
	}
	return d.Header(), nil
}

// pixelsVersion is the first byte of packed pixel deltas.
const pixelsVersion = 1

// EncodePixels packs deltas, which must be sorted by layer, frame, y and x,
// into base64 (docs/file-format.md#history-log-done). Each cel is a group:
// layer, frame, canvas width and run count, then runs of consecutive pixels (in row-major
// order) that share the same before and after values, each as the gap from
// the previous run, the length, before and after. All numbers are unsigned
// varints. No deltas give "".
func EncodePixels(deltas []doc.PixelDelta, width int) string {
	if len(deltas) == 0 {
		return ""
	}
	type run struct{ pos, n, before, after int }
	var out []byte
	out = append(out, pixelsVersion)
	for i := 0; i < len(deltas); {
		layer, frame := deltas[i].Layer, deltas[i].Frame
		var runs []run
		for ; i < len(deltas) && deltas[i].Layer == layer && deltas[i].Frame == frame; i++ {
			p := deltas[i]
			pos := p.Y*width + p.X
			if n := len(runs); n > 0 {
				r := &runs[n-1]
				if r.pos+r.n == pos && r.before == int(p.Before) && r.after == int(p.After) {
					r.n++
					continue
				}
			}
			runs = append(runs, run{pos, 1, int(p.Before), int(p.After)})
		}
		out = binary.AppendUvarint(out, uint64(layer))
		out = binary.AppendUvarint(out, uint64(frame))
		out = binary.AppendUvarint(out, uint64(width))
		out = binary.AppendUvarint(out, uint64(len(runs)))
		end := 0
		for _, r := range runs {
			out = binary.AppendUvarint(out, uint64(r.pos-end))
			out = binary.AppendUvarint(out, uint64(r.n))
			out = binary.AppendUvarint(out, uint64(r.before))
			out = binary.AppendUvarint(out, uint64(r.after))
			end = r.pos + r.n
		}
	}
	return base64.StdEncoding.EncodeToString(out)
}

// DecodePixels unpacks EncodePixels output. A few bytes can stand for millions of
// pixels, so it fails when there are more than limit, what the document has
// room for.
func DecodePixels(s string, limit int) ([]doc.PixelDelta, error) {
	out, _, err := DecodePixelsWidth(s, limit)
	return out, err
}

// DecodePixelsWidth is DecodePixels that also returns the canvas
// width the deltas were encoded for, or 0 when there are none. Every cel of
// one entry must have the same width.
func DecodePixelsWidth(s string, limit int) ([]doc.PixelDelta, int, error) {
	n := 0
	width, err := eachRun(s, func(_, _, _, length int, _, _ doc.Index) { n += length })
	if err != nil {
		return nil, 0, err
	}
	if n > limit {
		return nil, 0, invalid("history entry has invalid pixel data: %d pixels, and the document has %d", n, limit)
	}
	if n == 0 {
		return nil, width, nil
	}
	out := make([]doc.PixelDelta, 0, n)
	err = EachPixel(s, func(p doc.PixelDelta) { out = append(out, p) })
	return out, width, err
}

// CountPixels returns how many deltas EncodePixels packed into s.
func CountPixels(s string) (int, error) {
	n := 0
	_, err := eachRun(s, func(_, _, _, length int, _, _ doc.Index) { n += length })
	return n, err
}

// EachPixel calls do with every delta that EncodePixels packed into s, without
// holding them all.
func EachPixel(s string, do func(doc.PixelDelta)) error {
	width, err := eachRun(s, func(_, _, _, _ int, _, _ doc.Index) {})
	if err != nil {
		return err
	}
	_, err = eachRun(s, func(layer, frame, pos, length int, before, after doc.Index) {
		for p := pos; p < pos+length; p++ {
			do(doc.PixelDelta{Layer: layer, Frame: frame, X: p % width, Y: p / width, Before: before, After: after})
		}
	})
	return err
}

// eachRun calls do with every run of EncodePixels output: length pixels from pos
// on, counted row by row, that share both values. It returns the canvas width.
func eachRun(s string, do func(layer, frame, pos, length int, before, after doc.Index)) (canvas int, err error) {
	if s == "" {
		return 0, nil
	}
	data, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return 0, invalid("history entry has invalid pixel data: %v", err)
	}
	bad := func(what string) error { return invalid("history entry has invalid pixel data: %s", what) }
	if len(data) == 0 || data[0] != pixelsVersion {
		return 0, bad("unknown encoding version")
	}
	r := bytes.NewReader(data[1:])
	const maxPos = doc.MaxSize * doc.MaxSize
	next := func(limit uint64) (int, error) {
		v, err := binary.ReadUvarint(r)
		if err != nil {
			return 0, bad("truncated")
		}
		if v > limit {
			return 0, bad("value out of range")
		}
		return int(v), nil
	}
	for r.Len() > 0 {
		var g [4]int
		for i, lim := range []uint64{1 << 16, 1 << 16, doc.MaxSize, maxPos} {
			if g[i], err = next(lim); err != nil {
				return 0, err
			}
		}
		layer, frame, width, runs := g[0], g[1], g[2], g[3]
		if width == 0 {
			return 0, bad("zero width")
		}
		if canvas != 0 && width != canvas {
			return 0, bad("cels have different widths")
		}
		canvas = width
		pos := 0
		for range runs {
			var f [4]int
			for i, lim := range []uint64{maxPos, maxPos, 1<<16 - 1, 1<<16 - 1} {
				if f[i], err = next(lim); err != nil {
					return 0, err
				}
			}
			pos += f[0]
			if f[1] == 0 || pos+f[1] > maxPos {
				return 0, bad("run out of range")
			}
			do(layer, frame, pos, f[1], doc.Index(f[2]), doc.Index(f[3]))
			pos += f[1]
		}
	}
	return canvas, nil
}

// MarshalEntries returns entries as JSON Lines. HTML characters in messages
// are not escaped.
func MarshalEntries(entries []Entry) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	for i := range entries {
		e := entries[i]
		if e.Ops == nil {
			e.Ops = []string{}
		}
		if e.Undo.Meta == nil {
			e.Undo.Meta = []MetaSnap{}
		}
		if err := enc.Encode(&e); err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

// CheckLog fails with io when the log at path is there but can't be written, so
// a writer can find out before it changes the document.
func CheckLog(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return ioErr(err)
	}
	return ioErr(f.Close())
}

// AppendLog appends entries to the log at path in a single write, creating
// the file if needed. A partial last line left by a crash during an earlier
// append is cut off first, so the log stays one JSON object per line.
func AppendLog(path string, entries []Entry) error {
	data, err := MarshalEntries(entries)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return ioErr(err)
	}
	if err := repairTail(f); err != nil {
		_ = f.Close()
		return ioErr(err)
	}
	if _, err := f.Seek(0, io.SeekEnd); err != nil {
		_ = f.Close()
		return ioErr(err)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return ioErr(err)
	}
	return ioErr(f.Close())
}

// repairTail makes f end in a newline. A last line that is valid JSON (say,
// from a hand edit) only gets its newline; anything else after the last
// newline is a fragment from an interrupted append and is cut off.
func repairTail(f *os.File) error {
	cut, err := lastLineStart(f)
	if err != nil || cut < 0 {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		return err
	}
	tail := make([]byte, st.Size()-cut)
	if _, err := f.ReadAt(tail, cut); err != nil {
		return err
	}
	if json.Valid(tail) {
		_, err := f.WriteAt([]byte{'\n'}, st.Size())
		return err
	}
	return f.Truncate(cut)
}

// lastLineStart returns the offset just after the last newline of f, or -1
// when f is empty or already ends in a newline.
func lastLineStart(f *os.File) (int64, error) {
	st, err := f.Stat()
	if err != nil {
		return 0, err
	}
	size := st.Size()
	if size == 0 {
		return -1, nil
	}
	var last [1]byte
	if _, err := f.ReadAt(last[:], size-1); err != nil {
		return 0, err
	}
	if last[0] == '\n' {
		return -1, nil
	}
	const chunk = 4096
	buf := make([]byte, chunk)
	for end := size; end > 0; {
		start := max(end-chunk, 0)
		n, err := f.ReadAt(buf[:end-start], start)
		if err != nil && !errors.Is(err, io.EOF) {
			return 0, err
		}
		if i := bytes.LastIndexByte(buf[:n], '\n'); i >= 0 {
			return start + int64(i) + 1, nil
		}
		end = start
	}
	return 0, nil
}

// ReadLog reads every entry of the log at path. A missing log is not an
// error: the document then has no history. An incomplete last line (a
// crash during append) is ignored; any other bad line is a parse_error, and so
// is an entry with a field or a kind this build doesn't know: skipping what it
// means could undo the wrong step.
func ReadLog(path string) ([]Entry, error) {
	data, err := ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, ioErr(err)
	}
	data = bytes.TrimPrefix(data, []byte("\ufeff")) // an editor's byte order mark
	var out []Entry
	for n := 1; len(data) > 0; n++ {
		line, rest, complete := bytes.Cut(data, []byte{'\n'})
		data = rest
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		e, err := decodeEntry(line)
		if err != nil {
			if !json.Valid(line) {
				if !complete {
					break
				}
				return nil, invalid("%s line %d: %v", path, n, err)
			}
			return nil, invalid("%s line %d: %v", path, n, err).
				WithHint("this build of pixopher may be older than the log; the document still opens, but its history needs a newer build")
		}
		out = append(out, e)
	}
	return out, nil
}

// decodeEntry reads one line of a log.
func decodeEntry(line []byte) (Entry, error) {
	var e Entry
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&e); err != nil {
		return e, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return e, errors.New("more than one value on the line")
	}
	switch e.Kind {
	case "", KindUndo, KindRedo, KindCheckpoint:
		return e, nil
	}
	return e, fmt.Errorf("unknown kind %q", e.Kind)
}

func ioErr(err error) error {
	if err == nil {
		return nil
	}
	return &errs.Error{Code: errs.IO, Message: err.Error()}
}

// EncodeShift returns the log form of a step's shifted slots, or nil for
// none.
func EncodeShift(s doc.Shift) []int {
	if s.Empty() {
		return nil
	}
	return []int{s.Layers.From, s.Layers.To, s.Frames.From, s.Frames.To}
}

// DecodeShift parses EncodeShift output. Anything else is no shift.
func DecodeShift(v []int) doc.Shift {
	if len(v) != 4 {
		return doc.Shift{}
	}
	return doc.Shift{Layers: doc.Span{From: v[0], To: v[1]}, Frames: doc.Span{From: v[2], To: v[3]}}
}

// EncodeLinks returns the log form of link deltas, or nil for none.
func EncodeLinks(links []doc.LinkDelta) [][4]int {
	var out [][4]int
	for _, l := range links {
		out = append(out, [4]int{l.Layer, l.Frame, l.Before, l.After})
	}
	return out
}

// DecodeLinks parses EncodeLinks output.
func DecodeLinks(links [][4]int) []doc.LinkDelta {
	var out []doc.LinkDelta
	for _, l := range links {
		out = append(out, doc.LinkDelta{Layer: l[0], Frame: l[1], Before: l[2], After: l[3]})
	}
	return out
}
