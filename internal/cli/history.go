package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/CeyhunBoran/pixopher/internal/command"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/guide"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

func newHistoryCmds(st *state) []*cobra.Command {
	mutate := command.CommonFlags[string(guide.Change)]
	return []*cobra.Command{
		historyCmd(st, command.UndoSpec, mutate, func(cmd *cobra.Command, args, c ops.Args, path string) error {
			return st.runUndo(cmd, args, c, path, false)
		}),
		historyCmd(st, command.RedoSpec, mutate, func(cmd *cobra.Command, args, c ops.Args, path string) error {
			return st.runUndo(cmd, args, c, path, true)
		}),
		historyCmd(st, command.CheckpointSpec, mutate, func(cmd *cobra.Command, args, c ops.Args, path string) error {
			res, err := st.writer(c).Checkpoint(path, args.String("name"), st.options(c))
			return st.report(cmd, res, err)
		}),
		historyCmd(st, command.RestoreSpec, mutate, func(cmd *cobra.Command, args, c ops.Args, path string) error {
			res, err := st.writer(c).Restore(path, args.String("to"), st.options(c))
			return st.report(cmd, res, err)
		}),
		historyCmd(st, command.LogSpec, command.CommonFlags[string(guide.Read)], st.runLog),
	}
}

// historyCmd builds a command whose arguments parse like a generated op
// command's, on a document resolved the same way.
func historyCmd(st *state, spec ops.Spec, common []ops.ArgSpec,
	run func(cmd *cobra.Command, args, c ops.Args, path string) error) *cobra.Command {
	cmd := &cobra.Command{
		Use:                guide.Usage(spec.Name, spec),
		Short:              spec.Summary,
		Long:               longHelp(spec),
		Example:            examples(spec),
		Args:               cobra.ArbitraryArgs,
		DisableFlagParsing: true,
		ValidArgsFunction:  st.completeArgs(spec.Args, common),
		RunE: func(cmd *cobra.Command, tokens []string) error {
			if wantsHelp(tokens) {
				return cmd.Help()
			}
			pos, flags, c, err := st.split(spec.Args, common, tokens)
			if err != nil {
				return err
			}
			args, path, err := st.resolve(spec.Args, c, pos, flags)
			if err != nil {
				return err
			}
			return run(cmd, args, c, path)
		},
	}
	for _, a := range spec.Args {
		if a.Flag {
			addHelpFlag(cmd.Flags(), a)
		}
	}
	for _, a := range common {
		if a.Flag && a.Name != "json" {
			addHelpFlag(cmd.Flags(), a)
		}
	}
	return cmd
}

func (st *state) runUndo(cmd *cobra.Command, args, c ops.Args, path string, redo bool) error {
	res, err := command.Undo(st.writer(c), path, args, redo, st.options(c))
	return st.report(cmd, res, err)
}

func (st *state) runLog(cmd *cobra.Command, args, _ ops.Args, path string) error {
	res, err := command.Log(st.cfg.backend, path, args)
	if err != nil {
		return err
	}
	if *st.json {
		return writeJSON(cmd.OutOrStdout(), res)
	}
	return printLog(cmd.OutOrStdout(), cmd.ErrOrStderr(), res.Entries, res.Warnings)
}

// printLog writes one line per entry, newest first:
// `rev 3  t_0003  cli  2026-11-25T09:00:00Z  px 6,8 ink  -m eyes`. An undo
// or redo shows `undo rev 2`, and an entry that is currently undone ends in
// `  (undone)`.
func printLog(out, errOut io.Writer, entries []history.LogEntry, warnings []string) error {
	for _, w := range warnings {
		_, _ = fmt.Fprintf(errOut, "warning: %s\n", w)
	}
	var b strings.Builder
	if len(entries) == 0 {
		b.WriteString("no history\n")
	}
	for _, e := range entries {
		what := strings.Join(e.Ops, "; ")
		switch {
		case e.IsUndoRedo():
			what = fmt.Sprintf("%s rev %d", e.Kind, e.Target)
		case e.Kind == pxofile.KindCheckpoint:
			what = "checkpoint " + ops.Quote(e.Name)
		}
		line := fmt.Sprintf("rev %d  %s  %s  %s  %s", e.Rev, e.Tx, e.Author, e.TS, what)
		if e.Msg != "" {
			line += "  -m " + ops.Quote(e.Msg)
		}
		if e.Undone {
			line += "  (undone)"
		}
		b.WriteString(printable(line) + "\n")
	}
	if _, err := io.WriteString(out, b.String()); err != nil {
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	return nil
}

// printable is s with its control characters written as escapes such as \x1b. A
// log can come from someone else, and a terminal obeys them.
func printable(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsPrint(r) {
			b.WriteRune(r)
			continue
		}
		q := strconv.QuoteRune(r)
		b.WriteString(q[1 : len(q)-1])
	}
	return b.String()
}
