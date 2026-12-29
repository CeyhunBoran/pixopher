package server

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
	"github.com/CeyhunBoran/pixopher/internal/script"
)

// ioTimeout bounds reading a request and writing an answer, so a stuck
// client can't keep the server from stopping.
const ioTimeout = 30 * time.Second

// closeTimeout bounds waiting for a client to close its end once it has its
// answer.
const closeTimeout = 5 * time.Second

// drainTimeout bounds waiting for viewers to take the last events when the
// server stops. One that has stalled is cut off.
const drainTimeout = time.Second

// Config is what a server serves.
type Config struct {
	Files    []string // the documents, as given; they must exist
	Getenv   func(string) string
	Build    string // only clients of the same build are answered
	Registry *ops.Registry

	// Port is the port of the web viewer and the event stream on 127.0.0.1;
	// 0 picks a free one. With FreeIfBusy, a port that can't be listened on
	// is replaced by a free one, as for the default of 7777.
	Port       int
	FreeIfBusy bool
	// ReadOnly turns off the viewer's undo and redo.
	ReadOnly bool
	// Warn, when set, gets a line for the person running the server, such
	// as when a paced run reaches the cap on its waits. Calls may come from
	// several documents at once.
	Warn func(string)

	tcp     bool          // tests: listen as where Unix sockets are unavailable
	paceCap time.Duration // tests: the waits of one run add up to this; maxPacing when zero
}

// maxPacing is how long the waits of one paced run add up to at most. A
// run holds its document's turn while it waits, so this also bounds how
// long a paced run keeps other commands waiting.
const maxPacing = 2 * time.Minute

// fmtWait writes d as "2 minutes" when it is whole minutes, and as Go
// writes it otherwise.
func fmtWait(d time.Duration) string {
	if d%time.Minute == 0 && d >= time.Minute {
		if d == time.Minute {
			return "1 minute"
		}
		return fmt.Sprintf("%d minutes", d/time.Minute)
	}
	return d.String()
}

// paceWait is how long to wait after a call, when a run waits pace after
// each one and has waited spent so far, within limit.
func paceWait(pace, spent, limit time.Duration) time.Duration {
	return max(min(pace, limit-spent), 0)
}

// Address is where one served document listens.
type Address struct {
	File    string `json:"file"`
	Network string `json:"network"` // unix or tcp
	Address string `json:"address"`
}

// Server serves documents until Close.
type Server struct {
	cfg  Config
	docs []*served
	wg   sync.WaitGroup

	events hub
	http   *http.Server  // the web viewer and the event stream
	base   string        // its address
	token  string        // the viewer's, for the routes
	done   chan struct{} // closed by Close, to end the waits of paced runs

	watcher *fsnotify.Watcher    // for edits from outside, of all documents; nil before the first
	watched map[string][]*served // who is told about a file; not written once watch runs

	mu      sync.Mutex
	reading map[net.Conn]bool // connections the server waits on: for the request, or for the client to close
	closing bool
}

// served is one document: its lock, its listener and its parsed copy.
type served struct {
	Address
	path, key string // absolute path, and its name in the runtime directory
	token     string // TCP only
	endpoint  string // the socket or port file to remove
	pointer   string // a port file for clients without XDG_RUNTIME_DIR; "" for none
	lock      *engine.DocLock
	listener  net.Listener
	changed   chan struct{} // the file may have been edited from outside

	mu      sync.Mutex // one transaction at a time
	cache   engine.Cache
	backend engine.Direct
	seen    []byte // the file as viewers were last told about it

	rev int // of seen; guarded by Server.events.mu, which no transaction holds
}

// Listen takes the lock of every file and starts answering for it, and
// streams their events.
func Listen(cfg Config) (*Server, error) {
	s := &Server{cfg: cfg, done: make(chan struct{})}
	for _, file := range cfg.Files {
		if err := s.add(file); err != nil {
			_ = s.Close()
			return nil, err
		}
	}
	if err := s.listenHTTP(); err != nil {
		_ = s.Close()
		return nil, err
	}
	if s.watcher != nil {
		docs := s.docs // Close drops s.docs
		s.wg.Go(func() { s.watch(docs) })
	}
	// Answer only now: an events request needs the HTTP address and token.
	for _, d := range s.docs {
		s.wg.Add(1)
		go s.accept(d)
	}
	return s, nil
}

// Addresses lists where the documents listen, in the order they were given.
func (s *Server) Addresses() []Address {
	var out []Address
	for _, d := range s.docs {
		out = append(out, d.Address)
	}
	return out
}

// Close stops listening, drops the event subscribers and the clients that
// have not sent a request, waits for the transactions under way and releases
// the locks. A paced run finishes without waiting.
func (s *Server) Close() error {
	var errList []error
	for _, d := range s.docs {
		errList = append(errList, d.listener.Close())
	}
	if s.watcher != nil {
		errList = append(errList, s.watcher.Close())
	}
	s.mu.Lock()
	if !s.closing {
		close(s.done)
	}
	s.closing = true
	for c := range s.reading {
		_ = c.SetReadDeadline(time.Now())
	}
	s.mu.Unlock()
	s.wg.Wait()
	// Only now, so that viewers hear of what the last commands wrote. The
	// streams end once they have sent what is queued.
	s.events.close()
	if s.http != nil {
		ctx, cancel := context.WithTimeout(context.Background(), drainTimeout)
		if s.http.Shutdown(ctx) != nil {
			errList = append(errList, s.http.Close())
		}
		cancel()
	}
	for _, d := range s.docs {
		// Closing a Unix listener already removes its socket.
		if err := os.Remove(d.endpoint); err != nil && !errors.Is(err, os.ErrNotExist) {
			errList = append(errList, err)
		}
		if d.pointer != "" {
			_ = os.Remove(d.pointer)
		}
		d.lock.Release() // last: the next server puts its files at the same paths
	}
	s.docs = nil
	if err := errors.Join(errList...); err != nil {
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	return nil
}

func (s *Server) add(file string) error {
	path, err := filepath.Abs(file)
	if err != nil {
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	// Loaded by the name given, so a missing or broken file is reported as
	// in any other command.
	if _, err := (engine.Direct{}).Load(file); err != nil {
		return err
	}
	k := key(path)
	for _, d := range s.docs {
		if d.key == k {
			return nil // the same file, given twice
		}
	}
	if c, _, _, err := dial(s.cfg.Getenv, k); err == nil {
		_ = c.Close()
		return errs.New(errs.Locked, "%s is already served", file).
			WithHint("stop the other `pxo serve` first").WithArg("files")
	}
	lock, err := engine.Lock(path, engine.DefaultLockTimeout)
	if err != nil {
		return renamer(path, file).error(err)
	}
	d := &served{File: file, path: path, key: k, lock: lock}
	if err := s.listen(d); err != nil {
		lock.Release()
		return err
	}
	s.pointTo(d)
	d.backend = engine.Direct{Held: true, Cache: &d.cache}
	if err := s.follow(d); err != nil {
		_ = d.listener.Close()
		_ = os.Remove(d.endpoint)
		if d.pointer != "" {
			_ = os.Remove(d.pointer)
		}
		lock.Release()
		return err
	}
	d.cache.Warm(path)
	s.docs = append(s.docs, d)
	return nil
}

// listen opens d's Unix socket, or where that is unavailable a TCP port on
// the loopback address with a token. Its lock is held and nothing
// answers for it, so a socket or port file there is a dead server's.
func (s *Server) listen(d *served) error {
	var dir string
	var err error
	for _, c := range runtimeDirs(s.cfg.Getenv) {
		if err = os.MkdirAll(c, 0o700); err == nil && private(c) {
			dir = c
			break
		}
	}
	if dir == "" {
		return errs.New(errs.IO, "no private directory for the server socket").
			WithHint("check XDG_RUNTIME_DIR and the temp directory: the %s directory there must be yours alone", program)
	}
	sock, portFile := filepath.Join(dir, d.key+sockExt), filepath.Join(dir, d.key+portExt)
	_ = os.Remove(sock)
	_ = os.Remove(portFile)
	if !s.cfg.tcp {
		if l, err := net.Listen("unix", sock); err == nil {
			_ = os.Chmod(sock, 0o600)
			d.listener, d.endpoint = l, sock
			d.Network, d.Address.Address = "unix", sock
			return nil
		}
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	d.listener, d.endpoint, d.token = l, portFile, rand.Text()
	d.Network, d.Address.Address = "tcp", l.Addr().String()
	err = writePort(portFile, port{Address: d.Address.Address, Token: d.token})
	if err != nil {
		_ = l.Close()
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	return nil
}

// writePort writes a port file whole and then renames it, so that a client never
// reads half.
func writePort(file string, p port) error {
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if err := os.WriteFile(file+".tmp", data, 0o600); err != nil {
		return err
	}
	return os.Rename(file+".tmp", file)
}

// pointTo leaves a port file that names d's address in the last of the runtime
// directories, the one that every client looks in. A client that was started
// without XDG_RUNTIME_DIR, by cron or in a container's shell, would else see
// only a locked document. It is no link to the socket, because Windows can't
// connect through one. Serving works without it.
func (s *Server) pointTo(d *served) {
	dirs := runtimeDirs(s.cfg.Getenv)
	last := dirs[len(dirs)-1]
	if filepath.Dir(d.endpoint) == last || os.MkdirAll(last, 0o700) != nil || !private(last) {
		return
	}
	_ = os.Remove(filepath.Join(last, d.key+sockExt)) // a dead server's
	file := filepath.Join(last, d.key+portExt)
	if writePort(file, port{Network: d.Network, Address: d.Address.Address, Token: d.token}) == nil {
		d.pointer = file
	}
}

func (s *Server) accept(d *served) {
	defer s.wg.Done()
	for {
		conn, err := d.listener.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			time.Sleep(10 * time.Millisecond) // out of descriptors: try again
			continue
		}
		s.wg.Add(1)
		go s.handle(d, conn)
	}
}

func (s *Server) handle(d *served, conn net.Conn) {
	defer s.wg.Done()
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(ioTimeout))
	enc := json.NewEncoder(conn)
	enc.SetEscapeHTML(false)
	if enc.Encode(greeting{program, protocol, s.cfg.Build}) != nil {
		return
	}
	req, ok := s.read(conn)
	if !ok {
		return // a client that only looked whether someone answers
	}
	if req.Op == opEvents {
		// Not behind d.mu: a paced run holds it for as long as it runs, and
		// a viewer that starts meanwhile must not wait for the end.
		var resp response
		if err := s.check(d, req); err != nil {
			resp.Error = toWire(err)
		} else {
			resp.Events = s.eventsOf(d)
		}
		_ = conn.SetDeadline(time.Now().Add(ioTimeout))
		_ = enc.Encode(resp)
		s.awaitClose(conn)
		return
	}
	res, err := s.transact(d, req)
	resp := response{Result: res}
	if err != nil {
		resp.Error = toWire(err)
	}
	// The next transaction can start: a client that is slow to read its
	// answer, or never does, holds nobody up.
	_ = conn.SetDeadline(time.Now().Add(ioTimeout))
	_ = enc.Encode(resp)
	// Parse for the next transaction while the client is thinking.
	d.cache.Warm(d.path)
	s.awaitClose(conn)
}

// transact runs one request at a time on d.
func (s *Server) transact(d *served, req request) (engine.Result, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.lock.Renew(engine.DefaultLockTimeout); err != nil {
		return engine.Result{}, err
	}
	return s.publish(d, req)
}

// read reads the request of conn, unless the server closes first.
func (s *Server) read(conn net.Conn) (req request, ok bool) {
	var err error
	if !s.waitOn(conn, func() { err = json.NewDecoder(conn).Decode(&req) }) {
		return req, false
	}
	req.received = time.Now()
	return req, err == nil
}

// awaitClose reads conn until the client closes its end, which it does once
// it has read the answer. Only then may the server close: on Windows,
// closing a socket that still holds unread bytes (the newline after the
// request) resets the connection, and the reset can throw the answer away
// before the client reads it.
func (s *Server) awaitClose(conn net.Conn) {
	_ = conn.SetReadDeadline(time.Now().Add(closeTimeout))
	s.waitOn(conn, func() { _, _ = io.Copy(io.Discard, conn) })
}

// waitOn runs wait, which blocks reading conn, so that Close can cut it
// short by closing conn. It runs nothing once the server is closing.
func (s *Server) waitOn(conn net.Conn, wait func()) bool {
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		return false
	}
	if s.reading == nil {
		s.reading = map[net.Conn]bool{}
	}
	s.reading[conn] = true
	s.mu.Unlock()
	wait()
	s.mu.Lock()
	delete(s.reading, conn)
	s.mu.Unlock()
	return true
}

// publish runs a request on d and tells the subscribers what it does: each
// call as it applies, then the history entries written. When calls were
// shown and nothing was written, viewers are told to read the file again.
func (s *Server) publish(d *served, req request) (engine.Result, error) {
	s.reread(d) // an edit from outside that the watcher has not reported yet
	var opt engine.Options
	streamed, committed := false, false
	opt.OnCommit = func(c engine.Commit) {
		committed, d.seen = true, c.Data
		s.events.commit(d, c)
	}
	// A dry run writes nothing, so it shows nothing. Without a viewer there
	// is nothing to show or to wait for. Once the waits reach the cap, the
	// rest of the run goes at full speed and its calls are still shown.
	if !req.Options.DryRun && s.events.watched(d) {
		limit := cmp.Or(s.cfg.paceCap, maxPacing)
		var spent time.Duration
		opt.OnOp = func(e engine.OpEvent) {
			if !s.events.watched(d) {
				return
			}
			streamed = true
			s.events.op(d, e)
			wait := paceWait(req.Options.Pace, spent, limit)
			if wait == 0 {
				return
			}
			spent += wait
			if spent == limit && s.cfg.Warn != nil {
				s.cfg.Warn(fmt.Sprintf("a paced run of %s reached %s of waits, so the rest of it goes at full speed", d.File, fmtWait(limit)))
			}
			select {
			case <-time.After(wait):
			case <-s.done:
			}
		}
	}
	res, err := s.execute(d, req, opt)
	if streamed && !committed {
		s.events.reload(d)
	}
	return res, err
}

// check refuses a request with the wrong port-file token (TCP only) or for
// another document.
func (s *Server) check(d *served, req request) error {
	if subtle.ConstantTimeCompare([]byte(req.Token), []byte(d.token)) != 1 {
		return errs.New(errs.ServerUnavailable, "the server refused the token").
			WithHint("restart `pxo serve`")
	}
	if key(req.Path) != d.key {
		return errs.New(errs.ServerUnavailable, "the server does not serve this file").
			WithHint("restart `pxo serve`")
	}
	return nil
}

// execute runs a request on d through the engine. opt carries the hooks.
func (s *Server) execute(d *served, req request, opt engine.Options) (engine.Result, error) {
	var none engine.Result
	if err := s.check(d, req); err != nil {
		return none, err
	}
	o := req.Options
	opt.Author, opt.ExpectRev, opt.DryRun, opt.Force = o.Author, o.ExpectRev, o.DryRun, o.Force
	opt.Message, opt.ContinueOnError = o.Message, o.ContinueOnError
	// The client's clock, moved on by what the request has waited and run since:
	// a paced run is stamped with when it was written, not with when it started.
	opt.Now = func() time.Time { return o.Now.Add(time.Since(req.received)) }
	switch {
	case req.Op == opApply:
		steps := make([]engine.Step, len(req.Steps))
		for i, st := range req.Steps {
			steps[i].Msg = st.Msg
			for _, c := range st.Calls {
				parsed, err := s.parse(c)
				if err != nil {
					return none, err
				}
				steps[i].Calls = append(steps[i].Calls, parsed)
			}
		}
		return d.backend.Apply(req.Path, steps, opt)
	case req.Op == opCreate && req.Call != nil:
		c, err := s.parseCreate(*req.Call)
		if err != nil {
			return none, err
		}
		return d.backend.Create(req.Path, c, opt)
	case req.Op == opUndo && req.Undo != nil:
		return d.backend.Undo(req.Path, *req.Undo, opt)
	case req.Op == opCheckpoint:
		return d.backend.Checkpoint(req.Path, req.Name, opt)
	case req.Op == opRestore:
		return d.backend.Restore(req.Path, req.To, opt)
	}
	return none, errs.New(errs.ServerUnavailable, "the server does not know the request %q", req.Op)
}

func (s *Server) parse(c call) (ops.Call, error) {
	var parsed ops.Call
	if c.Failed != nil {
		parsed = script.Failed(c.Line, c.Failed.err())
	} else {
		var err error
		if parsed, err = script.ParseCall(c.Line, s.cfg.Registry); err != nil {
			return ops.Call{}, err
		}
	}
	// The client's line is what goes in the log.
	parsed.Line, parsed.LineNo = c.Line, c.LineNo
	ops.SetPayload(parsed, c.File)
	return parsed, nil
}

// parseCreate reads the call of a creating op, which no script can hold.
func (s *Server) parseCreate(c call) (ops.Call, error) {
	op, ok := s.cfg.Registry.Lookup(c.Op)
	if m, isCreator := op.(ops.Creator); ok && isCreator {
		tokens, err := script.Tokens(c.Line)
		words := len(strings.Fields(c.Op))
		if err == nil && len(tokens) >= words {
			args, err := ops.Parse(op.Spec().Args, tokens[words:])
			if err != nil {
				return ops.Call{}, err
			}
			parsed := ops.Call{Op: m, Args: args, Line: c.Line}
			ops.SetPayload(parsed, c.File)
			return parsed, nil
		}
	}
	return ops.Call{}, errs.New(errs.ServerUnavailable, "the server does not know the op %q", c.Op)
}

// follow reads d as viewers first see it and watches for edits from outside,
// which the lock doesn't stop: an editor, or git. Its lock is held.
func (s *Server) follow(d *served) error {
	data, err := pxofile.ReadFile(d.path)
	if err != nil {
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	parsed, err := pxofile.Parse(data)
	if err != nil {
		return err
	}
	d.seen, d.rev = data, parsed.Rev

	if s.watcher == nil {
		if s.watcher, err = fsnotify.NewWatcher(); err != nil {
			s.watcher = nil
			return engine.WatchErr(d.File, err)
		}
		s.watched = map[string][]*served{}
	}
	// A symlinked document can change under either of its two names.
	names := []string{watchName(d.path)}
	if target, err := filepath.EvalSymlinks(d.path); err == nil && target != names[0] {
		names = append(names, target)
	}
	for _, name := range names {
		if err := s.watcher.Add(filepath.Dir(name)); err != nil {
			return engine.WatchErr(d.File, err)
		}
	}
	for _, name := range names {
		s.watched[name] = append(s.watched[name], d)
	}
	d.changed = make(chan struct{}, 1)
	s.wg.Go(func() {
		for {
			select {
			case <-s.done:
				return
			case <-d.changed:
			}
			d.mu.Lock()
			s.reread(d)
			d.mu.Unlock()
		}
	})
	return nil
}

// watchName is path with the links of its directory followed. The system gives
// one directory one name in its events, whichever ones it is watched by, so two
// documents that reach it by different names must agree on it.
func watchName(path string) string {
	if dir, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
		return filepath.Join(dir, filepath.Base(path))
	}
	return path
}

// watch passes the events of the watcher on until it closes. All documents
// share one, because a user can have only so many (128 on many Linux systems).
// It never waits for a document: a paced run holds one for minutes, and the
// others must hear of their edits meanwhile.
func (s *Server) watch(docs []*served) {
	tell := func(d *served) {
		select {
		case d.changed <- struct{}{}:
		default: // it has yet to look, and will see this change too
		}
	}
	for {
		select {
		case ev, ok := <-s.watcher.Events:
			if !ok {
				return
			}
			if ev.Op == fsnotify.Chmod {
				continue
			}
			for _, d := range s.watched[filepath.Clean(ev.Name)] {
				tell(d)
			}
		case _, ok := <-s.watcher.Errors:
			if !ok {
				return
			}
			// Events may have been lost: look at every file.
			for _, d := range docs {
				tell(d)
			}
		}
	}
}

// reread tells the subscribers to reload when the file of d no longer holds
// what they were told about. A file that can't be read, such as one an editor
// has half written, is looked at again on the next change. d.mu is held.
func (s *Server) reread(d *served) {
	data, err := pxofile.ReadFile(d.path)
	if err != nil || bytes.Equal(data, d.seen) {
		return
	}
	parsed, err := pxofile.Parse(data)
	if err != nil {
		return
	}
	d.seen = data
	s.events.edited(d, parsed.Rev)
}
