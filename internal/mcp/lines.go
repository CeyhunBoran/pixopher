package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// lines is the client's side of the SDK's transport, one message on a line. The
// SDK ends the session at the first line that is not a message, and drops
// the calls still running when the input ends. So lines answers a bad line
// itself, with a JSON-RPC error, and reports the end of the input only once
// every call has its answer.
type lines struct {
	in   *bufio.Reader
	rest []byte // of the line being read

	mu      sync.Mutex // guards out, and what follows
	out     io.Writer
	waiting map[jsonrpc.ID]bool // calls without an answer
	idle    *sync.Cond          // signaled when an answer leaves waiting, or on closing
	closed  bool
}

func newLines(in io.Reader, out io.Writer) *lines {
	l := &lines{in: bufio.NewReader(in), out: out, waiting: map[jsonrpc.ID]bool{}}
	l.idle = sync.NewCond(&l.mu)
	return l
}

func (l *lines) Read(p []byte) (int, error) {
	for len(l.rest) == 0 {
		line, err := l.line()
		if len(line) > 0 && l.accept(line) {
			line = append(line, '\n')
			l.rest = line
			break // a read error comes again
		}
		if err != nil {
			l.mu.Lock()
			for len(l.waiting) > 0 && !l.closed {
				l.idle.Wait()
			}
			l.mu.Unlock()
			return 0, err
		}
	}
	n := copy(p, l.rest)
	l.rest = l.rest[n:]
	return n, nil
}

var errLongLine = errors.New("the line is too long")

// line reads a line without the spaces around it. One that is too long is read
// to its end and answered.
func (l *lines) line() ([]byte, error) {
	var line []byte
	long := false
	for {
		part, err := l.in.ReadSlice('\n')
		if long = long || len(line)+len(part) > sdk.DefaultMaxLineLength; long {
			line = nil
		} else {
			line = append(line, part...)
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if long {
			l.refuse(jsonrpc.CodeInvalidRequest, errLongLine, nil)
		}
		return bytes.TrimSpace(line), err
	}
}

// accept reports whether line is a message, and answers it when it is not.
func (l *lines) accept(line []byte) bool {
	if !json.Valid(line) {
		l.refuse(jsonrpc.CodeParseError, errors.New("the line is not JSON"), nil)
		return false
	}
	if line[0] == '[' {
		l.refuse(jsonrpc.CodeInvalidRequest, errors.New("batches are not supported: send one message on a line"), nil)
		return false
	}
	msg, err := jsonrpc.DecodeMessage(line)
	if err != nil {
		l.refuse(jsonrpc.CodeInvalidRequest, err, line)
		return false
	}
	req, ok := msg.(*jsonrpc.Request)
	if !ok {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case req.IsCall():
		l.waiting[req.ID] = true
	case req.Method == "notifications/cancelled": // it may never be answered
		var p struct {
			ID any `json:"requestId"`
		}
		if json.Unmarshal(req.Params, &p) == nil {
			if id, err := jsonrpc.MakeID(p.ID); err == nil {
				delete(l.waiting, id)
			}
		}
	}
	return true
}

// refuse answers a line that is not a message, with its id if it has a usable
// one.
func (l *lines) refuse(code int, why error, line []byte) {
	var m struct {
		ID json.RawMessage `json:"id"`
	}
	_ = json.Unmarshal(line, &m)
	if len(m.ID) == 0 || m.ID[0] != '"' && m.ID[0] != '-' && (m.ID[0] < '0' || m.ID[0] > '9') {
		m.ID = json.RawMessage("null")
	}
	type wireError struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	data, err := json.Marshal(struct {
		Version string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Error   wireError       `json:"error"`
	}{"2.0", m.ID, wireError{code, why.Error()}})
	if err != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, _ = l.out.Write(append(data, '\n')) // the SDK's next write fails too
}

// Write passes on what the SDK sends, a whole message at a time.
func (l *lines) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	n, err := l.out.Write(p)
	if msg, bad := jsonrpc.DecodeMessage(bytes.TrimSpace(p)); bad == nil {
		if resp, ok := msg.(*jsonrpc.Response); ok {
			delete(l.waiting, resp.ID)
		}
	}
	if err != nil {
		l.closed = true // nobody reads the answers
	}
	l.idle.Broadcast()
	return n, err
}

// Close is called by the SDK when the session ends.
func (l *lines) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closed = true
	l.idle.Broadcast()
	return nil
}
