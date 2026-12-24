package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CeyhunBoran/pixopher/internal/command"
	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

func newAutotileCmd(st *state) *cobra.Command {
	cmd := historyCmd(st, command.AutotileSpec, command.AutotileFlags, st.runAutotile)
	cmd.Use = strings.TrimPrefix(command.AutotileUsage, "tileset ")
	return cmd
}

func (st *state) runAutotile(cmd *cobra.Command, args, c ops.Args, path string) error {
	opt := engine.Options{DryRun: c.Bool("dry-run"), Force: c.Bool("force"), Now: st.cfg.now}
	res, err := command.Autotile(st.cfg.backend, path, args, opt)
	if err != nil {
		return st.report(cmd, engine.Result{}, err)
	}
	if *st.json {
		return writeJSON(cmd.OutOrStdout(), res)
	}
	for _, w := range res.Warnings {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", w)
	}
	if _, err := io.WriteString(cmd.OutOrStdout(), res.Text()); err != nil {
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	return nil
}
