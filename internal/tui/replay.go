package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// ReplayStep is how long a replay shows each step at a speed of 1x (D156).
const ReplayStep = 500 * time.Millisecond

// Player plays a document's history into the viewer: the document at each
// rev from a start to an end, one step every interval, rebuilt from the
// log's deltas (D151), with the log up to that rev for the caption bar.
type Player struct {
	w     *history.Walker
	log   []pxofile.Entry // the effective history, oldest first
	every time.Duration
}

// NewPlayer prepares a replay of d, the document c was built for, from rev
// from to rev to, showing each step for every.
func NewPlayer(d *doc.Doc, c history.Chain, from, to int, every time.Duration) (*Player, error) {
	w, err := history.Walk(d, c, from, to)
	if err != nil {
		return nil, err
	}
	return &Player{w: w, log: c.Entries, every: every}, nil
}

// Start is the document the replay starts from. The player owns it.
func (p *Player) Start() *doc.Doc { return p.w.Doc }

// Every is how long each step shows.
func (p *Player) Every() time.Duration { return p.every }

// Run sends the start, then each later rev one interval apart, until the
// last rev or until ctx is done. Each message holds a copy of the document,
// which the viewer keeps. A step that can't be rebuilt ends the replay with
// an ErrMsg.
func (p *Player) Run(ctx context.Context, send func(tea.Msg)) {
	send(p.msg())
	t := time.NewTicker(p.every)
	defer t.Stop()
	for {
		if _, ok := p.w.Next(); !ok {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if _, err := p.w.Step(nil); err != nil {
			send(ErrMsg{Err: err})
			return
		}
		send(p.msg())
	}
}

// msg is the document where the walk is, with the log up to its rev. Its
// time is that of the newest entry, so the caption bar reads the step as
// just drawn.
func (p *Player) msg() DocMsg {
	d := p.w.Doc.Clone()
	n := 0
	for n < len(p.log) && p.log[n].Rev <= d.Rev {
		n++
	}
	m := DocMsg{Doc: d, Log: p.log[:n:n], At: time.Now()}
	if n > 0 {
		if at, err := time.Parse(time.RFC3339, p.log[n-1].TS); err == nil {
			m.At = at
		}
	}
	return m
}
