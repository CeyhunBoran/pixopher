package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// Event is one event of the stream, as a viewer reads it: the fields of
// every type of docs/live-view.md#event-model, of which each type fills
// its own.
type Event struct {
	Type   string            `json:"type"` // op, tx or reload
	File   string            `json:"file"`
	Rev    int               `json:"rev"`
	Op     string            `json:"op,omitempty"`
	Size   [2]int            `json:"size"`
	Layer  string            `json:"layer,omitempty"`
	Frame  *int              `json:"frame,omitempty"`
	Pixels []EventPixel      `json:"pixels,omitempty"`
	Colors map[string]string `json:"colors,omitempty"`
}

// The types of Event.
const (
	EventOp     = typeOp
	EventTx     = typeTx
	EventReload = typeReload
)

// EventPixel is one [x, y, key] of an op event.
type EventPixel struct {
	X, Y int
	Key  string
}

// UnmarshalJSON reads the [x, y, key] array.
func (p *EventPixel) UnmarshalJSON(data []byte) error {
	var a [3]json.RawMessage
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	if err := json.Unmarshal(a[0], &p.X); err != nil {
		return err
	}
	if err := json.Unmarshal(a[1], &p.Y); err != nil {
		return err
	}
	return json.Unmarshal(a[2], &p.Key)
}

// streamClient reads the stream: no timeout, since a stream is open for as
// long as the viewer is, and no proxy, since the address is the loopback.
var streamClient = &http.Client{Transport: &http.Transport{Proxy: nil}}

// Stream reads the event stream at url (as Client.Events returns it) and
// calls fn with each event, in order, until ctx is done or the server ends
// the stream. connected is called once the server has accepted the
// request, before the first event. It returns nil when the stream ended,
// and an error when it could not be opened or a message could not be read.
func Stream(ctx context.Context, url string, connected func(), fn func(Event)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := streamClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the event stream answered %s", resp.Status)
	}
	if connected != nil {
		connected()
	}
	r := bufio.NewReader(resp.Body)
	for {
		// No line limit: one op event holds every pixel a call wrote to a cel.
		line, err := r.ReadBytes('\n')
		if data, ok := bytes.CutPrefix(bytes.TrimSuffix(line, []byte("\n")), []byte("data: ")); ok && err == nil {
			var e Event
			if err := json.Unmarshal(data, &e); err != nil {
				return fmt.Errorf("a bad event: %w", err)
			}
			fn(e)
		}
		switch {
		case err == nil:
		// A server that stops cuts the stream short of its last chunk.
		case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF), ctx.Err() != nil:
			return nil
		default:
			return err
		}
	}
}
