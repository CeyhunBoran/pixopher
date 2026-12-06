package cli

import (
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/render"
	"github.com/CeyhunBoran/pixopher/internal/tui"
)

// newWatchCmd is `watch [file]`, the terminal viewer. It edits no document,
// so it is a plain command rather than an op (D35).
func newWatchCmd(st *state) *cobra.Command {
	var mode, file string
	cmd := &cobra.Command{
		Use:   "watch [file]",
		Short: "Show the document in the terminal",
		Long: "Show the document in the terminal, fitted to the window, and follow it: the view updates\n" +
			"within a moment of every change from another process. The pixels of the newest step flash,\n" +
			"and the bar under the canvas says who drew it and what they said (from the history log).\n" +
			"Keys: + and - zoom, f fits the window again, h j k l or the arrow keys pan, b cycles the\n" +
			"background (checkerboard, dark, light) behind transparent pixels, q quits.\n\n" +
			"Modes: halfblock draws two pixels per cell in truecolor. kitty draws real pixels with the\n" +
			"kitty graphics protocol (kitty and Ghostty). ascii draws the palette keys like `show`, for\n" +
			"terminals without color. auto is ascii when NO_COLOR is set or TERM is dumb, halfblock\n" +
			"inside tmux, and otherwise asks the terminal and uses kitty where it can, halfblock where\n" +
			"it can't. In tmux, --mode kitty needs `set -g allow-passthrough on`.",
		Example: "  pxo watch hero.pxo\n  pxo watch --mode ascii\n  pxo watch --mode kitty",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 1 {
				return errs.New(errs.Usage, "unexpected argument %q", args[1])
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			m, g, err := st.watchMode(mode)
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
			v := tui.New(filepath.Base(path), d, m, render.BgChecker).WithGraphics(g)
			return st.cfg.watch(v, path, st.cfg.backend)
		},
	}
	cmd.Flags().StringVar(&mode, "mode", "auto", "how to draw: auto, halfblock, kitty or ascii")
	cmd.Flags().StringVarP(&file, "file", "f", "", "the document (default: see `pxo use`)")
	return cmd
}

// watchMode turns --mode into the mode to draw with, and how to use kitty
// graphics (D74, D95).
func (st *state) watchMode(flag string) (tui.Mode, tui.Graphics, error) {
	tmux := st.cfg.getenv("TMUX") != ""
	switch flag {
	case "halfblock":
		return tui.Halfblock, tui.Graphics{}, nil
	case "ascii":
		return tui.ASCII, tui.Graphics{}, nil
	case "kitty":
		return tui.Kitty, tui.Graphics{Tmux: tmux}, nil
	case "auto":
		switch {
		case st.cfg.getenv("NO_COLOR") != "" || st.cfg.getenv("TERM") == "dumb":
			return tui.ASCII, tui.Graphics{}, nil
		case tmux:
			// Capability queries through tmux are unreliable, and a failed
			// graphics mode leaves stale or missing images (D74).
			return tui.Halfblock, tui.Graphics{}, nil
		}
		return tui.Halfblock, tui.Graphics{Probe: true, Hint: st.kittyHint()}, nil
	case "sixel":
		return 0, tui.Graphics{}, errs.New(errs.Usage, "--mode sixel is not available yet").
			WithHint("use halfblock, kitty or ascii").WithArg("mode")
	}
	return 0, tui.Graphics{}, errs.New(errs.Usage, "unknown --mode %q", flag).
		WithHint("use auto, halfblock, kitty or ascii").WithArg("mode")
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
