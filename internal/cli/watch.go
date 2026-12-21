package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/render"
	"github.com/CeyhunBoran/pixopher/internal/server"
	"github.com/CeyhunBoran/pixopher/internal/tui"
)

// newWatchCmd is `watch [file]`, the terminal viewer. It edits no document,
// so it is a plain command rather than an op.
func newWatchCmd(st *state) *cobra.Command {
	var mode, file, poll string
	var readOnly, noStream bool
	cmd := &cobra.Command{
		Use:   "watch [file]",
		Short: "Show the document in the terminal",
		Long: "Show the document in the terminal, fitted to the window, and follow it: the view updates\n" +
			"within a moment of every change from another process. The pixels of the newest step flash,\n" +
			"and the bar under the canvas says who drew it and what they said (from the history log).\n" +
			"Keys: + and - zoom, f fits the window again, h j k l or the arrow keys pan, b cycles the\n" +
			"background (checkerboard, dark, light) behind transparent pixels, q quits.\n\n" +
			"u undoes the latest transaction by anyone, and U redoes what u undid. They are the only\n" +
			"keys that write, they act as author `viewer`, and --read-only turns them off. An undo that\n" +
			"would overwrite later changes fails and says so; use `pxo undo --force` for those.\n\n" +
			"Modes: halfblock draws two pixels per cell in truecolor. kitty draws real pixels with the\n" +
			"kitty graphics protocol (kitty and Ghostty). ascii draws the palette keys like `show`, for\n" +
			"terminals without color. auto is ascii when NO_COLOR is set or TERM is dumb, halfblock\n" +
			"inside tmux, and otherwise asks the terminal and uses kitty where it can, halfblock where\n" +
			"it can't. In tmux, --mode kitty needs `set -g allow-passthrough on`; without it the viewer\n" +
			"uses halfblock and says why.\n\n" +
			"The view follows change events from the file system. Some network and container mounts\n" +
			"deliver none, and the view then never updates; --poll 2s also re-reads the document every\n" +
			"2 seconds there. It is off by default.\n\n" +
			"When `pxo serve` serves the document, the viewer also follows the server's events: the\n" +
			"strokes of a command show as it draws them, one by one with `run --pace`, and the header\n" +
			"says served. A server started later is found within a second. --no-stream follows the\n" +
			"file only, so paced runs don't wait for this viewer; u and U still go through the server.",
		Example: "  pxo watch hero.pxo\n  pxo watch --mode ascii\n  pxo watch --mode kitty\n  pxo watch --poll 2s",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 1 {
				return errs.New(errs.Usage, "unexpected argument %q", args[1])
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			m, g, note, err := st.watchMode(mode)
			if err != nil {
				return err
			}
			every, err := pollInterval(cmd, poll)
			if err != nil {
				return err
			}
			if len(args) == 1 {
				if file != "" {
					return errs.New(errs.Usage, "the document is given twice: -f %s and %s", file, args[0]).WithArg("file")
				}
				file = args[0]
			}
			path, err := engine.ResolveFile(file, st.cfg.getenv("PIXOPHER_FILE"))
			if err != nil {
				return err
			}
			d, err := st.cfg.backend.Load(path)
			if err != nil {
				return err
			}
			if !st.cfg.isTerminal(cmd.OutOrStdout()) {
				return errs.New(errs.Usage, "watch needs a terminal, but stdout is not one").
					WithHint("run it in a terminal pane; to see the document in text use `pxo show`")
			}
			v := tui.New(filepath.Base(path), d, m, render.BgChecker).WithGraphics(g).WithPoll(every)
			if note != "" {
				v = v.WithNotice(note, st.cfg.now().Add(noticeFor))
			}
			backend := st.cfg.backend
			if c, ok := backend.(*server.Client); ok && !noStream {
				v = v.WithStream(liveStream(c, path))
			}
			if !readOnly {
				v = v.WithUndo(st.viewerUndo(backend, path))
			}
			return st.cfg.watch(v, path, backend)
		},
	}
	cmd.Flags().StringVar(&mode, "mode", "auto", "how to draw: auto, halfblock, kitty or ascii")
	cmd.Flags().BoolVar(&readOnly, "read-only", false, "turn off u and U: the viewer then never writes")
	cmd.Flags().BoolVar(&noStream, "no-stream", false, "follow the file only, not a running serve daemon's events")
	cmd.Flags().StringVar(&poll, "poll", "", "also re-read on this interval, such as 2s, for mounts without change events")
	cmd.Flags().StringVarP(&file, "file", "f", "", "the document (default: see `pxo use`)")
	return cmd
}

// minPoll and maxPoll bound --poll. Below minPoll the reads cost
// more than they show: an event-less mount is the only reason to poll, and
// a second of lag there is fine. Above maxPoll the view looks stuck again.
const (
	minPoll = 100 * time.Millisecond
	maxPoll = time.Minute
)

// pollInterval turns --poll into how often the viewer re-reads: 0 when the
// flag is not given or is 0, otherwise a duration from minPoll to maxPoll.
func pollInterval(cmd *cobra.Command, flag string) (time.Duration, error) {
	if !cmd.Flags().Changed("poll") {
		return 0, nil
	}
	d, err := time.ParseDuration(flag)
	if err == nil && d == 0 {
		return 0, nil
	}
	if err != nil || d < minPoll || d > maxPoll {
		return 0, errs.New(errs.Usage, "bad poll interval %q", flag).
			WithHint("poll is a duration from 100ms to 1m, such as 2s, or 0 for off").WithArg("poll")
	}
	return d, nil
}

// viewerAuthor is who the viewer's undos and redos are written as. It
// is fixed rather than read from PIXOPHER_AUTHOR, which a shell may set to
// the name of the agent that is drawing.
const viewerAuthor = "viewer"

// viewerUndo is what u and U do: undo the newest transaction by anyone, so
// the person watching can take back what the agent drew, or redo what the
// viewer undid. It never forces: a conflict is shown, and `pxo undo --force`
// is the way past it.
func (st *state) viewerUndo(b engine.Backend, path string) tui.Undoer {
	return func(redo bool) (time.Time, error) {
		opt := engine.Options{Author: viewerAuthor, Now: st.cfg.now}
		_, err := b.Undo(path, history.Request{Redo: redo, N: 1, Any: !redo}, opt)
		return st.cfg.now(), err
	}
}

// watchMode turns --mode into the mode to draw with, and how to use kitty
// graphics. note says why the viewer draws otherwise than asked, or is "".
func (st *state) watchMode(flag string) (mode tui.Mode, g tui.Graphics, note string, err error) {
	tmux := st.cfg.getenv("TMUX") != ""
	switch flag {
	case "halfblock":
		return tui.Halfblock, tui.Graphics{}, "", nil
	case "ascii":
		return tui.ASCII, tui.Graphics{}, "", nil
	case "kitty":
		if tmux {
			if why := st.noPassthrough(); why != "" {
				return tui.Halfblock, tui.Graphics{}, why + ": using halfblock", nil
			}
		}
		return tui.Kitty, tui.Graphics{Tmux: tmux}, "", nil
	case "auto":
		switch {
		case st.cfg.getenv("NO_COLOR") != "" || st.cfg.getenv("TERM") == "dumb":
			return tui.ASCII, tui.Graphics{}, "", nil
		case tmux:
			// Capability queries through tmux are unreliable, and a failed
			// graphics mode leaves stale or missing images.
			return tui.Halfblock, tui.Graphics{}, "", nil
		}
		return tui.Halfblock, tui.Graphics{Probe: true, Hint: st.kittyHint()}, "", nil
	case "sixel":
		return 0, tui.Graphics{}, "", errs.New(errs.Usage, "--mode sixel is not available yet").
			WithHint("use halfblock, kitty or ascii").WithArg("mode")
	}
	return 0, tui.Graphics{}, "", errs.New(errs.Usage, "unknown --mode %q", flag).
		WithHint("use auto, halfblock, kitty or ascii").WithArg("mode")
}

// noticeFor is how long the caption bar says why the viewer draws
// otherwise than asked.
const noticeFor = 10 * time.Second

// errNoTmuxOption is a tmux that does not know the option asked for.
var errNoTmuxOption = errors.New("tmux has no such option")

// noPassthrough says why the tmux the viewer runs in keeps kitty graphics
// from reaching the terminal, or is "" when it lets them through. Kitty
// mode in tmux sends its images through tmux's passthrough; without it the
// canvas stays blank. A tmux that can't be asked is trusted, as --mode kitty
// trusts the terminal.
func (st *state) noPassthrough() string {
	if st.cfg.tmuxOption == nil {
		return ""
	}
	v, err := st.cfg.tmuxOption("allow-passthrough")
	switch {
	case errors.Is(err, errNoTmuxOption):
		return "this tmux has no allow-passthrough (3.3 and later have it)"
	case err == nil && strings.TrimSpace(v) == "off":
		return "tmux allow-passthrough is off"
	}
	return ""
}

// tmuxOption reads an option of the tmux pane the viewer runs in, as the
// pane sees it: its own value, else its window's, session's or the global
// one. A tmux that doesn't know the option is errNoTmuxOption.
func tmuxOption(name string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "tmux", "show-options", "-pAv", name)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil && strings.Contains(stderr.String(), "invalid option") {
		return "", errNoTmuxOption
	}
	return string(out), err
}

// kittyHint reports whether the environment names kitty or Ghostty, the
// terminals that show Unicode placeholders.
func (st *state) kittyHint() bool {
	switch st.cfg.getenv("TERM") {
	case "xterm-kitty", "xterm-ghostty":
		return true
	}
	return st.cfg.getenv("KITTY_WINDOW_ID") != "" || st.cfg.getenv("TERM_PROGRAM") == "ghostty"
}

// isTerminal reports whether w is a terminal.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}
