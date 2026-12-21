package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/server"
)

// newServeCmd is `serve [files...]`, the daemon that keeps documents parsed
// and takes the changes other commands forward to it.
func newServeCmd(info BuildInfo, st *state) *cobra.Command {
	var (
		port     int
		open     bool
		readOnly bool
	)
	cmd := &cobra.Command{
		Use:   "serve [files...]",
		Short: "Keep documents in memory and apply the changes forwarded to them",
		Long: "Keep documents in memory and apply the changes forwarded to them, until interrupted.\n" +
			"Commands on a served document find the server by themselves; --no-server turns that off.\n" +
			"It also serves the web viewer on 127.0.0.1 (--port, default 7777) and prints its address, which holds the token the page needs.\n" +
			"Viewers subscribe to the events URL it prints (Server-Sent Events).\n" +
			"With no files, the document is resolved as for any command.",
		Example: "  pxo serve hero.pxo\n  pxo serve sprites/*.pxo --open\n  pxo serve hero.pxo --port 0 --read-only",
		RunE: func(cmd *cobra.Command, files []string) error {
			if port < 0 || port > 65535 {
				return errs.New(errs.Usage, "port must be 0..65535, not %d", port).
					WithHint("0 picks a free port").WithArg("port")
			}
			if len(files) == 0 {
				path, err := engine.ResolveFile("", st.cfg.getenv("PIXOPHER_FILE"))
				if err != nil {
					return err
				}
				files = []string{path}
			}
			// Signals are caught before anything listens, so one that comes
			// early still cleans up.
			parent := cmd.Context()
			if parent == nil {
				parent = context.Background()
			}
			ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
			defer stop()
			srv, err := server.Listen(server.Config{
				Files: files, Getenv: st.cfg.getenv, Build: info.String(), Registry: st.cfg.ops,
				Port: port, FreeIfBusy: !cmd.Flags().Changed("port"), ReadOnly: readOnly,
				Warn: warnTo(cmd.ErrOrStderr()),
			})
			if err != nil {
				return err
			}
			if err := st.printServing(cmd, srv.Addresses(), srv.EventsURL(), srv.ViewerURL()); err != nil {
				_ = srv.Close()
				return err
			}
			if open && st.cfg.open != nil {
				// The address is printed, so a browser that can't be started
				// is a warning, not a reason to stop serving.
				if err := st.cfg.open(srv.ViewerURL()); err != nil {
					_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: could not open a browser: %v\n", err)
				}
			}
			if st.cfg.serving != nil {
				st.cfg.serving()
			}
			<-ctx.Done()
			return srv.Close()
		},
	}
	cmd.Flags().IntVar(&port, "port", 7777, "port of the web viewer on 127.0.0.1; 0 picks a free one (a busy default is replaced by a free port)")
	cmd.Flags().BoolVar(&open, "open", false, "open the web viewer in the default browser")
	cmd.Flags().BoolVar(&readOnly, "read-only", false, "turn off the viewer's undo and redo")
	return cmd
}

// warnTo writes each warning of the server to w as its own line, one at a
// time, as they may come from several documents at once.
func warnTo(w io.Writer) func(string) {
	var mu sync.Mutex
	return func(msg string) {
		mu.Lock()
		defer mu.Unlock()
		_, _ = fmt.Fprintf(w, "warning: %s\n", msg)
	}
}

// printServing says what is served and where the events and the viewer are:
// one line per document and one for each, or with --json one line for all.
func (st *state) printServing(cmd *cobra.Command, addrs []server.Address, events, viewer string) error {
	if st.jsonOn(cmd, nil) {
		return writeJSON(cmd.OutOrStdout(), struct {
			OK      bool             `json:"ok"`
			Serving []server.Address `json:"serving"`
			Events  string           `json:"events"`
			Viewer  string           `json:"viewer"`
		}{true, addrs, events, viewer})
	}
	var b strings.Builder
	for _, a := range addrs {
		fmt.Fprintf(&b, "serving %s on %s:%s\n", a.File, a.Network, a.Address)
	}
	fmt.Fprintf(&b, "events on %s\n", events)
	fmt.Fprintf(&b, "viewer on %s\n", viewer)
	if _, err := fmt.Fprint(cmd.OutOrStdout(), b.String()); err != nil {
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	return nil
}
