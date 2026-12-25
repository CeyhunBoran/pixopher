package server

import (
	"cmp"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/script"
)

// replyTimeout is long, because a large batch takes as long as it takes in
// direct mode; it only ends the wait for a server that hangs.
const (
	greetTimeout = 5 * time.Second
	replyTimeout = 10 * time.Minute
)

// Client is the engine backend that forwards changes to the server of a
// document, when one runs, and otherwise works in direct mode.
type Client struct {
	Getenv func(string) string
	Build  string

	direct engine.Direct
}

var _ engine.Backend = (*Client)(nil)

// Load reads the file itself: a server writes every change through to it.
func (c *Client) Load(path string) (*doc.Doc, error) { return c.direct.Load(path) }

// History reads the file and its log itself, like Load.
func (c *Client) History(path string) (*doc.Doc, history.Chain, error) { return c.direct.History(path) }

// Apply forwards steps to the server of path, or applies them directly.
func (c *Client) Apply(path string, steps []engine.Step, opt engine.Options) (engine.Result, error) {
	req := request{Op: opApply, Steps: make([]step, len(steps))}
	for i, st := range steps {
		req.Steps[i] = step{Msg: st.Msg, Calls: make([]call, len(st.Calls))}
		for j, sc := range st.Calls {
			w := call{Line: sc.Line, LineNo: sc.LineNo, File: ops.Payload(sc)}
			if err := script.Failure(sc); err != nil {
				w.Failed = toWire(err)
			}
			req.Steps[i].Calls[j] = w
		}
	}
	res, served, err := c.forward(path, req, opt)
	if !served {
		return c.direct.Apply(path, steps, opt)
	}
	return res, err
}

// Create forwards a creating op to the server of path, or runs it directly.
func (c *Client) Create(path string, op ops.Call, opt engine.Options) (engine.Result, error) {
	req := request{Op: opCreate, Call: &call{Op: op.Op.Spec().Name, Line: op.Line, File: ops.Payload(op)}}
	res, served, err := c.forward(path, req, opt)
	if !served {
		return c.direct.Create(path, op, opt)
	}
	return res, err
}

// Undo forwards an undo or redo to the server of path, or runs it directly.
func (c *Client) Undo(path string, undo history.Request, opt engine.Options) (engine.Result, error) {
	res, served, err := c.forward(path, request{Op: opUndo, Undo: &undo}, opt)
	if !served {
		return c.direct.Undo(path, undo, opt)
	}
	return res, err
}

// Checkpoint forwards a checkpoint to the server of path, or runs it
// directly.
func (c *Client) Checkpoint(path, name string, opt engine.Options) (engine.Result, error) {
	res, served, err := c.forward(path, request{Op: opCheckpoint, Name: name}, opt)
	if !served {
		return c.direct.Checkpoint(path, name, opt)
	}
	return res, err
}

// Restore forwards a restore to the server of path, or runs it directly.
func (c *Client) Restore(path, to string, opt engine.Options) (engine.Result, error) {
	res, served, err := c.forward(path, request{Op: opRestore, To: to}, opt)
	if !served {
		return c.direct.Restore(path, to, opt)
	}
	return res, err
}

// Events asks the server of path where its event stream is, and returns
// that address with the run token. It returns "" and no error when no server
// answers for path, and server_unavailable when one does but can't say:
// another build of pxo, or a broken connection.
func (c *Client) Events(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", nil
	}
	conn, token, hello, err := dial(c.Getenv, key(abs))
	if err != nil {
		return "", nil
	}
	defer func() { _ = conn.Close() }()
	if hello.Protocol != protocol || hello.Build != c.Build {
		return "", otherBuild(path)
	}
	_ = conn.SetDeadline(time.Now().Add(greetTimeout))
	enc := json.NewEncoder(conn)
	enc.SetEscapeHTML(false)
	var resp response
	if err = enc.Encode(request{Op: opEvents, Token: token, Path: abs}); err == nil {
		err = json.NewDecoder(conn).Decode(&resp)
	}
	switch {
	case err != nil:
		return "", errs.New(errs.ServerUnavailable, "lost the server of %s: %v", path, err).
			WithHint("restart `pxo serve`")
	case resp.Error != nil:
		return "", renamer(abs, path).error(resp.Error.err())
	}
	return resp.Events, nil
}

// otherBuild is the error for a server that runs other op code.
func otherBuild(path string) error {
	return errs.New(errs.ServerUnavailable, "the server of %s is another version of pxo", path).
		WithHint("restart `pxo serve`")
}

// forward sends req to the server of path. served is false when there is
// none to reach, and nothing was sent. Once a server has answered, a failure
// is final: the change may already be written, so it is never run again.
func (c *Client) forward(path string, req request, opt engine.Options) (res engine.Result, served bool, err error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return res, false, nil
	}
	conn, token, hello, err := dial(c.Getenv, key(abs))
	if err != nil {
		return res, false, nil
	}
	defer func() { _ = conn.Close() }()
	if hello.Protocol != protocol || hello.Build != c.Build {
		return res, true, otherBuild(path)
	}
	now := time.Now
	if opt.Now != nil {
		now = opt.Now
	}
	req.Token, req.Path = token, abs
	req.Options = options{
		Author: opt.Author, ExpectRev: opt.ExpectRev, DryRun: opt.DryRun, Force: opt.Force,
		Message: opt.Message, ContinueOnError: opt.ContinueOnError, Now: now(), Pace: opt.Pace,
	}
	lost := func(err error) error {
		return errs.New(errs.ServerUnavailable, "lost the server of %s: %v", path, err).
			WithHint("the change may or may not be written: check `pxo log` before you run it again")
	}
	wait := replyTimeout
	for _, st := range req.Steps {
		wait += opt.Pace * time.Duration(len(st.Calls)) // the server may pace each call
	}
	_ = conn.SetDeadline(time.Now().Add(wait))
	enc := json.NewEncoder(conn)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(req); err != nil {
		return res, true, lost(err)
	}
	var resp response
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		return res, true, lost(err)
	}
	names := renamer(abs, path)
	if resp.Error != nil {
		return res, true, names.error(resp.Error.err())
	}
	res = resp.Result
	for i, w := range res.Warnings {
		res.Warnings[i] = names.text.Replace(w)
	}
	return res, true, nil
}

// dial connects to the server listening for the document named k and reads
// its greeting. It fails when there is none.
func dial(getenv func(string) string, k string) (net.Conn, string, greeting, error) {
	for _, dir := range runtimeDirs(getenv) {
		if !private(dir) {
			continue
		}
		network, address, token := "unix", filepath.Join(dir, k+sockExt), ""
		if _, err := os.Lstat(address); err != nil {
			data, err := os.ReadFile(filepath.Join(dir, k+portExt))
			var p port
			if err != nil || json.Unmarshal(data, &p) != nil {
				continue
			}
			network, address, token = cmp.Or(p.Network, "tcp"), p.Address, p.Token
		}
		conn, err := net.DialTimeout(network, address, greetTimeout)
		if err != nil {
			continue // a dead server's leftovers
		}
		var hello greeting
		_ = conn.SetDeadline(time.Now().Add(greetTimeout))
		if json.NewDecoder(conn).Decode(&hello) != nil || hello.Server != program {
			_ = conn.Close() // the port now belongs to something else
			continue
		}
		return conn, token, hello, nil
	}
	return nil, "", greeting{}, errors.New("no server")
}

// renames turns the absolute paths a server names back into the ones the
// command was given, so messages read as in direct mode.
type renames struct{ text *strings.Replacer }

func renamer(abs, name string) renames {
	pairs := []string{abs, name}
	if dir := filepath.Dir(abs); len(dir) > len(filepath.VolumeName(dir))+1 {
		pairs = append(pairs, dir, filepath.Dir(name))
	}
	return renames{strings.NewReplacer(pairs...)}
}

func (r renames) error(err error) error {
	e, ok := errors.AsType[*errs.Error](err)
	if !ok {
		return err
	}
	e.Message, e.Hint = r.text.Replace(e.Message), r.text.Replace(e.Hint)
	return e
}
