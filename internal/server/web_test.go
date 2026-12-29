package server

import (
	"bytes"
	"encoding/json"
	"image"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/export"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/render"
	"github.com/CeyhunBoran/pixopher/internal/script"
)

// get fetches a route of s with its token and the query's parameters, and
// returns the status, the content type and the body.
func (f *fixture) get(s *Server, route string, params ...string) (int, string, []byte) {
	f.t.Helper()
	return f.send(s, "GET", route, params...)
}

func (f *fixture) send(s *Server, method, route string, params ...string) (int, string, []byte) {
	f.t.Helper()
	q := url.Values{"token": {s.Token()}, "file": {f.path}}
	for i := 0; i+1 < len(params); i += 2 {
		q.Set(params[i], params[i+1])
	}
	req, err := http.NewRequest(method, s.Base()+route+"?"+q.Encode(), nil)
	if err != nil {
		f.t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		f.t.Fatal(err)
	}
	return resp.StatusCode, resp.Header.Get("Content-Type"), body
}

// The viewer's page needs no token, and everything that holds a document
// does.
func TestWebAssetsNeedNoTokenAndDataDoes(t *testing.T) {
	f := newFixture(t)
	s := f.serve(f.config())
	for _, c := range []struct{ path, typ string }{
		{"/", "text/html"}, {"/index.html", "text/html"},
		{"/app.js", "text/javascript"}, {"/app.css", "text/css"},
	} {
		resp, err := http.Get(s.Base() + c.path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), c.typ) || len(body) == 0 {
			t.Errorf("GET %s: %d %q, %d bytes", c.path, resp.StatusCode, resp.Header.Get("Content-Type"), len(body))
		}
		if got := resp.Header.Get("Referrer-Policy"); got != "no-referrer" {
			t.Errorf("GET %s: Referrer-Policy %q", c.path, got)
		}
		if got := resp.Header.Get("Content-Security-Policy"); !strings.Contains(got, "default-src 'none'") {
			t.Errorf("GET %s: Content-Security-Policy %q", c.path, got)
		}
	}
	resp, err := http.Get(s.Base() + "/nope.js")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Errorf("GET /nope.js: %d", resp.StatusCode)
	}

	routes := []string{eventsPath, filesPath, infoPath, palettePth, lintPath, logPath, framePath, lapsePath}
	for _, r := range routes {
		for _, query := range []string{"", "?token=wrong", "?token="} {
			resp, err := http.Get(s.Base() + r + query)
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != 401 {
				t.Errorf("GET %s%s: %d, want 401", r, query, resp.StatusCode)
			}
		}
	}
	// The token is also needed to write, and a wrong Host is refused.
	resp, err = http.Post(s.Base()+undoPath, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Errorf("POST %s without a token: %d", undoPath, resp.StatusCode)
	}
	req, _ := http.NewRequest("GET", s.Base()+filesPath+"?token="+s.Token(), nil)
	req.Host = "evil.example"
	if resp, err = http.DefaultClient.Do(req); err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Errorf("a foreign Host: %d, want 403", resp.StatusCode)
	}
	if got := s.ViewerURL(); got != s.Base()+"/?token="+s.Token() {
		t.Errorf("ViewerURL %q", got)
	}
}

func TestWebFilesListsEveryDocument(t *testing.T) {
	f, other := newFixture(t), newFixture(t)
	cfg := f.config()
	cfg.Files = []string{f.path, other.path}
	cfg.ReadOnly = true
	s := f.serve(cfg)
	status, typ, body := f.get(s, filesPath)
	var got struct {
		OK       bool     `json:"ok"`
		Files    []string `json:"files"`
		ReadOnly bool     `json:"read_only"`
	}
	if err := json.Unmarshal(body, &got); err != nil || status != 200 || typ != "application/json" {
		t.Fatalf("%d %s %s: %v", status, typ, body, err)
	}
	if !got.OK || len(got.Files) != 2 || got.Files[0] != f.path || got.Files[1] != other.path || !got.ReadOnly {
		t.Errorf("files: %+v", got)
	}
	// With two documents, a route has to say which.
	resp, err := http.Get(s.Base() + infoPath + "?token=" + s.Token())
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Errorf("no file= among two documents: %d", resp.StatusCode)
	}
}

// The observation routes print what the commands print with --json.
func TestWebObservationsAreTheJSONOfTheCommands(t *testing.T) {
	f := newFixture(t)
	s := f.serve(f.config())
	f.mustRun("px 1,1 ink\nrect 2,2 3,3 red\n", engine.Options{})
	d, err := engine.Direct{}.Load(f.path)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		route, op string
		params    []string
		tokens    []string
	}{
		{infoPath, "info", nil, nil},
		{palettePth, "palette list", nil, nil},
		{lintPath, "lint", nil, []string{"--limit", "0"}},
		{lintPath, "lint", []string{"frame", "0"}, []string{"--frame", "0", "--limit", "0"}},
	} {
		op, _ := ops.Default.Lookup(c.op)
		args, err := ops.Parse(op.Spec().Args, c.tokens)
		if err != nil {
			t.Fatal(err)
		}
		rep, err := ops.Observe(op.(ops.Observer), d, args)
		if err != nil {
			t.Fatal(err)
		}
		want, err := ops.ReportJSON(rep)
		if err != nil {
			t.Fatal(err)
		}
		status, typ, got := f.get(s, c.route, c.params...)
		if status != 200 || typ != "application/json" || !bytes.Equal(got, want) {
			t.Errorf("GET %s %v: %d %s\n got %s\nwant %s", c.route, c.params, status, typ, got, want)
		}
	}
	// At an older rev they describe the document as it was.
	_, _, old := f.get(s, infoPath, "rev", "0")
	if !strings.Contains(string(old), `"rev":0`) {
		t.Errorf("info at rev 0: %s", old)
	}
	_, _, now := f.get(s, infoPath)
	if !strings.Contains(string(now), `"rev":1`) {
		t.Errorf("info now: %s", now)
	}

	// The log is `log --json`.
	_, _, body := f.get(s, logPath)
	var log struct {
		OK      bool               `json:"ok"`
		Rev     int                `json:"rev"`
		Entries []history.LogEntry `json:"entries"`
	}
	if err := json.Unmarshal(body, &log); err != nil {
		t.Fatal(err)
	}
	if log.Rev != 1 || len(log.Entries) != 1 || len(log.Entries[0].Ops) != 2 {
		t.Errorf("log: %s", body)
	}
	_, _, one := f.get(s, logPath, "limit", "1")
	if !strings.Contains(string(one), `"entries":[{"rev":`) {
		t.Errorf("log --limit 1: %s", one)
	}

	// Bad parameters are usage errors in the envelope of --json.
	for _, c := range []struct {
		route  string
		params []string
		code   errs.Code
		status int
	}{
		{lintPath, []string{"frame", "x"}, errs.Usage, 400},
		{lintPath, []string{"frame", "-1"}, errs.Usage, 400},
		{infoPath, []string{"rev", "x"}, errs.Usage, 400},
		{infoPath, []string{"rev", "99"}, errs.OutOfBounds, 400},
		{logPath, []string{"limit", "-1"}, errs.Usage, 400},
		{framePath, []string{"frame", "5"}, errs.UnknownFrame, 400},
		{framePath, []string{"onion", "9,9"}, errs.Usage, 400},
		{infoPath, []string{"file", "nope.pxo"}, errs.NoFile, 404},
	} {
		status, _, body := f.get(s, c.route, c.params...)
		var e struct {
			OK    bool        `json:"ok"`
			Error *errs.Error `json:"error"`
		}
		if err := json.Unmarshal(body, &e); err != nil || e.OK || e.Error == nil || e.Error.Code != c.code || status != c.status {
			t.Errorf("GET %s %v: %d %s, want %s", c.route, c.params, status, body, c.code)
		}
	}
}

// /frame.png is the composite of the frame, from the same encoder as export,
// and the scrubber's older revs are the document as it was.
func TestWebFramePNG(t *testing.T) {
	f := newFixture(t)
	s := f.serve(f.config())
	f.mustRun("px 1,1 ink\n", engine.Options{})
	f.mustRun("rect 2,2 3,3 red\n", engine.Options{})
	d, chain, err := engine.Direct{}.History(f.path)
	if err != nil {
		t.Fatal(err)
	}
	encode := func(rev int) []byte {
		t.Helper()
		at, err := history.At(d, chain, rev)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := export.PNG(&buf, render.Composite(at, 0), export.PNGOptions{}); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	status, typ, head := f.get(s, framePath)
	if status != 200 || typ != "image/png" || !bytes.Equal(head, encode(2)) {
		t.Errorf("head frame: %d %s", status, typ)
	}
	for _, rev := range []int{0, 1} {
		_, _, got := f.get(s, framePath, "rev", strconv.Itoa(rev), "frame", "0")
		if !bytes.Equal(got, encode(rev)) {
			t.Errorf("frame at rev %d is not the document then", rev)
		}
	}
	if bytes.Equal(encode(0), encode(2)) {
		t.Fatal("the revs draw the same, so the test proves nothing")
	}
}

// ?onion= and ?frame= choose what is drawn: by default the document's own
// onion skin, and with B,A that many neighbors.
func TestWebFrameOnionAndFrames(t *testing.T) {
	f := newFixture(t)
	s := f.serve(f.config())
	f.mustRun("px 1,1 ink\nframe add\npx 4,4 red --frame 1\n", engine.Options{})
	d, err := engine.Direct{}.Load(f.path)
	if err != nil {
		t.Fatal(err)
	}
	encode := func(img *image.NRGBA) []byte {
		t.Helper()
		var buf bytes.Buffer
		if err := export.PNG(&buf, img, export.PNGOptions{}); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	for _, c := range []struct {
		name   string
		params []string
		want   []byte
	}{
		{"frame 1", []string{"frame", "1"}, encode(render.Composite(d, 1))},
		{"frame 0", []string{"frame", "0"}, encode(render.Composite(d, 0))},
		{"doc onion, none saved", []string{"frame", "1", "onion", "doc"}, encode(render.Composite(d, 1))},
		{"onion off", []string{"frame", "1", "onion", "off"}, encode(render.Composite(d, 1))},
		{"onion 1,1", []string{"frame", "1", "onion", "1,1"}, encode(render.Onion(d, 1, 1, 1, render.Options{}))},
		{"onion 1,0", []string{"frame", "1", "onion", "1,0"}, encode(render.Onion(d, 1, 1, 0, render.Options{}))},
	} {
		if status, _, got := f.get(s, framePath, c.params...); status != 200 || !bytes.Equal(got, c.want) {
			t.Errorf("%s: %d, the picture is not the one the renderer makes", c.name, status)
		}
	}
	if bytes.Equal(encode(render.Onion(d, 1, 1, 1, render.Options{})), encode(render.Composite(d, 1))) {
		t.Error("the onion skin draws nothing here, so the test proves nothing")
	}
}

// A viewer is never held up by a transaction under way: a paced run holds
// the document's turn for as long as it paces, and the reads still answer
// while it is waiting.
func TestWebReadsDuringAPacedRun(t *testing.T) {
	f := newFixture(t)
	s := f.serve(f.config())
	v := view(t, s, "")
	v.expect(f.reload("0"))
	done := make(chan error)
	go func() {
		_, err := f.run(f.client(), "px 1,1 ink\npx 2,2 ink\n", engine.Options{Pace: 3 * time.Second})
		done <- err
	}()
	v.next() // the run is now waiting, holding the turn
	for _, route := range []string{infoPath, palettePth, lintPath, logPath, framePath} {
		if status, _, body := f.get(s, route); status != 200 {
			t.Fatalf("GET %s during the run: %d %s", route, status, body)
		}
	}
	select {
	case err := <-done:
		t.Errorf("the run finished (%v) before the reads did, so they may have waited for it", err)
	default:
	}
	if err := s.Close(); err != nil { // ends the waits of the run
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestWebUndoAndRedo(t *testing.T) {
	f := newFixture(t)
	s := f.serve(f.config())
	f.mustRun("px 1,1 ink\n", engine.Options{})
	v := view(t, s, "")
	v.expect(f.reload("1"))

	status, _, body := f.send(s, "POST", undoPath)
	if status != 200 || !strings.Contains(string(body), `"rev":2`) {
		t.Fatalf("undo: %d %s", status, body)
	}
	v.expect(f.tx("2", `"author":"viewer","kind":"undo","target":1,"ops":[],"bbox":[1,1,1,1],"step":1,"steps":1`))
	d, chain, err := engine.Direct{}.History(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if d.Rev != 2 || inkAt(d) || !chain.Undone(1) {
		t.Errorf("after the undo: rev %d, undone %v", d.Rev, chain.Undone(1))
	}

	status, _, body = f.send(s, "POST", undoPath, "redo", "1")
	if status != 200 || !strings.Contains(string(body), `"rev":3`) {
		t.Fatalf("redo: %d %s", status, body)
	}
	if d, err = (engine.Direct{}).Load(f.path); err != nil || !inkAt(d) {
		t.Errorf("after the redo: %v", err)
	}

	// Nothing left to redo is an error of the usual kind.
	status, _, body = f.send(s, "POST", undoPath, "redo", "1")
	if status != 404 || !strings.Contains(string(body), `"code":"no_history"`) {
		t.Errorf("a redo with nothing to redo: %d %s", status, body)
	}
	if status, _, _ = f.get(s, undoPath); status == 200 {
		t.Errorf("GET %s did something", undoPath)
	}
}

// TestWebRestore is "Restore to here": the document goes back to a rev as
// author viewer, in one step that undo takes back.
func TestWebRestore(t *testing.T) {
	f := newFixture(t)
	s := f.serve(f.config())
	f.mustRun("px 1,1 ink\n", engine.Options{})
	v := view(t, s, "")
	v.expect(f.reload("1"))

	status, _, body := f.send(s, "POST", restorePth, "rev", "0")
	if status != 200 || !strings.Contains(string(body), `"rev":2`) {
		t.Fatalf("restore: %d %s", status, body)
	}
	v.expect(f.tx("2", `"author":"viewer","ops":["restore 0"],"bbox":[1,1,1,1],"step":1,"steps":1`))
	if d, err := (engine.Direct{}).Load(f.path); err != nil || inkAt(d) {
		t.Errorf("after the restore: %v", err)
	}
	for _, rev := range []string{"", "-1", "x", "01"} {
		if status, _, body := f.send(s, "POST", restorePth, "rev", rev); status != 400 || !strings.Contains(string(body), `"arg":"rev"`) {
			t.Errorf("rev %q: %d %s", rev, status, body)
		}
	}
	if status, _, body := f.send(s, "POST", restorePth, "rev", "9"); status != 400 || !strings.Contains(string(body), "out_of_bounds") {
		t.Errorf("rev 9: %d %s", status, body)
	}
}

// TestWebWritesTakeTheLockBack: the viewer writes under the lock like a command
// does, also when someone deleted the lock file and another writer has the new one.
func TestWebWritesTakeTheLockBack(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("an open file can't be deleted")
	}
	f := newFixture(t)
	s := f.serve(f.config())
	f.mustRun("px 1,1 ink\n", engine.Options{})
	if err := os.Remove(engine.LockPath(f.path)); err != nil {
		t.Fatal(err)
	}
	other, err := engine.Lock(f.path, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	before := f.read()
	status, _, body := f.send(s, "POST", undoPath)
	if status != 409 || !strings.Contains(string(body), `"code":"locked"`) || f.read() != before {
		t.Errorf("undo while another writer has the lock: %d %s", status, body)
	}
	other.Release()
	if status, _, body = f.send(s, "POST", restorePth, "rev", "0"); status != 200 {
		t.Errorf("restore once the lock is free: %d %s", status, body)
	}
	wantCode(t, f.direct("px 2,2 ink"), errs.Locked)
}

// inkAt reports whether pixel 1,1 of the first cel is drawn.
func inkAt(d *doc.Doc) bool {
	pix := d.Pixels(0, 0)
	return pix != nil && pix[1*d.W+1] != doc.Transparent
}

func TestWebReadOnlyNeverWrites(t *testing.T) {
	f := newFixture(t)
	cfg := f.config()
	cfg.ReadOnly = true
	s := f.serve(cfg)
	f.mustRun("px 1,1 ink\n", engine.Options{})
	before := f.read()
	for _, p := range []string{undoPath, restorePth} {
		status, _, body := f.send(s, "POST", p, "rev", "0")
		if status != 400 || !strings.Contains(string(body), "read-only") {
			t.Errorf("%s on a read-only server: %d %s", p, status, body)
		}
	}
	if f.read() != before {
		t.Error("a read-only server wrote")
	}
}

func TestWebPort(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = busy.Close() })
	port := busy.Addr().(*net.TCPAddr).Port

	f := newFixture(t)
	cfg := f.config()
	cfg.Port = port
	if _, err := Listen(cfg); errs.CodeOf(err) != errs.IO { // the wording is the system's
		t.Errorf("an explicit port that is busy: %v", err)
	}
	// The failed start released the file again.
	cfg.FreeIfBusy = true
	s := f.serve(cfg)
	if strings.HasSuffix(s.Base(), ":"+strconv.Itoa(port)) {
		t.Errorf("the busy port %d was used: %s", port, s.Base())
	}
	if status, _, _ := f.get(s, filesPath); status != 200 {
		t.Errorf("the fallback port does not serve: %d", status)
	}
}

// The viewer's Record downloads the GIF of `export --timelapse`, byte for
// byte: the M2 character scripts give the golden file of the CLI's
// timelapse test. It is a read, so a read-only server gives it too and
// nothing is written.
func TestWebTimelapseIsTheExportGIF(t *testing.T) {
	f := newFixture(t)
	f.path = filepath.Join(t.TempDir(), "hero.pxo")
	op, _ := ops.Default.Lookup("new")
	args, err := ops.Parse(op.Spec().Args, []string{f.path, "--size", "32x32"})
	if err != nil {
		t.Fatal(err)
	}
	call := ops.Call{Op: op.(ops.Mutator), Args: args, Line: ops.Format(op.Spec(), args)}
	if _, err := (engine.Direct{}).Create(f.path, call, engine.Options{}); err != nil {
		t.Fatal(err)
	}
	character := filepath.Join("..", "cli", "testdata", "character")
	for _, name := range []string{"1-structure.pxs", "2-body.pxs", "3-texture.pxs", "4-details.pxs"} {
		src, err := os.ReadFile(filepath.Join(character, name))
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := script.Parse(string(src), ops.Default, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		msg := strings.TrimSuffix(strings.SplitN(name, "-", 2)[1], ".pxs") // as `run -m` gives it
		var steps []engine.Step
		for _, s := range parsed {
			if s.Msg == "" {
				s.Msg = msg
			}
			steps = append(steps, engine.Step{Msg: s.Msg, Calls: s.Calls})
		}
		if _, err := (engine.Direct{}).Apply(f.path, steps, engine.Options{}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	want, err := os.ReadFile(filepath.Join("..", "cli", "testdata", "timelapse", "captions.gif"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := f.config()
	cfg.ReadOnly = true
	s := f.serve(cfg)
	before := f.read()
	resp, err := http.Get(s.Base() + lapsePath + "?token=" + s.Token() + "&scale=8&captions=1")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/gif" {
		t.Fatalf("GET %s: %d %s %s", lapsePath, resp.StatusCode, resp.Header.Get("Content-Type"), got)
	}
	if !bytes.Equal(got, want) {
		t.Error("the route's GIF is not the one `export --timelapse --scale 8 --captions` writes")
	}
	if cd := resp.Header.Get("Content-Disposition"); cd != `attachment; filename="hero-timelapse.gif"` {
		t.Errorf("Content-Disposition %q", cd)
	}
	if resp.Header.Get("Referrer-Policy") != "no-referrer" || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "default-src 'none'") {
		t.Error("the GIF is sent without the viewer's headers")
	}
	if f.read() != before {
		t.Error("a timelapse wrote to the document")
	}
	// A range of the history is its own, smaller GIF.
	status, _, part := f.get(s, lapsePath, "from", "2", "to", "3", "per", "pixel")
	if status != 200 || len(part) == 0 || bytes.Equal(part, got) {
		t.Errorf("a range: %d, %d bytes", status, len(part))
	}
}

// A bad parameter is a 400 with the error envelope, and a rev the log can't
// reach a 404.
func TestWebTimelapseRefusesBadParameters(t *testing.T) {
	f := newFixture(t)
	s := f.serve(f.config())
	f.mustRun("px 1,1 ink\n", engine.Options{})
	f.mustRun("px 2,2 ink\n", engine.Options{})
	for _, c := range []struct {
		params []string
		status int
		code   errs.Code
	}{
		{[]string{"per", "frame"}, 400, errs.Usage},
		{[]string{"scale", "0"}, 400, errs.Usage},
		{[]string{"scale", "65"}, 400, errs.Usage},
		{[]string{"fps", "51"}, 400, errs.Usage},
		{[]string{"from", "-1"}, 400, errs.Usage},
		{[]string{"from", "2", "to", "1"}, 400, errs.Usage},
		{[]string{"to", "9"}, 400, errs.OutOfBounds},
		{[]string{"duration", "1h"}, 400, errs.Usage},
		{[]string{"duration", "soon"}, 400, errs.Usage},
	} {
		status, typ, body := f.get(s, lapsePath, c.params...)
		var env struct {
			OK    bool
			Error struct{ Code errs.Code }
		}
		if err := json.Unmarshal(body, &env); err != nil || status != c.status || typ != "application/json" || env.Error.Code != c.code {
			t.Errorf("%v: %d %s %.200q, want %d %s", c.params, status, typ, body, c.status, c.code)
		}
	}
	if status, _, body := f.get(s, lapsePath, "file", "other.pxo"); status != 404 {
		t.Errorf("another file: %d %s", status, body)
	}
}

func TestGIFName(t *testing.T) {
	for in, want := range map[string]string{
		"hero.pxo": "hero-timelapse.gif", "art/my hero.pxo": "my_hero-timelapse.gif", `a"b.pxo`: "a_b-timelapse.gif",
	} {
		if got := gifName(in); got != want {
			t.Errorf("gifName(%q) = %q, want %q", in, got, want)
		}
	}
}
