package server

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
	"github.com/CeyhunBoran/pixopher/internal/script"
)

// shortDir is a temp directory short enough for Unix socket paths, which
// t.TempDir is not on macOS.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "px")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

type fixture struct {
	t       *testing.T
	runtime string // XDG_RUNTIME_DIR
	path    string // the document
}

// newFixture makes an 8x8 document and keeps every runtime file in temp
// directories.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, runtime: shortDir(t), path: filepath.Join(t.TempDir(), "a.pxo")}
	tmp := shortDir(t)
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TMP", tmp)
	op, _ := ops.Default.Lookup("new")
	args, err := ops.Parse(op.Spec().Args, []string{f.path, "--size", "8x8"})
	if err != nil {
		t.Fatal(err)
	}
	call := ops.Call{Op: op.(ops.Mutator), Args: args, Line: ops.Format(op.Spec(), args)}
	if _, err := (engine.Direct{}).Create(f.path, call, engine.Options{}); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) getenv(k string) string {
	if k == "XDG_RUNTIME_DIR" {
		return f.runtime
	}
	return ""
}

func (f *fixture) config() Config {
	return Config{Files: []string{f.path}, Getenv: f.getenv, Build: "test", Registry: ops.Default}
}

func (f *fixture) serve(cfg Config) *Server {
	f.t.Helper()
	s, err := Listen(cfg)
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() {
		if err := s.Close(); err != nil {
			f.t.Error(err)
		}
	})
	return s
}

func (f *fixture) client() *Client { return &Client{Getenv: f.getenv, Build: "test"} }

// apply runs one script line through b.
func (f *fixture) apply(b engine.Backend, line string, opt engine.Options) (engine.Result, error) {
	f.t.Helper()
	c, err := script.ParseCall(line, ops.Default)
	if err != nil {
		f.t.Fatal(err)
	}
	return b.Apply(f.path, []engine.Step{{Calls: []ops.Call{c}}}, opt)
}

func (f *fixture) mustApply(b engine.Backend, line string) engine.Result {
	f.t.Helper()
	res, err := f.apply(b, line, engine.Options{})
	if err != nil {
		f.t.Fatalf("%s: %v", line, err)
	}
	return res
}

func (f *fixture) read() string {
	f.t.Helper()
	data, err := os.ReadFile(f.path)
	if err != nil {
		f.t.Fatal(err)
	}
	return string(data)
}

// direct applies line without the server, which works only when no server
// holds the lock.
func (f *fixture) direct(line string) error {
	_, err := f.apply(engine.Direct{}, line, engine.Options{LockTimeout: 20 * time.Millisecond})
	return err
}

func wantCode(t *testing.T, err error, code errs.Code) {
	t.Helper()
	if errs.CodeOf(err) != code {
		t.Fatalf("error %v (%q), want code %s", err, errs.CodeOf(err), code)
	}
}

func TestForwardsAndHoldsTheLock(t *testing.T) {
	f := newFixture(t)
	s := f.serve(f.config())
	if a := s.Addresses(); len(a) != 1 || a[0].Network != "unix" || a[0].File != f.path {
		t.Fatalf("addresses %+v", a)
	}
	wantCode(t, f.direct("px 0,0 ink"), errs.Locked)
	// With the lock held, only the server can have written this.
	if res := f.mustApply(f.client(), "px 1,1 ink"); res.Rev != 1 || res.Changed != 1 {
		t.Fatalf("result %+v", res)
	}
}

func TestNoServerIsDirectMode(t *testing.T) {
	f := newFixture(t)
	if res := f.mustApply(f.client(), "px 1,1 ink"); res.Rev != 1 {
		t.Fatalf("result %+v", res)
	}
}

func TestCloseCleansUp(t *testing.T) {
	for _, tcp := range []bool{false, true} {
		f := newFixture(t)
		cfg := f.config()
		cfg.tcp = tcp
		s, err := Listen(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		left, err := os.ReadDir(filepath.Join(f.runtime, program))
		if err != nil || len(left) != 0 {
			t.Fatalf("tcp %v: left %v, %v", tcp, left, err)
		}
		if err := f.direct("px 0,0 ink"); err != nil {
			t.Fatalf("tcp %v: the lock was kept: %v", tcp, err)
		}
	}
}

// A client that connects and says nothing must not hold up Ctrl-C.
func TestCloseDoesNotWaitForAStalledClient(t *testing.T) {
	f := newFixture(t)
	s, err := Listen(f.config())
	if err != nil {
		t.Fatal(err)
	}
	conn, _, _, err := dial(f.getenv, key(f.path))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	start := time.Now()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > ioTimeout/3 {
		t.Fatalf("Close took %v", d)
	}
}

// A server that died leaves its socket behind; clients go direct and the
// next server takes its place.
func TestStaleSocket(t *testing.T) {
	f := newFixture(t)
	dir := filepath.Join(f.runtime, program)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("unix", filepath.Join(dir, key(f.path)+sockExt))
	if err != nil {
		t.Fatal(err)
	}
	l.(*net.UnixListener).SetUnlinkOnClose(false)
	_ = l.Close()
	f.mustApply(f.client(), "px 1,1 ink")
	f.serve(f.config())
	f.mustApply(f.client(), "px 2,2 ink")
}

func TestTCPWithToken(t *testing.T) {
	f := newFixture(t)
	cfg := f.config()
	cfg.tcp = true
	s := f.serve(cfg)
	if a := s.Addresses()[0]; a.Network != "tcp" || !strings.HasPrefix(a.Address, "127.0.0.1:") {
		t.Fatalf("address %+v", a)
	}
	wantCode(t, f.direct("px 0,0 ink"), errs.Locked)
	f.mustApply(f.client(), "px 1,1 ink")

	// A wrong token changes nothing.
	portFile := filepath.Join(f.runtime, program, key(f.path)+portExt)
	if fi, err := os.Stat(portFile); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("port file %v, %v", fi, err)
	}
	data, _ := json.Marshal(port{Address: s.Addresses()[0].Address, Token: "guess"})
	if err := os.WriteFile(portFile, data, 0o600); err != nil {
		t.Fatal(err)
	}
	before := f.read()
	_, err := f.apply(f.client(), "px 2,2 ink", engine.Options{})
	wantCode(t, err, errs.ServerUnavailable)
	if f.read() != before {
		t.Fatal("a request with a wrong token was applied")
	}
}

// A socket path too long for the system falls back to TCP.
func TestLongRuntimeDir(t *testing.T) {
	f := newFixture(t)
	f.runtime = filepath.Join(f.runtime, strings.Repeat("d", 120))
	s := f.serve(f.config())
	if a := s.Addresses()[0]; a.Network != "tcp" {
		t.Fatalf("address %+v", a)
	}
	f.mustApply(f.client(), "px 1,1 ink")
}

// Another program may have the port of a dead server.
func TestPortTakenBySomethingElse(t *testing.T) {
	f := newFixture(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			_, _ = io.WriteString(c, "220 hello\r\n")
			_ = c.Close()
		}
	}()
	dir := filepath.Join(f.runtime, program)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(port{Address: l.Addr().String(), Token: "t"})
	if err := os.WriteFile(filepath.Join(dir, key(f.path)+portExt), data, 0o600); err != nil {
		t.Fatal(err)
	}
	f.mustApply(f.client(), "px 1,1 ink")
}

// Once a server has answered, a failure is final: running the change again
// in direct mode could apply it twice.
func TestNoFallbackAfterTheServerAnswered(t *testing.T) {
	f := newFixture(t)
	dir := filepath.Join(f.runtime, program)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("unix", filepath.Join(dir, key(f.path)+sockExt))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			_ = json.NewEncoder(c).Encode(greeting{program, protocol, "test"})
			_ = json.NewDecoder(c).Decode(new(request))
			_ = c.Close() // dies before it answers
		}
	}()
	before := f.read()
	_, err = f.apply(f.client(), "px 1,1 ink", engine.Options{})
	wantCode(t, err, errs.ServerUnavailable)
	if f.read() != before {
		t.Fatal("the change was applied in direct mode")
	}
}

func TestOtherBuildIsRefused(t *testing.T) {
	f := newFixture(t)
	f.serve(f.config())
	c := f.client()
	c.Build = "newer"
	_, err := f.apply(c, "px 1,1 ink", engine.Options{})
	wantCode(t, err, errs.ServerUnavailable)
}

func TestExternalEditIsReloaded(t *testing.T) {
	f := newFixture(t)
	f.serve(f.config())
	f.mustApply(f.client(), "px 1,1 ink")
	// A hand edit, which takes no lock.
	d, err := pxofile.Parse([]byte(f.read()))
	if err != nil {
		t.Fatal(err)
	}
	d.SetPixel(0, 0, 7, 7, d.Pixel(0, 0, 1, 1))
	data, err := pxofile.Serialize(d)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	f.mustApply(f.client(), "px 2,2 ink")
	got, err := pxofile.Parse([]byte(f.read()))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range [][2]int{{1, 1}, {2, 2}, {7, 7}} {
		if got.Pixel(0, 0, p[0], p[1]) == 0 {
			t.Errorf("pixel %v is lost", p)
		}
	}

	// A broken file is reported, and a repaired one served again.
	if err := os.WriteFile(f.path, []byte("not toml ="), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = f.apply(f.client(), "px 3,3 ink", engine.Options{})
	wantCode(t, err, errs.ParseError)
	if err := os.WriteFile(f.path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	f.mustApply(f.client(), "px 3,3 ink")
}

// A failed transaction and a dry run both change the parsed document in
// memory; neither may show up later.
func TestFailuresAndDryRunsLeaveNoTrace(t *testing.T) {
	f := newFixture(t)
	f.serve(f.config())
	cl := f.client()
	good, err := script.ParseCall("px 1,1 ink", ops.Default)
	if err != nil {
		t.Fatal(err)
	}
	bad, err := script.ParseCall("px 9,9 ink", ops.Default)
	if err != nil {
		t.Fatal(err)
	}
	before := f.read()
	_, err = cl.Apply(f.path, []engine.Step{{Calls: []ops.Call{good, bad}}}, engine.Options{})
	wantCode(t, err, errs.OutOfBounds)
	if _, err := f.apply(cl, "px 2,2 ink", engine.Options{DryRun: true}); err != nil {
		t.Fatal(err)
	}
	if f.read() != before {
		t.Fatal("the file changed")
	}
	if res := f.mustApply(cl, "px 3,3 ink"); res.Rev != 1 || res.Changed != 1 {
		t.Fatalf("result %+v: something from before was still in memory", res)
	}
}

func TestConcurrentClients(t *testing.T) {
	f := newFixture(t)
	f.serve(f.config())
	const clients, each = 8, 5
	var wg sync.WaitGroup
	for i := range clients {
		wg.Go(func() {
			for j := range each {
				c, err := script.ParseCall("px "+string(rune('0'+i))+","+string(rune('0'+j))+" ink", ops.Default)
				if err == nil {
					_, err = f.client().Apply(f.path, []engine.Step{{Calls: []ops.Call{c}}}, engine.Options{})
				}
				if err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	d, chain, err := engine.Direct{}.History(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if d.Rev != clients*each || len(chain.Entries) != clients*each || len(chain.Warnings) != 0 {
		t.Fatalf("rev %d, %d entries, warnings %v", d.Rev, len(chain.Entries), chain.Warnings)
	}
}

func TestListenErrors(t *testing.T) {
	f := newFixture(t)
	cfg := f.config()
	cfg.Files = []string{filepath.Join(t.TempDir(), "none.pxo")}
	_, err := Listen(cfg)
	wantCode(t, err, errs.NoFile)

	cfg.Files = []string{f.path, f.path}
	s := f.serve(cfg)
	if n := len(s.Addresses()); n != 1 {
		t.Fatalf("%d listeners for one file given twice", n)
	}
	_, err = Listen(f.config())
	wantCode(t, err, errs.Locked)
	f.mustApply(f.client(), "px 1,1 ink")
}

// The runtime directory in a shared temp directory is used only when no one
// else can write to it.
func TestUnsafeRuntimeDirIsNotUsed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no Unix permissions")
	}
	f := newFixture(t)
	dir := filepath.Join(f.runtime, program)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	s := f.serve(f.config())
	if a := s.Addresses()[0].Address; strings.HasPrefix(a, dir) {
		t.Fatalf("listening in a world-writable directory: %s", a)
	}
}

func TestErrorDetailsKeepTheirOrder(t *testing.T) {
	e := errs.New(errs.UndoConflict, "m").WithDetails(struct {
		Z int `json:"z"`
		A int `json:"a"`
	}{1, 2})
	data, err := json.Marshal(toWire(e))
	if err != nil {
		t.Fatal(err)
	}
	var w wireError
	if err := json.Unmarshal(data, &w); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(w.err())
	if err != nil || !strings.Contains(string(out), `"details":{"z":1,"a":2}`) {
		t.Fatalf("%s, %v", out, err)
	}
	if got := toWire(errors.New("plain")); got.Code != errs.IO {
		t.Fatalf("code %s", got.Code)
	}
}

// TestManyForwardedRequests sends a few hundred commands in a row through
// the server. Each one is a connection of its own, so every way a reply can
// be lost while the connection closes gets its chance.
func TestManyForwardedRequests(t *testing.T) {
	f := newFixture(t)
	f.serve(f.config())
	const n = 300
	for i := range n {
		color := [...]string{"ink", "red"}[i%2]
		if _, err := f.apply(f.client(), "px 3,3 "+color, engine.Options{}); err != nil {
			t.Fatalf("request %d: %v", i, err)
		}
	}
	d, err := (engine.Direct{}).Load(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if d.Rev != n {
		t.Fatalf("rev %d, want %d", d.Rev, n)
	}
}

// TestCloseDoesNotWaitForAClientThatStaysOpen: the server waits for a client
// to close its end after the answer, but Close cuts that short.
func TestCloseDoesNotWaitForAClientThatStaysOpen(t *testing.T) {
	f := newFixture(t)
	s, err := Listen(f.config())
	if err != nil {
		t.Fatal(err)
	}
	conn, _, _, err := dial(f.getenv, key(f.path))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if err := json.NewEncoder(conn).Encode(request{Op: "nothing", Path: f.path}); err != nil {
		t.Fatal(err)
	}
	var resp response
	if err := json.NewDecoder(conn).Decode(&resp); err != nil || resp.Error == nil {
		t.Fatalf("answer %+v, %v", resp, err)
	}
	start := time.Now()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > closeTimeout/3 {
		t.Fatalf("Close took %v", d)
	}
}

// TestClientWithoutTheRuntimeDirectory finds the server through the temp
// directory, and closing leaves nothing there.
func TestClientWithoutTheRuntimeDirectory(t *testing.T) {
	for _, tcp := range []bool{false, true} {
		f := newFixture(t)
		cfg := f.config()
		cfg.tcp = tcp
		s, err := Listen(cfg)
		if err != nil {
			t.Fatal(err)
		}
		bare := &Client{Getenv: func(string) string { return "" }, Build: "test"}
		if s.docs[0].link == "" {
			_ = s.Close()
			t.Skip("no symbolic links here")
		}
		if res := f.mustApply(bare, "px 1,1 ink"); res.Rev != 1 {
			t.Errorf("result %+v", res)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		left, err := filepath.Glob(filepath.Join(os.TempDir(), "*", "*"))
		if err != nil || len(left) > 0 {
			t.Errorf("left behind: %v %v", left, err)
		}
	}
}

// TestDeletedLockFile: the server takes its lock back before it writes.
func TestDeletedLockFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("an open file can't be deleted")
	}
	f := newFixture(t)
	f.serve(f.config())
	if err := os.Remove(engine.LockPath(f.path)); err != nil {
		t.Fatal(err)
	}
	f.mustApply(f.client(), "px 1,1 ink")
	wantCode(t, f.direct("px 2,2 ink"), errs.Locked)
}

// TestClientThatNeverReads: a client that sends a request and leaves its answer
// unread doesn't keep the next writer waiting.
func TestClientThatNeverReads(t *testing.T) {
	f := newFixture(t)
	s := f.serve(f.config())
	d := s.docs[0]
	mine, theirs := net.Pipe() // no buffer: a write waits for its reader
	s.wg.Add(1)
	go s.handle(d, theirs)
	defer func() { _ = mine.Close() }()
	var hello greeting
	if err := json.NewDecoder(mine).Decode(&hello); err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(f.path)
	if err != nil {
		t.Fatal(err)
	}
	req := request{Op: opCheckpoint, Name: "slow", Token: d.token, Path: abs, Options: options{Now: time.Now()}}
	go func() { _ = json.NewEncoder(mine).Encode(req) }()
	for start := time.Now(); !strings.Contains(f.log(), "slow"); time.Sleep(time.Millisecond) {
		if time.Since(start) > 5*time.Second {
			t.Fatal("the request was not run")
		}
	}
	start := time.Now()
	f.mustApply(f.client(), "px 1,1 ink")
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("the next writer waited %s", took)
	}
}

func (f *fixture) log() string {
	data, _ := os.ReadFile(pxofile.LogPath(f.path))
	return string(data)
}
