package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/server"
)

// newServeCmd is `serve [files...]`, the daemon that keeps documents parsed
// and takes the changes other commands forward to it (D132, D133).
func newServeCmd(info BuildInfo, st *state) *cobra.Command {
	return &cobra.Command{
		Use:   "serve [files...]",
		Short: "Keep documents in memory and apply the changes forwarded to them",
		Long: "Keep documents in memory and apply the changes forwarded to them, until interrupted.\n" +
			"Commands on a served document find the server by themselves; --no-server turns that off.\n" +
			"Viewers subscribe to the events URL it prints (Server-Sent Events on 127.0.0.1).\n" +
			"With no files, the document is resolved as for any command.",
		Example: "  pxo serve hero.pxo\n  pxo serve sprites/*.pxo",
		RunE: func(cmd *cobra.Command, files []string) error {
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
			})
			if err != nil {
				return err
			}
			if err := st.printServing(cmd, srv.Addresses(), srv.EventsURL()); err != nil {
				_ = srv.Close()
				return err
			}
			if st.cfg.serving != nil {
				st.cfg.serving()
			}
			<-ctx.Done()
			return srv.Close()
		},
	}
}

// printServing says what is served and where the events are: one line per
// document and one for the events, or with --json one line for all.
func (st *state) printServing(cmd *cobra.Command, addrs []server.Address, events string) error {
	if st.jsonOn(cmd, nil) {
		return writeJSON(cmd.OutOrStdout(), struct {
			OK      bool             `json:"ok"`
			Serving []server.Address `json:"serving"`
			Events  string           `json:"events"`
		}{true, addrs, events})
	}
	var b strings.Builder
	for _, a := range addrs {
		fmt.Fprintf(&b, "serving %s on %s:%s\n", a.File, a.Network, a.Address)
	}
	fmt.Fprintf(&b, "events on %s\n", events)
	if _, err := fmt.Fprint(cmd.OutOrStdout(), b.String()); err != nil {
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	return nil
}
