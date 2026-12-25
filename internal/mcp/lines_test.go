package mcp

import (
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// talk runs a server on what a client sends all at once, and returns its answers.
func talk(t *testing.T, sent ...string) []map[string]any {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	srv, err := New(Config{Ops: ops.Default, Backend: engine.Direct{}, Version: "test", Root: dir, Now: time.Now})
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	done := make(chan error, 1)
	go func() { done <- srv.Run(t.Context(), strings.NewReader(strings.Join(sent, "\n")), &out) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the server did not end with its input")
	}
	var answers []map[string]any
	for dec := json.NewDecoder(strings.NewReader(out.String())); ; {
		var m map[string]any
		if err := dec.Decode(&m); err == io.EOF {
			return answers
		} else if err != nil {
			t.Fatalf("%v in %q", err, out.String())
		}
		answers = append(answers, m)
	}
}

const (
	hello = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`
	ready = `{"jsonrpc":"2.0","method":"notifications/initialized"}`
)

func answerTo(answers []map[string]any, id any) map[string]any {
	for _, a := range answers {
		if a["id"] == id {
			return a
		}
	}
	return nil
}

// TestAnswersBeforeTheEnd: calls still running when the input ends are answered.
func TestAnswersBeforeTheEnd(t *testing.T) {
	answers := talk(t, hello, ready,
		`{"jsonrpc":"2.0","id":"new","method":"tools/call","params":{"name":"pixopher_new","arguments":{"file":"a.pxo","size":"8x8"}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"pixopher_look","arguments":{"file":"a.pxo"}}}`)
	for _, id := range []any{1.0, "new", 7.0} {
		if a := answerTo(answers, id); a == nil || a["result"] == nil {
			t.Errorf("no result for %v: %v", id, a)
		}
	}
}

// TestBadLines: each one is answered, and the session goes on.
func TestBadLines(t *testing.T) {
	for _, tt := range []struct {
		line string
		code float64
		id   any
	}{
		{`{bad json`, -32700, nil},
		{`5`, -32600, nil},
		{`null`, -32600, nil},
		{`"text"`, -32600, nil},
		{`{}`, -32600, nil},
		{`{"jsonrpc":"1.0","id":4,"method":"ping"}`, -32600, 4.0},
		{`{"jsonrpc":"2.0","id":{"a":1},"method":"ping"}`, -32600, nil},
		{`{"jsonrpc":"2.0","id":"x","method":5}`, -32600, "x"},
		{`[{"jsonrpc":"2.0","id":4,"method":"ping"}]`, -32600, nil},
		{`{"jsonrpc":"2.0","id":5,"method":"ping","params":"` + strings.Repeat("a", 17<<20) + `"}`, -32600, nil},
	} {
		name := tt.line[:min(len(tt.line), 60)]
		answers := talk(t, hello, tt.line, "", ready, `{"jsonrpc":"2.0","id":99,"method":"tools/list"}`)
		if len(answers) != 3 {
			t.Errorf("%s: %d answers, want 3", name, len(answers))
			continue
		}
		if a := answerTo(answers, 99.0); a == nil || a["result"] == nil {
			t.Errorf("%s: the next request got %v", name, a)
		}
		found := false
		for _, a := range answers {
			if e, ok := a["error"].(map[string]any); ok {
				found = e["code"] == tt.code && a["id"] == tt.id
			}
		}
		if !found {
			t.Errorf("%s: no error %v with id %v in %v", name, tt.code, tt.id, answers[0])
		}
	}
}

// TestStrayMessages that are well formed don't end or hang the session.
func TestStrayMessages(t *testing.T) {
	answers := talk(t, hello, ready,
		`{"jsonrpc":"2.0","id":50,"result":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/nope"}`,
		`{"jsonrpc":"2.0","id":3,"method":"nope"}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"pixopher_list","arguments":{}}}`,
		`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":4}}`,
		`{"jsonrpc":"2.0","id":99,"method":"tools/list"}`)
	if a := answerTo(answers, 99.0); a == nil || a["result"] == nil {
		t.Errorf("answers %v", answers)
	}
}
