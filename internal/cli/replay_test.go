package cli

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeyhunBoran/pixopher/internal/tui"
)

// replayRun runs `replay` with a stubbed terminal. It returns the model and
// player handed to the viewer, or nils when it never got that far.
func replayRun(t *testing.T, isTTY bool, args ...string) (code int, shown *tui.Model, p *tui.Player, stderr string) {
	t.Helper()
	cfg := testConfigWith(nil)
	cfg.isTerminal = func(io.Writer) bool { return isTTY }
	cfg.replay = func(m tui.Model, pl *tui.Player) error { shown, p = &m, pl; return nil }
	var out, errOut bytes.Buffer
	code = execute(BuildInfo{}, cfg, append([]string{"replay"}, args...), &out, &errOut)
	return code, shown, p, errOut.String()
}

// TestReplay: replay hands the viewer the document at --from and a player
// that sends each later rev up to --to, with the log up to it for the
// caption bar (D156). The flags' errors come before the terminal check.
func TestReplay(t *testing.T) {
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: testConfigWith(nil).ops}
	s.sh("new hero.pxo --size 8x8")
	s.sh("px 0,0 ink -m one")
	s.sh("px 1,0 ink -m two")
	s.sh("checkpoint both")
	s.sh("px 2,0 ink -m three")

	code, shown, p, stderr := replayRun(t, true, "--from", "1", "--to", "3", "--speed", "4x", "--mode", "ascii")
	if code != 0 || shown == nil {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if got := header(t, shown); !strings.HasPrefix(got, "hero.pxo (replay)  8x8  rev 1") {
		t.Errorf("header %q", got)
	}
	if p.Every() != 125*time.Millisecond {
		t.Errorf("every = %v", p.Every())
	}
	var msgs []tui.DocMsg
	p.Run(context.Background(), func(m tea.Msg) { msgs = append(msgs, m.(tui.DocMsg)) })
	if len(msgs) != 3 {
		t.Fatalf("%d messages", len(msgs))
	}
	for i, m := range msgs {
		if m.Doc.Rev != 1+i || len(m.Log) != 1+i || m.Log[len(m.Log)-1].Rev != 1+i {
			t.Errorf("message %d: rev %d, log of %d", i, m.Doc.Rev, len(m.Log))
		}
	}
	if msgs[0].Doc == msgs[1].Doc {
		t.Error("the messages share a document")
	}
	if msgs[2].Log[2].Name != "both" {
		t.Errorf("the last entry is %+v", msgs[2].Log[2])
	}

	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--speed", "fast"}, "error[usage]: bad --speed"},
		{[]string{"--speed", "1000x"}, "error[usage]: bad --speed"},
		{[]string{"--from", "9"}, "error[out_of_bounds]: --from 9"},
		{[]string{"--from", "3", "--to", "2"}, "error[usage]: --from 3 is after --to 2"},
		{[]string{"--mode", "sixel"}, "error[usage]: bad mode"},
	} {
		if code, shown, _, stderr := replayRun(t, true, c.args...); code == 0 || shown != nil || !strings.HasPrefix(stderr, c.want) {
			t.Errorf("%v: exit %d, %q", c.args, code, stderr)
		}
	}
	if code, _, _, stderr := replayRun(t, false); code == 0 || !strings.Contains(stderr, "needs a terminal") {
		t.Errorf("without a terminal: exit %d, %q", code, stderr)
	}
	for _, args := range [][]string{{"-f", "hero.pxo", "--speed", "0.5"}, {"hero.pxo"}} {
		if code, shown, _, stderr := replayRun(t, true, args...); code != 0 || shown == nil {
			t.Errorf("%v: exit %d, %q", args, code, stderr)
		}
	}
}
