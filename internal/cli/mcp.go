package cli

import (
	"context"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/mcp"
)

// newMCPCmd is `mcp [--root dir]`, the MCP server on stdin and stdout.
func newMCPCmd(info BuildInfo, st *state) *cobra.Command {
	var dir string
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Let an agent application draw through MCP tools, over stdin and stdout",
		Long: "Run a Model Context Protocol server over stdin and stdout, for agent applications that start it themselves.\n" +
			"It opens and writes only files inside --root, and paths are relative to it.\n" +
			"When `pxo serve` serves a document, viewers see each change live.",
		Example: "  pxo mcp --root ~/art",
		Args:    positionals(),
	}
	cmd.Flags().StringVar(&dir, "root", "", "directory that all files must be in (default: the working directory)")
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		if dir == "" {
			if cmd.Flags().Changed("root") {
				return errs.New(errs.Usage, "--root needs a directory").WithArg("root")
			}
			wd, err := os.Getwd()
			if err != nil {
				return &errs.Error{Code: errs.IO, Message: err.Error()}
			}
			// Applications often start servers in /, which would allow
			// every file there is.
			if filepath.Dir(wd) == wd {
				return errs.New(errs.Usage, "the working directory is %s, so every file would be allowed", wd).
					WithHint("say which directory to work in with --root <dir>").WithArg("root")
			}
			dir = wd
		}
		srv, err := mcp.New(mcp.Config{
			Ops: st.cfg.ops, Backend: st.cfg.backend, Author: st.cfg.getenv("PIXOPHER_AUTHOR"),
			Version: info.Version, Now: st.cfg.now, Root: dir,
		})
		if err != nil {
			return err
		}
		if err := os.Chdir(dir); err != nil {
			return errs.New(errs.IO, "can't work in %s: %v", dir, err).WithArg("root")
		}
		parent := cmd.Context()
		if parent == nil {
			parent = context.Background()
		}
		ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
		defer stop()
		return srv.Run(ctx, cmd.InOrStdin(), cmd.OutOrStdout())
	}
	return cmd
}
