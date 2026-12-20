package server

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// follow reads the stream at url into a channel until the test ends.
func follow(t *testing.T, url string) <-chan Event {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	connected, events := make(chan struct{}), make(chan Event, 100)
	done := make(chan error, 1)
	go func() {
		defer close(events)
		done <- Stream(ctx, url, func() { close(connected) }, func(e Event) { events <- e })
	}()
	t.Cleanup(func() {
		cancel()
		for range events {
		}
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	select {
	case <-connected:
	case err := <-done:
		t.Fatalf("the stream did not open: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("the stream did not open")
	}
	return events
}

func nextEvent(t *testing.T, events <-chan Event) Event {
	t.Helper()
	select {
	case e, ok := <-events:
		if !ok {
			t.Fatal("the stream ended")
		}
		return e
	case <-time.After(5 * time.Second):
		t.Fatal("no event")
		return Event{}
	}
}

func TestEventsRequestNamesTheStreamOfTheDocument(t *testing.T) {
	f := newFixture(t)
	other := filepath.Join(filepath.Dir(f.path), "b.pxo")
	if err := os.WriteFile(other, []byte(f.read()), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := f.config()
	cfg.Files = append(cfg.Files, other)
	s := f.serve(cfg)
	url, err := f.client().Events(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(url, s.EventsURL()+"&file=") {
		t.Fatalf("events %q, want the stream of %s", url, s.EventsURL())
	}
	events := follow(t, url)
	if e := nextEvent(t, events); e.Type != EventReload || e.File != f.path || e.Rev != 0 {
		t.Fatalf("first event %+v", e)
	}
	// The other document's change is not in this stream.
	if _, err := f.client().Apply(other, nil, engine.Options{}); err != nil {
		t.Fatal(err)
	}
	f.mustApply(f.client(), "rect 1,2 2,1 ink")
	e := nextEvent(t, events)
	want := []EventPixel{{1, 2, "o"}, {2, 2, "o"}}
	if e.Type != EventOp || e.File != f.path || e.Rev != 1 || e.Op != "rect 1,2,2,1 ink" || e.Size != [2]int{8, 8} ||
		e.Layer != "main" || e.Frame == nil || *e.Frame != 0 || e.Colors["o"] != "#1a1c2c" ||
		len(e.Pixels) != 2 || e.Pixels[0] != want[0] || e.Pixels[1] != want[1] {
		t.Fatalf("op event %+v", e)
	}
	if e := nextEvent(t, events); e.Type != EventTx || e.Rev != 1 {
		t.Fatalf("tx event %+v", e)
	}
}

func TestEventsWithoutAServerIsEmpty(t *testing.T) {
	f := newFixture(t)
	if url, err := f.client().Events(f.path); url != "" || err != nil {
		t.Fatalf("Events without a server: %q, %v", url, err)
	}
}

func TestEventsOfAnotherBuildIsRefused(t *testing.T) {
	f := newFixture(t)
	f.serve(f.config())
	c := f.client()
	c.Build = "newer"
	url, err := c.Events(f.path)
	wantCode(t, err, errs.ServerUnavailable)
	if url != "" {
		t.Fatalf("url %q", url)
	}
}

func TestEventsOverTCPNeedsThePortFileToken(t *testing.T) {
	f := newFixture(t)
	cfg := f.config()
	cfg.tcp = true
	s := f.serve(cfg)
	url, err := f.client().Events(f.path)
	if err != nil || !strings.HasPrefix(url, s.EventsURL()) {
		t.Fatalf("events %q, %v", url, err)
	}
	portFile := filepath.Join(f.runtime, program, key(f.path)+portExt)
	data, _ := json.Marshal(port{Address: s.Addresses()[0].Address, Token: "guess"})
	if err := os.WriteFile(portFile, data, 0o600); err != nil {
		t.Fatal(err)
	}
	url, err = f.client().Events(f.path)
	wantCode(t, err, errs.ServerUnavailable)
	if url != "" {
		t.Fatalf("a wrong token got %q", url)
	}
}

// A viewer that starts while a paced run holds the document is answered
// at once, not when the run ends.
func TestEventsAnswersDuringAPacedRun(t *testing.T) {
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
	start := time.Now()
	if _, err := f.client().Events(f.path); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > time.Second {
		t.Errorf("events took %v: it waited for the run", took)
	}
	select {
	case err := <-done:
		t.Errorf("the run finished (%v) before events was answered", err)
	default:
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestStreamEndsWithTheServer(t *testing.T) {
	f := newFixture(t)
	s, err := Listen(f.config())
	if err != nil {
		t.Fatal(err)
	}
	url, err := f.client().Events(f.path)
	if err != nil {
		t.Fatal(err)
	}
	ended := make(chan error)
	go func() { ended <- Stream(context.Background(), url, nil, func(Event) {}) }()
	time.Sleep(50 * time.Millisecond)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-ended:
		if err != nil {
			t.Fatalf("Stream: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the stream did not end")
	}
}

func TestStreamRefusesAWrongToken(t *testing.T) {
	f := newFixture(t)
	s := f.serve(f.config())
	err := Stream(context.Background(), s.Base()+"/events?token=guess", nil, func(Event) {})
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("Stream with a wrong token: %v", err)
	}
}
