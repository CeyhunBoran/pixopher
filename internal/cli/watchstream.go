package cli

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/server"
	"github.com/CeyhunBoran/pixopher/internal/tui"
)

// serverRetry is how often watch looks for a server while it follows none,
// so a `serve` started after the viewer is picked up. With no server a look
// is a couple of failed file lookups.
const serverRetry = time.Second

// queuedEvents is how many events wait between the stream and the viewer.
// A viewer that falls further behind holds up the stream, and the server
// drops it in the end; it then connects again and starts with a reload.
const queuedEvents = 1024

// liveStream follows the event stream of the server of path, whenever one
// answers for it: op events become strokes on the canvas, and tx and reload
// events ask for the file to be read again.
func liveStream(c *server.Client, path string) tui.Stream {
	return func(ctx context.Context, send func(tea.Msg), kick func()) {
		var link tui.LinkMsg
		tell := func(l tui.LinkMsg) {
			if l != link {
				link = l
				send(l)
			}
		}
		for {
			url, err := c.Events(path)
			switch {
			case url != "":
				events := make(chan server.Event, queuedEvents)
				done := make(chan struct{})
				go func() {
					defer close(done)
					forward(events, send, kick)
				}()
				_ = server.Stream(ctx, url, func() { tell(tui.LinkMsg{Served: true}) }, func(e server.Event) {
					events <- e
				})
				close(events)
				<-done
				// The server is gone, or the viewer quits: strokes of a run
				// it was in the middle of are taken back by a read.
				send(tui.SettleMsg{})
				kick()
				tell(tui.LinkMsg{})
			default:
				tell(tui.LinkMsg{Stale: err != nil})
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(serverRetry):
			}
		}
	}
}

// forward hands the events to the viewer in order. The op events that are
// waiting go as one message, so a burst costs one redraw; a tx or reload
// settles the strokes and asks for a read.
func forward(events <-chan server.Event, send func(tea.Msg), kick func()) {
	var strokes tui.StrokesMsg
	flush := func() {
		if len(strokes) > 0 {
			send(strokes)
			strokes = nil
		}
	}
	for e := range events {
		if e.Type == server.EventOp {
			strokes = append(strokes, strokeOf(e))
		} else {
			flush()
			send(tui.SettleMsg{})
			kick()
		}
		if len(events) == 0 {
			flush()
		}
	}
	flush()
}

// strokeOf is the stroke of an op event. A color that can't be read leaves
// its key out, so its pixels show once the file is read.
func strokeOf(e server.Event) tui.Stroke {
	s := tui.Stroke{Rev: e.Rev, Op: e.Op, Size: e.Size, Layer: e.Layer, Colors: map[string]doc.RGBA{}}
	if e.Frame != nil {
		s.Frame = *e.Frame
	}
	for k, hex := range e.Colors {
		if c, err := color.ParseHex(hex); err == nil {
			s.Colors[k] = c
		}
	}
	for _, p := range e.Pixels {
		s.Pixels = append(s.Pixels, tui.StrokePixel{X: p.X, Y: p.Y, Key: p.Key})
	}
	return s
}
