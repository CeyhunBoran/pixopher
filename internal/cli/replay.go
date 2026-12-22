package cli

import (
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/render"
	"github.com/CeyhunBoran/pixopher/internal/tui"
)

// replay plays the history log in the terminal viewer, rebuilt from the
// log's deltas. It works on the history log rather than through an op's
// Apply, so it is not a registry op.
var replaySpec = ops.Spec{
	Name:    "replay",
	Group:   "history",
	Summary: "Play the document's history in the terminal, step by step",
	Args: []ops.ArgSpec{
		{Name: "from", Kind: ops.KindInt, Flag: true, Help: "the first rev (default: the oldest the log reaches)"},
		{Name: "to", Kind: ops.KindInt, Flag: true, Help: "the last rev (default: the document's)"},
		{Name: "speed", Kind: ops.KindString, Flag: true, Default: "1x",
			Help: "how fast: 1x shows each step for half a second, 2x for a quarter; 0.1x to 100x"},
		{Name: "mode", Kind: ops.KindEnum, Flag: true, Enum: []string{"auto", "halfblock", "kitty", "ascii"}, Default: "auto",
			Help: "how to draw, as for watch"},
	},
	Examples: []string{"replay", "replay --from 12 --speed 4x", "replay hero.pxo --mode ascii"},
}

// Replay speeds.
const (
	minSpeed = 0.1
	maxSpeed = 100
)

func newReplayCmd(st *state) *cobra.Command {
	cmd := historyCmd(st, replaySpec, []ops.ArgSpec{fileFlag}, func(cmd *cobra.Command, args, _ ops.Args, path string) error {
		every, err := replayEvery(args.String("speed"))
		if err != nil {
			return err
		}
		m, g, note, err := st.watchMode(args.String("mode"))
		if err != nil {
			return err
		}
		d, chain, err := st.cfg.backend.History(path)
		if err != nil {
			return err
		}
		from, to := chain.Oldest(d.Rev), d.Rev
		for _, f := range []struct {
			name string
			to   *int
		}{{"from", &from}, {"to", &to}} {
			if !args.Has(f.name) {
				continue
			}
			n := args.Int(f.name)
			if n < 0 || n > d.Rev {
				return errs.New(errs.OutOfBounds, "--%s %d is not in 0..%d", f.name, n, d.Rev).
					WithHint("the document is at rev %d", d.Rev).WithArg(f.name)
			}
			*f.to = n
		}
		if from > to {
			return errs.New(errs.Usage, "--from %d is after --to %d", from, to).WithArg("from")
		}
		if oldest := chain.Oldest(d.Rev); from < oldest {
			return errs.New(errs.NoHistory, "the history log can't reach rev %d", from).
				WithHint("the oldest rev it reaches is %d", oldest).WithArg("from")
		}
		if !st.cfg.isTerminal(cmd.OutOrStdout()) {
			return errs.New(errs.Usage, "replay needs a terminal, but stdout is not one").
				WithHint("to see the history as a file use `pxo export --timelapse out.gif`")
		}
		p, err := tui.NewPlayer(d, chain, from, to, every)
		if err != nil {
			return err
		}
		v := tui.New(filepath.Base(path)+" (replay)", p.Start(), m, render.BgChecker).WithGraphics(g)
		if note != "" {
			v = v.WithNotice(note, st.cfg.now().Add(noticeFor))
		}
		return st.cfg.replay(v, p)
	})
	cmd.Use = "replay [doc.pxo]"
	cmd.Long += "\n\nThe viewer is the one of `watch`, with the same keys; it never writes. Each step's pixels\n" +
		"flash and the bar under the canvas captions it. The replay stops at the last rev; q quits."
	return cmd
}

// replayEvery reads --speed, such as 2x, 0.5x or 3, as how long each step
// shows.
func replayEvery(speed string) (time.Duration, error) {
	f, err := strconv.ParseFloat(strings.TrimSuffix(speed, "x"), 64)
	if err != nil || f < minSpeed || f > maxSpeed {
		return 0, errs.New(errs.Usage, "bad --speed %q", speed).
			WithHint("a speed from 0.1x to 100x, such as 2x").WithArg("speed")
	}
	return time.Duration(float64(tui.ReplayStep) / f), nil
}
