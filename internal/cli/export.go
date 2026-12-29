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
	files, warnings, err := command.Export(st.cfg.backend, paths, args, info.Version)
	return st.writeExport(cmd, files, warnings, err)
}

// exportTimelapse writes the history of the document at path as a GIF:
// `export --timelapse out.gif`.
func (st *state) exportTimelapse(cmd *cobra.Command, args ops.Args, path string) error {
	files, warnings, err := command.Timelapse(st.cfg.backend, path, args)
	return st.writeExport(cmd, files, warnings, err)
}

// writeExport writes what an export made and prints the paths. Everything
// is rendered by then, so a mistake in the last document leaves no files
// behind.
func (st *state) writeExport(cmd *cobra.Command, files []command.File, warnings []string, err error) error {
	if err != nil {
		return st.report(cmd, engine.Result{}, err)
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
