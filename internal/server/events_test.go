package server

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/script"
)

// arrival is one event and when it came in.
type arrival struct {
	data string
	at   time.Time
}

type viewer struct {
	t      *testing.T
	events chan arrival
}

// view subscribes to the event stream of s, with query added to its address
// as more parameters, such as "&file=a.pxo". It is subscribed when
// view returns.
func view(t *testing.T, s *Server, query string) *viewer {
	t.Helper()
	resp, err := http.Get(s.EventsURL() + query)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	if got := resp.Header.Get("Content-Type"); resp.StatusCode != 200 || got != "text/event-stream" {
		t.Fatalf("GET /events%s: %s %s", query, resp.Status, got)
	}
	v := &viewer{t: t, events: make(chan arrival, 1000)}
	go func() {
		defer close(v.events)
		r := bufio.NewReader(resp.Body)
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			if data, ok := strings.CutPrefix(strings.TrimSuffix(line, "\n"), "data: "); ok {
				v.events <- arrival{data, time.Now()}
			}
		}
	}()
	return v
}

func (v *viewer) next() arrival {
	v.t.Helper()
	select {
	case a, ok := <-v.events:
		if !ok {
			v.t.Fatal("the stream ended")
		}
		return a
	case <-time.After(5 * time.Second):
		v.t.Fatal("no event")
		return arrival{}
	}
}

// expect reads the next events and checks them, returning when each came in.
func (v *viewer) expect(want ...string) []time.Time {
	v.t.Helper()
	var at []time.Time
	for _, w := range want {
		a := v.next()
		if a.data != w {
			v.t.Errorf("event:\n got %s\nwant %s", a.data, w)
		}
		at = append(at, a.at)
	}
	return at
}

// run applies a batch script through b.
func (f *fixture) run(b engine.Backend, src string, opt engine.Options) (engine.Result, error) {
	f.t.Helper()
	parsed, err := script.Parse(src, ops.Default, nil, opt.ContinueOnError)
	if err != nil {
		f.t.Fatal(err)
	}
	var steps []engine.Step
	for _, s := range parsed {
		steps = append(steps, engine.Step{Msg: s.Msg, Calls: s.Calls})
	}
	return b.Apply(f.path, steps, opt)
}

func (f *fixture) mustRun(src string, opt engine.Options) {
	f.t.Helper()
	if _, err := f.run(f.client(), src, opt); err != nil {
		f.t.Fatal(err)
	}
}

// name is how the fixture's document is named in an event.
func (f *fixture) name() string {
	path, err := json.Marshal(f.path) // Windows paths need escaping
	if err != nil {
		f.t.Fatal(err)
	}
	return `"file":` + string(path)
}

func (f *fixture) reload(rev string) string {
	return `{"type":"reload",` + f.name() + `,"rev":` + rev + `}`
}

func (f *fixture) op(rev, rest string) string {
	return `{"type":"op",` + f.name() + `,"rev":` + rev + `,` + rest + `}`
}

func (f *fixture) tx(rev, rest string) string {
	return `{"type":"tx",` + f.name() + `,"rev":` + rev + `,` + rest + `}`
}

// The color the new document's ink has in an event.
const ink = `"colors":{"o":"#1a1c2c"}`

func TestPacedRunStreamsEachCall(t *testing.T) {
	f := newFixture(t)
	s := f.serve(f.config())
	v := view(t, s, "")
	v.expect(f.reload("0"))

	const pace = 40 * time.Millisecond
	f.mustRun("px 1,1 ink\npx 2,1 ink\n--- two\npx 3,1 ink\n", engine.Options{Pace: pace, Author: "agent"})

	layer := `"size":[8,8],"layer":"main","frame":0,`
	at := v.expect(
		f.op("1", `"op":"px 1,1 ink",`+layer+`"pixels":[[1,1,"o"]],`+ink),
		f.op("1", `"op":"px 2,1 ink",`+layer+`"pixels":[[2,1,"o"]],`+ink),
		f.op("2", `"op":"px 3,1 ink",`+layer+`"pixels":[[3,1,"o"]],`+ink),
		f.tx("1", `"author":"agent","ops":["px 1,1 ink","px 2,1 ink"],"bbox":[1,1,2,1],"step":1,"steps":2`),
		f.tx("2", `"author":"agent","msg":"two","ops":["px 3,1 ink"],"bbox":[3,1,1,1],"step":2,"steps":2`),
	)
	// The viewer sees the strokes one by one. Half the pace leaves room for
	// a slow machine to deliver an event late.
	for i := 1; i < 3; i++ {
		if gap := at[i].Sub(at[i-1]); gap < pace/2 {
			t.Errorf("op %d came %s after the one before, pace %s", i+1, gap, pace)
		}
	}
}

// TestPacedRunIsStampedWhenWritten: the time in the log is the client's clock at
// the end of the run, not at its start.
func TestPacedRunIsStampedWhenWritten(t *testing.T) {
	f := newFixture(t)
	s := f.serve(f.config())
	v := view(t, s, "")
	v.expect(f.reload("0"))
	start := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	f.mustRun("px 1,1 ink\npx 2,1 ink\n", engine.Options{Pace: 600 * time.Millisecond, Now: func() time.Time { return start }})
	_, chain, err := engine.Direct{}.History(f.path)
	if err != nil {
		t.Fatal(err)
	}
	ts, err := time.Parse(time.RFC3339, chain.Entries[0].TS)
	if took := ts.Sub(start); err != nil || took < time.Second || took > time.Minute {
		t.Errorf("a run of 1.2s that started at %s is stamped %s (%v)", start, ts, err)
	}
}

func TestPaceWaitsOnlyForViewers(t *testing.T) {
	f := newFixture(t)
	f.serve(f.config())
	start := time.Now()
	f.mustRun("px 1,1 ink\npx 2,1 ink\n", engine.Options{Pace: 10 * time.Second})
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("a run nobody watches took %s", took)
	}
}

func TestPaceWait(t *testing.T) {
	const s, limit = time.Second, 2 * time.Second
	for _, c := range []struct{ pace, spent, want time.Duration }{
		{40 * time.Millisecond, 0, 40 * time.Millisecond},
		{s, s, s}, // reaches the cap exactly
		{s, 1500 * time.Millisecond, 500 * time.Millisecond}, // the last wait is cut
		{s, limit, 0}, // nothing left
		{s, 3 * s, 0}, // never negative
		{0, 0, 0},
	} {
		if got := paceWait(c.pace, c.spent, limit); got != c.want {
			t.Errorf("paceWait(%s, %s, %s) = %s, want %s", c.pace, c.spent, limit, got, c.want)
		}
	}
}

// Once its waits reach the cap, a paced run goes at full speed and still
// shows every call. The cap is per run: the next one waits again.
func TestPacingIsCapped(t *testing.T) {
	f := newFixture(t)
	cfg := f.config()
	cfg.paceCap = 300 * time.Millisecond
	var mu sync.Mutex
	var warned []string
	cfg.Warn = func(msg string) {
		mu.Lock()
		defer mu.Unlock()
		warned = append(warned, msg)
	}
	s := f.serve(cfg)
	v := view(t, s, "")
	v.expect(f.reload("0"))

	var src strings.Builder
	for x := range 8 {
		fmt.Fprintf(&src, "px %d,0 ink\n", x)
	}
	for run := 1; run <= 2; run++ {
		start := time.Now()
		f.mustRun(src.String(), engine.Options{Pace: 10 * time.Second, Author: "agent"})
		took := time.Since(start)
		if took < cfg.paceCap || took > 3*time.Second {
			t.Errorf("run %d took %s, want about the cap of %s", run, took, cfg.paceCap)
		}
		var want []string
		for x := range 8 {
			want = append(want, f.op(fmt.Sprint(run), fmt.Sprintf(`"op":"px %d,0 ink","size":[8,8],"layer":"main","frame":0,"pixels":[[%d,0,"o"]],`, x, x)+ink))
		}
		v.expect(want...)
		v.next() // the tx
	}
	// One line for the person running the server per run that reached it.
	mu.Lock()
	defer mu.Unlock()
	line := "a paced run of " + f.path + " reached 300ms of waits, so the rest of it goes at full speed"
	if !slices.Equal(warned, []string{line, line}) {
		t.Errorf("warned %q, want twice %q", warned, line)
	}
}

// Calls that are shown and then not written must not stay on screen.
func TestFailedRunReloads(t *testing.T) {
	f := newFixture(t)
	s := f.serve(f.config())
	v := view(t, s, "")
	v.expect(f.reload("0"))
	_, err := f.run(f.client(), "px 1,1 ink\npx 40,40 ink\n", engine.Options{})
	wantCode(t, err, errs.ScriptError)
	if got := v.next().data; !strings.Contains(got, `"type":"op"`) {
		t.Errorf("first event %s", got)
	}
	v.expect(f.reload("0"))

	// So must a run whose writes cancel out, which writes no file.
	f.mustRun("px 1,1 ink\npx 1,1 .\n", engine.Options{})
	v.next()
	v.next()
	v.expect(f.reload("0"))
}

func TestDryRunAndConflictsAreSilent(t *testing.T) {
	f := newFixture(t)
	s := f.serve(f.config())
	v := view(t, s, "")
	v.expect(f.reload("0"))
	f.mustRun("px 1,1 ink\n", engine.Options{DryRun: true})
	stale := 7
	_, err := f.run(f.client(), "px 1,1 ink\n", engine.Options{ExpectRev: &stale})
	wantCode(t, err, errs.RevConflict)
	f.mustRun("@set layer=0\npx 2,2 ink\n", engine.Options{})
	if got := v.next().data; !strings.Contains(got, `"op":"px 2,2 ink"`) {
		t.Errorf("a dry run or a conflict sent %s", got)
	}
}

func TestUndoRedoAndCreateEvents(t *testing.T) {
	f := newFixture(t)
	s := f.serve(f.config())
	f.mustRun("px 1,1 ink\n", engine.Options{})
	v := view(t, s, "")
	v.expect(f.reload("1"))
	for _, redo := range []bool{false, true} {
		if _, err := f.client().Undo(f.path, history.Request{N: 1, Redo: redo}, engine.Options{}); err != nil {
			t.Fatal(err)
		}
	}
	v.expect(
		f.tx("2", `"author":"cli","kind":"undo","target":1,"ops":[],"bbox":[1,1,1,1],"step":1,"steps":1`),
		f.tx("3", `"author":"cli","kind":"redo","target":1,"ops":[],"bbox":[1,1,1,1],"step":1,"steps":1`),
	)

	op, _ := ops.Default.Lookup("new")
	args, err := ops.Parse(op.Spec().Args, []string{f.path, "--size", "4x4"})
	if err != nil {
		t.Fatal(err)
	}
	call := ops.Call{Op: op.(ops.Mutator), Args: args, Line: ops.Format(op.Spec(), args)}
	if _, err := f.client().Create(f.path, call, engine.Options{Force: true}); err != nil {
		t.Fatal(err)
	}
	v.expect(f.reload("0"))
}

// One event per cel a call writes, none for cels it removes, and one without
// pixels when it writes none.
func TestOpEventsPerCel(t *testing.T) {
	f := newFixture(t)
	s := f.serve(f.config())
	f.mustRun("layer add top\nframe add\npx 1,1 ink --layer top\n", engine.Options{})
	v := view(t, s, "")
	v.expect(f.reload("1"))

	f.mustRun("palette add Z #123456 deep\nframe rm 1\n", engine.Options{})
	v.expect(f.op("2", `"op":"palette add Z #123456 deep","size":[8,8],"pixels":[]`))
	got := v.next().data
	if !strings.Contains(got, `"op":"frame rm 1"`) || strings.Contains(got, `"frame":1`) {
		t.Errorf("frame rm sent %s", got)
	}
}

func TestExternalEditReloads(t *testing.T) {
	f := newFixture(t)
	before := f.read()
	f.mustRun("px 1,1 ink\n", engine.Options{})
	edited := f.read() // at rev 1
	if err := os.WriteFile(f.path, []byte(before), 0o644); err != nil {
		t.Fatal(err)
	}
	s := f.serve(f.config())
	v := view(t, s, "")
	v.expect(f.reload("0"))

	// The server's own write is a tx event and no reload.
	f.mustRun("px 2,2 ink\n", engine.Options{})
	v.next() // op
	if got := v.next().data; !strings.Contains(got, `"type":"tx"`) {
		t.Errorf("after the op came %s", got)
	}
	// Half a file is no news; the whole one is, and it is the next event.
	if err := os.WriteFile(f.path, []byte(edited[:len(edited)/2]), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	v.expect(f.reload("1"))
}

func TestCloseEndsStreamsAndPacing(t *testing.T) {
	f := newFixture(t)
	s, err := Listen(f.config())
	if err != nil {
		t.Fatal(err)
	}
	v := view(t, s, "")
	v.expect(f.reload("0"))
	done := make(chan error)
	go func() {
		_, err := f.run(f.client(), "px 1,1 ink\npx 2,2 ink\n", engine.Options{Pace: 10 * time.Second})
		done <- err
	}()
	v.next() // the run is now waiting
	start := time.Now()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("Close took %s", took)
	}
	d, err := f.client().Load(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if d.Rev != 1 {
		t.Errorf("the run that was paced left rev %d", d.Rev)
	}
	last := ""
	for a := range v.events { // ends, or the test times out
		last = a.data
	}
	if !strings.HasPrefix(last, `{"type":"tx"`) {
		t.Errorf("the last event is %s, want the tx of the run that Close waited for", last)
	}
}

// TestCloseSendsWhatIsQueued: stopping right after a change loses none of its
// events.
func TestCloseSendsWhatIsQueued(t *testing.T) {
	f := newFixture(t)
	s, err := Listen(f.config())
	if err != nil {
		t.Fatal(err)
	}
	v := view(t, s, "")
	// More than a connection takes at once, so some still wait when Close starts.
	const events = 10
	data := encode(strings.Repeat("x", 4<<20))
	s.events.mu.Lock()
	for range events {
		s.events.send(s.docs[0], data)
	}
	s.events.mu.Unlock()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	n := 0
	for range v.events {
		n++
	}
	if want := 1 + events; n != want { // and the reload at the start
		t.Errorf("%d events, want %d", n, want)
	}
}

// TestCloseCutsOffAStalledViewer: a viewer that reads nothing can't keep the
// server from stopping.
func TestCloseCutsOffAStalledViewer(t *testing.T) {
	f := newFixture(t)
	s, err := Listen(f.config())
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(s.EventsURL())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	for range 4 { // more than the buffers of a connection hold
		s.events.publish(s.docs[0], strings.Repeat("x", 8<<20))
	}
	start := time.Now()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > drainTimeout+4*time.Second {
		t.Errorf("Close took %s", took)
	}
}

func TestEventsOfOneFileAndRefusals(t *testing.T) {
	f, other := newFixture(t), newFixture(t)
	cfg := f.config()
	cfg.Files = []string{f.path, other.path}
	s := f.serve(cfg)
	all, one := view(t, s, ""), view(t, s, "&file="+url.QueryEscape(other.path))
	all.expect(f.reload("0"), other.reload("0"))
	one.expect(other.reload("0"))
	f.mustRun("px 1,1 ink\n", engine.Options{})
	other.runtime = f.runtime // where this server listens
	other.mustRun("px 1,1 ink\n", engine.Options{})
	if got := one.next().data; !strings.Contains(got, other.name()) {
		t.Errorf("?file= let through %s", got)
	}
	if !strings.HasPrefix(s.EventsURL(), "http://127.0.0.1:") {
		t.Errorf("events at %s", s.EventsURL())
	}

	port := s.Base()[strings.LastIndex(s.Base(), ":")+1:]
	for _, c := range []struct {
		method, url, host string
		status            int
	}{
		{"GET", s.EventsURL() + "&file=nope.pxo", "", 404},
		{"GET", s.EventsURL(), "evil.example:" + port, 403},
		{"POST", s.EventsURL(), "", 405},
		{"GET", s.Base() + eventsPath, "", 401},
		{"GET", s.Base() + eventsPath + "?token=wrong", "", 401},
	} {
		req, err := http.NewRequest(c.method, c.url, nil)
		if err != nil {
			t.Fatal(err)
		}
		if c.host != "" {
			req.Host = c.host
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != c.status {
			t.Errorf("%s %s (Host %q): %d, want %d", c.method, c.url, c.host, resp.StatusCode, c.status)
		}
	}
}

// A viewer that reads nothing is dropped, and never holds up a publisher.
func TestSlowSubscriberIsDropped(t *testing.T) {
	d := &served{File: "a.pxo"}
	for _, c := range []struct {
		name  string
		event string
		max   int
	}{
		{"too many", "x", queueEvents + 2},
		{"too large", strings.Repeat("x", queueBytes/4), 5},
	} {
		var h hub
		s := h.subscribe(d, []*served{d})
		for range c.max {
			h.publish(d, c.event)
		}
		if h.watched(d) {
			t.Errorf("%s: still subscribed", c.name)
		}
		var got []int
		for data := range s.events {
			got = append(got, len(data))
		}
		if len(got) >= c.max+1 || !slices.Contains(got, len(c.event)+2) {
			t.Errorf("%s: %d events queued", c.name, len(got))
		}
	}
	// One event over the limit still reaches a viewer that keeps up.
	var h hub
	s := h.subscribe(d, nil)
	h.publish(d, strings.Repeat("x", queueBytes+1))
	if !h.watched(d) || len(<-s.events) <= queueBytes {
		t.Error("a large event was not delivered")
	}
}

// TestOutsideEditDuringAPacedRun: the run fails, the edit stays, and viewers
// are told to read the file again.
func TestOutsideEditDuringAPacedRun(t *testing.T) {
	f := newFixture(t)
	s := f.serve(f.config())
	v := view(t, s, "")
	v.expect(f.reload("0"))
	edited := strings.Replace(f.read(), "rev = 0", "rev = 7", 1)
	done := make(chan error, 1)
	go func() {
		_, err := f.run(f.client(), "px 1,1 ink\npx 2,1 ink\n", engine.Options{Pace: 200 * time.Millisecond})
		done <- err
	}()
	v.next() // the first stroke: the run has read the file
	if err := os.WriteFile(f.path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	wantCode(t, <-done, errs.RevConflict)
	if f.read() != edited {
		t.Error("the outside edit was overwritten")
	}
	v.next() // the second stroke
	for got := v.next().data; !strings.Contains(got, `"rev":7`); got = v.next().data {
		if !strings.Contains(got, `"type":"reload"`) {
			t.Fatalf("event %s", got)
		}
	}
}

// TestServedThroughALink: a client that uses the other name of the file writes
// to the same file.
func TestServedThroughALink(t *testing.T) {
	f := newFixture(t)
	target := f.path
	link := filepath.Join(t.TempDir(), "link.pxo")
	if err := os.Symlink(target, link); err != nil {
		t.Skip("no symbolic links here:", err)
	}
	for _, served := range []string{target, link} {
		f.path = served
		s := f.serve(f.config())
		for _, name := range []string{target, link} {
			f.path = name
			f.mustApply(f.client(), "shift 1,0")
			f.mustApply(f.client(), "rect 0,0 8,8 ink")
			f.mustApply(f.client(), "clear")
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link is gone: %v, %v", fi, err)
	}
	f.path = target
	if !strings.Contains(f.read(), "rev = 8") {
		t.Errorf("the file missed a change:\n%s", f.read())
	}
}
