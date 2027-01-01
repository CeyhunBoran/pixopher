package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CeyhunBoran/pixopher/internal/command"
	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

func newExportCmd(info BuildInfo, st *state) *cobra.Command {
	common := []ops.ArgSpec{command.FileFlag, command.JSONFlag, command.OutFlag}
	cmd := historyCmd(st, command.ExportSpec, common, nil)
	cmd.Use = command.ExportUsage
	cmd.RunE = func(cmd *cobra.Command, tokens []string) error {
		if wantsHelp(tokens) {
			return cmd.Help()
		}
		pos, flags, c, err := st.split(command.ExportSpec.Args, common, tokens)
		if err != nil {
			return err
		}
		if !c.Has("out") {
			if err := oneDocument(pos, flags["timelapse"] == "true"); err != nil {
				return err
			}
			args, path, err := st.resolve(command.ExportSpec.Args, c, pos, flags)
			if err != nil {
				return err
			}
			if args.Bool("timelapse") {
				return st.exportTimelapse(cmd, args, path)
			}
			return st.exportDocs(cmd, info, args, []string{path})
		}
		// --out: every .pxo positional is an input, and the template is the
		// output of each.
		var inputs []string
		for _, p := range pos {
			if !strings.HasSuffix(p, engine.Ext) {
				return errs.New(errs.Usage, "%q is not a document, and the output is already given with --out", p).WithArg("out")
			}
			inputs = append(inputs, p)
		}
		if f := c.String("file"); f != "" {
			inputs = append(inputs, f)
		}
		var paths []string
		var args ops.Args
		for _, in := range inputs {
			a, path, err := st.resolve(command.ExportSpec.Args, ops.Args{"file": in}, []string{c.String("out")}, flags)
			if err != nil {
				return err
			}
			args, paths = a, append(paths, path)
		}
		if len(paths) == 0 {
			a, path, err := st.resolve(command.ExportSpec.Args, c, []string{c.String("out")}, flags)
			if err != nil {
				return err
			}
			args, paths = a, []string{path}
		}
		return st.exportDocs(cmd, info, args, paths)
	}
	return cmd
}

// oneDocument refuses `export a.pxo b.pxo out.png`: only --out takes several
// documents.
func oneDocument(pos []string, timelapse bool) error {
	docs := 0
	for _, p := range pos {
		if strings.HasSuffix(p, engine.Ext) {
			docs++
		}
	}
	if docs < 2 || len(pos) == 2 { // two may be a document and a bad output
		return nil
	}
	if timelapse {
		return errs.New(errs.Usage, "--timelapse takes one document").WithHint("run it once for each").WithArg("timelapse")
	}
	return errs.New(errs.Usage, "several documents need --out").
		WithHint("give the output as a path for each, such as --out 'out/{name}.png'").WithArg("out")
}

// exportDocs exports every document in paths with the same arguments and
// prints what was written.
func (st *state) exportDocs(cmd *cobra.Command, info BuildInfo, args ops.Args, paths []string) error {
	if err := st.checkStdout(cmd, args); err != nil {
		return err
	}
	files, warnings, err := command.Export(st.cfg.backend, paths, args, info.Version)
	return st.writeExport(cmd, args, files, warnings, err)
}

// exportTimelapse writes the history of the document at path as a GIF:
// `export --timelapse out.gif`.
func (st *state) exportTimelapse(cmd *cobra.Command, args ops.Args, path string) error {
	if err := st.checkStdout(cmd, args); err != nil {
		return err
	}
	files, warnings, err := command.Timelapse(st.cfg.backend, path, args)
	return st.writeExport(cmd, args, files, warnings, err)
}

// checkStdout refuses an export to stdout when stdout is for the JSON answer, or
// is a terminal and the file is not text.
func (st *state) checkStdout(cmd *cobra.Command, args ops.Args) error {
	if args.String("out") != command.Stdout {
		return nil
	}
	if *st.json {
		return errs.New(errs.Usage, "the export and the JSON answer can't both go to stdout").
			WithHint("leave out --json, or pass --json=false when PIXOPHER_JSON is set; or give the export a path").WithArg("out")
	}
	f := args.String("format")
	if text := f == "" || f == "svg" || f == "json"; !text && st.cfg.isTerminal != nil && st.cfg.isTerminal(cmd.OutOrStdout()) {
		return errs.New(errs.Usage, "a terminal can't show a %s file", f).
			WithHint("send it on with | or >, or give a path; `pxo show --ansi` draws in the terminal").WithArg("out")
	}
	return nil
}

// writeExport writes what an export made and prints the paths. Everything
// is rendered by then, so a mistake in the last document leaves no files
// behind.
func (st *state) writeExport(cmd *cobra.Command, args ops.Args, files []command.File, warnings []string, err error) error {
	if err != nil {
		return st.report(cmd, engine.Result{}, err)
	}
	if args.String("out") == command.Stdout {
		for _, w := range warnings {
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", w)
		}
		for _, f := range files {
			if _, err := cmd.OutOrStdout().Write(f.Data); err != nil {
				return &errs.Error{Code: errs.IO, Message: err.Error()}
			}
		}
		return nil
	}
	written, err := command.WriteFiles(files)
	if err != nil {
		return err
	}
	if *st.json {
		return writeJSON(cmd.OutOrStdout(), command.ExportResult{OK: true, Written: written, Warnings: warnings})
	}
	for _, w := range warnings {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", w)
	}
	for _, w := range written {
		if _, err := fmt.Fprintln(cmd.OutOrStdout(), w); err != nil {
			return &errs.Error{Code: errs.IO, Message: err.Error()}
		}
	}
	return nil
}
