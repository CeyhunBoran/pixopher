package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/script"
)

// ioTimeout bounds reading a request and writing an answer, so a stuck
// client can't keep the server from stopping.
const ioTimeout = 30 * time.Second

// Config is what a server serves.
type Config struct {
	Files    []string // the documents, as given; they must exist
	Getenv   func(string) string
	Build    string // only clients of the same build are answered
	Registry *ops.Registry

	tcp bool // tests: listen as where Unix sockets are unavailable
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

	mu      sync.Mutex
	reading map[net.Conn]bool // connections whose request has not arrived
	closing bool
}

// served is one document: its lock, its listener and its parsed copy.
type served struct {
	Address
	path, key string // absolute path, and its name in the runtime directory
	token     string // TCP only
	endpoint  string // the socket or port file to remove
	release   func()
	listener  net.Listener

	mu      sync.Mutex // one transaction at a time
	cache   engine.Cache
	backend engine.Direct
}

// Listen takes the lock of every file and starts answering for it.
func Listen(cfg Config) (*Server, error) {
	s := &Server{cfg: cfg}
	for _, file := range cfg.Files {
		if err := s.add(file); err != nil {
			_ = s.Close()
			return nil, err
		}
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

// Close stops listening, drops the clients that have not sent a request,
// waits for the transactions under way and releases the locks.
func (s *Server) Close() error {
	var errList []error
	for _, d := range s.docs {
		errList = append(errList, d.listener.Close())
	}
	s.mu.Lock()
	s.closing = true
	for c := range s.reading {
		_ = c.SetReadDeadline(time.Now())
	}
	s.mu.Unlock()
	s.wg.Wait()
	for _, d := range s.docs {
		// Closing a Unix listener already removes its socket.
		if err := os.Remove(d.endpoint); err != nil && !errors.Is(err, os.ErrNotExist) {
			errList = append(errList, err)
		}
		d.release()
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
	release, err := engine.Lock(path, engine.DefaultLockTimeout)
	if err != nil {
		return renamer(path, file).error(err)
	}
	d := &served{File: file, path: path, key: k, release: release}
	if err := s.listen(d); err != nil {
		release()
		return err
	}
	d.backend = engine.Direct{Held: true, Cache: &d.cache}
	d.cache.Warm(path)
	s.docs = append(s.docs, d)
	s.wg.Add(1)
	go s.accept(d)
	return nil
}

// listen opens d's Unix socket, or where that is unavailable a TCP port on
// the loopback address with a token (D75). Its lock is held and nothing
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
	data, err := json.Marshal(port{Address: d.Address.Address, Token: d.token})
	if err == nil {
		// Written whole and then renamed, so a client never reads half.
		if err = os.WriteFile(portFile+".tmp", data, 0o600); err == nil {
			err = os.Rename(portFile+".tmp", portFile)
		}
	}
	if err != nil {
		_ = l.Close()
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	return nil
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
	d.mu.Lock()
	defer d.mu.Unlock()
	res, err := s.execute(d, req)
	resp := response{Result: res}
	if err != nil {
		resp.Error = toWire(err)
	}
	_ = conn.SetDeadline(time.Now().Add(ioTimeout))
	_ = enc.Encode(resp)
	_ = conn.Close()
	// Parse for the next transaction while the client is thinking.
	d.cache.Warm(d.path)
}

// read reads the request of conn, unless the server closes first.
func (s *Server) read(conn net.Conn) (req request, ok bool) {
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		return req, false
	}
	if s.reading == nil {
		s.reading = map[net.Conn]bool{}
	}
	s.reading[conn] = true
	s.mu.Unlock()
	err := json.NewDecoder(conn).Decode(&req)
	s.mu.Lock()
	delete(s.reading, conn)
	s.mu.Unlock()
	return req, err == nil
}

// execute runs a request on d through the engine.
func (s *Server) execute(d *served, req request) (engine.Result, error) {
	var none engine.Result
	if subtle.ConstantTimeCompare([]byte(req.Token), []byte(d.token)) != 1 {
		return none, errs.New(errs.ServerUnavailable, "the server refused the token").
			WithHint("restart `pxo serve`")
	}
	if key(req.Path) != d.key {
		return none, errs.New(errs.ServerUnavailable, "the server does not serve this file").
			WithHint("restart `pxo serve`")
	}
	o := req.Options
	opt := engine.Options{
		Author: o.Author, ExpectRev: o.ExpectRev, DryRun: o.DryRun, Force: o.Force,
		Message: o.Message, ContinueOnError: o.ContinueOnError,
		Now: func() time.Time { return o.Now },
	}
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
			return ops.Call{Op: m, Args: args, Line: c.Line}, nil
		}
	}
	return ops.Call{}, errs.New(errs.ServerUnavailable, "the server does not know the op %q", c.Op)
}
