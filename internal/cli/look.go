package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/CeyhunBoran/pixopher/internal/command"
	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

func newLookCmd(st *state) *cobra.Command {
	return historyCmd(st, command.LookSpec, []ops.ArgSpec{command.FileFlag, command.JSONFlag}, st.runLook)
}

func (st *state) runLook(cmd *cobra.Command, args, _ ops.Args, path string) error {
	sheet, err := command.Look(st.cfg.backend, st.cfg.ops, path, command.ReadFile, args)
	if err != nil {
		return st.report(cmd, engine.Result{}, err)
	}
	res := &sheet.Result
	res.Path = command.LookFile
	if args.Has("out") {
		res.Path = args.String("out")
	}
	if _, err := command.WriteFiles([]command.File{{Path: res.Path, Data: sheet.PNG}}); err != nil {
		return err
	}
	sheet.Seen(path)
	if *st.json {
		return writeJSON(cmd.OutOrStdout(), res)
	}
	for _, w := range res.Warnings {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", w)
	}
	text := res.Path + "\n"
	if sheet.Report != nil {
		text += sheet.Report.Text()
	}
	if _, err := io.WriteString(cmd.OutOrStdout(), text); err != nil {
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	return nil
}
