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
			"Modes: halfblock draws two pixels per cell in truecolor. ascii draws the palette keys like\n" +
			"`show`, for terminals without color. auto is halfblock, or ascii when NO_COLOR is set or\n" +
			"TERM is dumb.",
		Example: "  pxo watch hero.pxo\n  pxo watch --mode ascii",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 1 {
				return errs.New(errs.Usage, "unexpected argument %q", args[1])
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			m, err := st.watchMode(mode)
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
			return st.cfg.watch(tui.New(filepath.Base(path), d, m, render.BgChecker), path, st.cfg.backend)
		},
	}
	cmd.Flags().StringVar(&mode, "mode", "auto", "how to draw: auto, halfblock or ascii")
	cmd.Flags().StringVarP(&file, "file", "f", "", "the document (default: see `pxo use`)")
	return cmd
}

// watchMode turns --mode into the mode to draw with.
func (st *state) watchMode(flag string) (tui.Mode, error) {
	switch flag {
	case "halfblock":
		return tui.Halfblock, nil
	case "ascii":
		return tui.ASCII, nil
	case "auto":
		if st.cfg.getenv("NO_COLOR") != "" || st.cfg.getenv("TERM") == "dumb" {
			return tui.ASCII, nil
		}
		return tui.Halfblock, nil
	case "kitty", "sixel":
		return 0, errs.New(errs.Usage, "--mode %s is not available yet", flag).
			WithHint("use halfblock or ascii").WithArg("mode")
	}
	return 0, errs.New(errs.Usage, "unknown --mode %q", flag).
		WithHint("use auto, halfblock or ascii").WithArg("mode")
}

// isTerminal reports whether w is a terminal.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}
