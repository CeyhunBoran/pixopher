package server

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/history"
)

// The protocol is one connection per transaction, one line of JSON each
// way: the server greets, the client sends a request, the server answers
// and closes. It is private to pixopher and not a public API.
const (
	protocol = 5 // 3: checkpoint and restore; 4: events; 5: file contents
	program  = "pixopher"
)

// The operations of a request, one per writing method of engine.Backend,
// and events, which asks where the document's event stream is. Reads are not
// forwarded: the file is always current.
const (
	opApply      = "apply"
	opCreate     = "create"
	opUndo       = "undo"
	opCheckpoint = "checkpoint"
	opRestore    = "restore"
	opEvents     = "events"
)

// greeting is what the server says first, so the client knows who answers
// before it sends anything.
type greeting struct {
	Server   string `json:"server"`
	Protocol int    `json:"protocol"`
	Build    string `json:"build"`
}

type request struct {
	Token   string           `json:"token,omitempty"` // TCP only
	Op      string           `json:"op"`
	Path    string           `json:"path"` // absolute
	Options options          `json:"options"`
	Steps   []step           `json:"steps,omitempty"` // apply
	Call    *call            `json:"call,omitempty"`  // create
	Undo    *history.Request `json:"undo,omitempty"`
	Name    string           `json:"name,omitempty"` // checkpoint
	To      string           `json:"to,omitempty"`   // restore: a rev or a checkpoint name

	received time.Time // when it came in; not sent
}

// options is engine.Options without what stays in the client's process.
type options struct {
	Author          string    `json:"author,omitempty"`
	ExpectRev       *int      `json:"expect_rev,omitempty"`
	DryRun          bool      `json:"dry_run,omitempty"`
	Force           bool      `json:"force,omitempty"`
	Message         string    `json:"message,omitempty"`
	ContinueOnError bool      `json:"continue_on_error,omitempty"`
	Now             time.Time `json:"now"` // the client's clock, for log timestamps

	// Pace is run --pace: how long the server waits after each call while a
	// viewer is subscribed to the document's events.
	Pace time.Duration `json:"pace,omitempty"`
}

type step struct {
	Msg   string `json:"msg,omitempty"`
	Calls []call `json:"calls"`
}

// call is one op call as its canonical line, which the server parses again,
// and the content of the file it names (ops.Payload).
type call struct {
	Op     string     `json:"op,omitempty"` // create: the op's name
	Line   string     `json:"line"`
	LineNo int        `json:"line_no,omitempty"`
	File   []byte     `json:"file,omitempty"`
	Failed *wireError `json:"failed,omitempty"` // a script line that could not be read
}

type response struct {
	Result engine.Result `json:"result"`
	Error  *wireError    `json:"error,omitempty"`
	// Events answers events: the address of the document's event stream,
	// with the run token and the name it is served under.
	Events string `json:"events,omitempty"`
}

// wireError is an errs.Error whose details stay raw JSON, so they print with
// the same field order as in direct mode.
type wireError struct {
	Code    errs.Code       `json:"code"`
	Message string          `json:"message"`
	Hint    string          `json:"hint,omitempty"`
	Arg     string          `json:"arg,omitempty"`
	Line    int             `json:"line,omitempty"`
	Cause   errs.Code       `json:"cause,omitempty"`
	Details json.RawMessage `json:"details,omitempty"`
}

// toWire encodes err; an error without a code is an io error, as the CLI
// reports it.
func toWire(err error) *wireError {
	e, ok := errors.AsType[*errs.Error](err)
	if !ok {
		return &wireError{Code: errs.IO, Message: err.Error()}
	}
	w := &wireError{Code: e.Code, Message: e.Message, Hint: e.Hint, Arg: e.Arg, Line: e.Line, Cause: e.Cause}
	if e.Details != nil {
		data, err := json.Marshal(e.Details)
		if err != nil {
			return &wireError{Code: errs.IO, Message: err.Error()}
		}
		w.Details = data
	}
	return w
}

func (w *wireError) err() *errs.Error {
	e := &errs.Error{Code: w.Code, Message: w.Message, Hint: w.Hint, Arg: w.Arg, Line: w.Line, Cause: w.Cause}
	if len(w.Details) > 0 {
		e.Details = w.Details
	}
	return e
}
