package mcp

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/CeyhunBoran/pixopher/internal/command"
	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/guide"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/script"
)

// tool is one tool. run gets the checked path of the document, relative to
// the root, and the fields of the call.
type tool struct {
	name, title, desc string
	fields            []ops.ArgSpec // besides file
	noFile            bool
	readOnly          bool // writes nothing at all
	destructive       bool // can lose something that undo doesn't bring back
	run               func(file string, in input) ([]sdk.Content, error)
}

var (
	fileField = ops.ArgSpec{Name: "file", Kind: ops.KindString, Required: true,
		Help: "the .pxo document, relative to the server's root"}
	// changeFields are the common flags of commands that change a document.
	changeFields = withHelp(fieldsOf(command.CommonFlags[string(guide.Change)], "file", "json", "no-server"), map[string]string{
		"message": "caption for this change; viewers show it live",
		"as":      "author label (default " + DefaultAuthor + "); undo and redo act on one author's changes, so give the same one there",
	})
)

// tools lists the tools in the order an agent needs them.
func (s *Server) tools() []tool {
	return []tool{s.guideTool(), s.newTool(), s.importTool(), s.runTool(), s.lookTool(), s.showTool(), s.lintTool(), s.infoTool(), s.readTool(), s.historyTool(), s.exportTool()}
}

func (s *Server) guideTool() tool {
	fields := []ops.ArgSpec{{Name: "topic", Kind: ops.KindString, Flag: true,
		Help: "a topic (" + strings.Join(guide.Topics(), ", ") + "), a command (rect, layer add) or a group of commands (layer)"}}
	return tool{
		name: "guide", title: "Read the manual", readOnly: true, noFile: true, fields: fields,
		desc: "The manual: how to draw, script syntax, every command and pixel art rules. Read it once before drawing. With a topic, that topic or one command's full reference.",
		run: func(_ string, in input) ([]sdk.Content, error) {
			topic := strings.TrimPrefix(strings.Join(strings.Fields(in["topic"]), " "), "pxo ")
			if topic == "" {
				return textContent(s.guideText()), nil
			}
			if t, ok := guide.Topic(topic); ok {
				return textContent(t), nil
			}
			if e, ok := s.catalog.Lookup(topic); ok {
				return textContent(s.catalog.Page(e)), nil
			}
			if page := s.catalog.GroupPage(topic); page != "" {
				return textContent(page), nil
			}
			e := s.catalog.Unknown(topic)
			e.Message = strings.Replace(e.Message, "command", "topic or command", 1)
			if e.Hint == "" {
				e = e.WithHint("topics are %s; the manual lists the commands", strings.Join(guide.Topics(), ", "))
			}
			return nil, e.WithArg("topic")
		},
	}
}

func (s *Server) newTool() tool {
	return s.createTool("new", "Create a document",
		"Create a .pxo document. It starts with one layer (main), one frame and a palette; missing directories are made.")
}

func (s *Server) importTool() tool {
	return s.createTool("import", "Create a document from an image",
		"Create a .pxo document from a PNG, GIF, JPEG or WebP inside the root: pixel art as it is (detect_scale if it was enlarged), or a photo with pixelate and a quantize palette. "+
			"To add an image to a document that exists, or to draw over one, put `layer import` in the script of pixopher_run.")
}

// createTool is the tool of the creating op called name.
func (s *Server) createTool(name, title, desc string) tool {
	op, _ := s.cfg.Ops.Lookup(name)
	spec := op.Spec()
	common := fieldsOf(command.CommonFlags[string(guide.Create)], "json", "no-server")
	return tool{
		name: name, title: title, destructive: true,
		desc:   desc,
		fields: append(fieldsOf(spec.Args, "file"), common...),
		run: func(file string, in input) ([]sdk.Content, error) {
			args, err := in.args(spec.Args)
			if err != nil {
				return nil, err
			}
			args["file"] = file
			c, err := in.args(common)
			if err != nil {
				return nil, err
			}
			call := ops.Call{Op: op.(ops.Creator), Args: args, Line: ops.Format(spec, args)}
			if err := ops.Inline(&call, s.readFile); err != nil {
				return nil, err
			}
			opt := command.Options(c, s.cfg.Author, s.cfg.Now)
			opt.Force = c.Bool("force")
			// Without a shell the client can't make the directory itself.
			if dir := filepath.Dir(file); dir != "." && !opt.DryRun && strings.HasSuffix(file, ops.Ext) {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return nil, errs.New(errs.IO, "can't make the directory of %s: %s", file, reason(err)).WithArg("file")
				}
			}
			res, err := s.cfg.Backend.Create(file, call, opt)
			return result(res, err)
		},
	}
}

func (s *Server) runTool() tool {
	src := ops.ArgSpec{Name: "script", Kind: ops.KindString, Required: true,
		Help: "one op per line, such as `rect 6,2 4,4 ink`; `--- text` starts a step with a caption; # starts a comment"}
	own := withHelp(fieldsOf(command.RunSpec.Args, "script"), map[string]string{
		"pace": "delay between ops, such as 40ms, so people watching a served document see each stroke; the call returns when the drawing is done",
	})
	return tool{
		name: "run", title: "Draw and edit",
		desc: "Apply a script of drawing and editing lines as one transaction: shapes, fills, outline, shade, palette, layers, frames. " +
			"If a line fails, nothing is written and the error names the line. Prefer many lines per call. pixopher_guide has the syntax.",
		fields: append(append([]ops.ArgSpec{src}, own...), changeFields...),
		run: func(file string, in input) ([]sdk.Content, error) {
			args, err := in.args(own)
			if err != nil {
				return nil, err
			}
			c, err := in.args(changeFields)
			if err != nil {
				return nil, err
			}
			read := func() (string, error) { return in["script"], nil }
			return result(command.Run(s.cfg.Backend, s.cfg.Ops, file, read, s.readFile, args, command.Options(c, s.cfg.Author, s.cfg.Now)))
		},
	}
}

func (s *Server) lookTool() tool {
	fields := withHelp(command.LookSpec.Args, map[string]string{
		"out": "also write the sheet to this .png file",
	})
	return tool{
		name: "look", title: "See the drawing",
		desc: "See the document as an image: large on dark, on light and with a grid, at real size, as a silhouette, what changed since your last look, and all frames. " +
			"Call it after every run. critique also lints and marks the findings on the grid.",
		fields: fields,
		run: func(file string, in input) ([]sdk.Content, error) {
			args, err := in.args(fields)
			if err != nil {
				return nil, err
			}
			out := ""
			if args.Has("out") {
				if out, err = s.root.file(args.String("out"), "out"); err != nil {
					return nil, err
				}
			}
			if _, err := s.root.file(engine.StateFile, "file"); err != nil {
				return nil, err
			}
			sheet, err := command.Look(s.cfg.Backend, s.cfg.Ops, file, args)
			if err != nil {
				return nil, err
			}
			if out != "" {
				if _, err := command.WriteFiles([]command.File{{Path: out, Data: sheet.PNG}}); err != nil {
					return nil, err
				}
				sheet.Result.Path = out
			}
			sheet.Seen(file)
			line, err := jsonLine(sheet.Result)
			if err != nil {
				return nil, err
			}
			return append([]sdk.Content{&sdk.ImageContent{Data: sheet.PNG, MIMEType: "image/png"}}, line...), nil
		},
	}
}

func (s *Server) showTool() tool {
	op, _ := s.cfg.Ops.Lookup("show")
	// Escape codes are for terminals, and the rulers and the legend are
	// always worth their tokens.
	fields := fieldsOf(op.Spec().Args, "grid", "rulers", "legend", "ansi", "bg", "zoom")
	return tool{
		name: "show", title: "Read the pixels as text", readOnly: true,
		desc: "Read the pixels as a grid of palette keys, with coordinates to copy into the next script and a legend of the colors. " +
			"It reads the active layer unless you give layer or composite.",
		fields: fields,
		run: func(file string, in input) ([]sdk.Content, error) {
			args, err := in.args(fields)
			if err != nil {
				return nil, err
			}
			args["rulers"], args["legend"] = true, true
			rep, err := s.observe(op, file, args)
			if err != nil {
				return nil, err
			}
			return textContent(rep.Text()), nil
		},
	}
}

func (s *Server) lintTool() tool {
	op, _ := s.cfg.Ops.Lookup("lint")
	return s.reportTool(op, tool{
		name: "lint", title: "Check for mistakes",
		desc: "Check the document for common pixel art mistakes, such as stray pixels, jagged lines and flat shading. Findings have coordinates and hints. " +
			"Call it before you call a sprite done. The line `lint fix` in a pixopher_run script repairs the simple ones, and `lint config` allows what is deliberate.",
		// fail-on sets an exit code, which a tool doesn't have.
		fields: fieldsOf(op.Spec().Args, "fail-on"),
	})
}

func (s *Server) infoTool() tool {
	op, _ := s.cfg.Ops.Lookup("info")
	return s.reportTool(op, tool{
		name: "info", title: "Describe the document",
		desc:   "The document's size, rev, symmetry, lights, layers, frames, tags, regions, anchors and lint settings. For its colors, use pixopher_read with `palette list`.",
		fields: op.Spec().Args,
	})
}

// reportTool finishes t as the tool of one op that only reads.
func (s *Server) reportTool(op ops.Op, t tool) tool {
	t.readOnly = true
	t.run = func(file string, in input) ([]sdk.Content, error) {
		args, err := in.args(t.fields)
		if err != nil {
			return nil, err
		}
		return report(s.observe(op, file, args))
	}
	return t
}

// ownTool are the reading commands with a tool of their own.
var ownTool = []string{"info", "lint", "show"}

func (s *Server) readTool() tool {
	var names []string
	for _, op := range s.cfg.Ops.All() {
		if spec := op.Spec(); !spec.Mutates && !slices.Contains(ownTool, spec.Name) {
			names = append(names, spec.Name)
		}
	}
	fields := []ops.ArgSpec{{Name: "command", Kind: ops.KindString, Required: true,
		Help: "the command with its arguments, without pxo or the file, such as `palette list`, `get 4,1` or `diff --grid`"}}
	return tool{
		name: "read", title: "Read with a command", readOnly: true, fields: fields,
		desc: "Run one command that only reads: " + strings.Join(names, ", ") + ". `palette list` gives the colors and ramps you can draw with.",
		run: func(file string, in input) ([]sdk.Content, error) {
			op, tokens, err := s.reader(in["command"], names)
			if err != nil {
				return nil, err
			}
			spec := op.Spec()
			// The output is JSON either way, so --json is allowed and ignored.
			pos, flags, err := ops.Split(append(slices.Clone(spec.Args), command.JSONFlag), tokens)
			if err != nil {
				return nil, err
			}
			args, err := ops.Build(spec.Args, pos, flags)
			if err != nil {
				return nil, err
			}
			return report(s.observe(op, file, args))
		},
	}
}

// reader finds the reading op that line calls, and the rest of its tokens.
func (s *Server) reader(line string, names []string) (ops.Op, []string, error) {
	tokens, err := script.Tokens(strings.TrimSpace(line))
	if err != nil {
		return nil, nil, err
	}
	if len(tokens) > 0 && (tokens[0] == "pxo" || tokens[0] == "pixopher") {
		tokens = tokens[1:]
	}
	if len(tokens) == 0 {
		return nil, nil, errs.New(errs.Usage, "command is empty").WithHint("use one of: %s", strings.Join(names, ", ")).WithArg("command")
	}
	name, rest := tokens[0], tokens[1:]
	if len(rest) > 0 {
		if _, ok := s.catalog.Lookup(name + " " + rest[0]); ok {
			name, rest = name+" "+rest[0], rest[1:]
		}
	}
	op, ok := s.cfg.Ops.Lookup(name)
	if ok && !op.Spec().Mutates {
		return op, rest, nil
	}
	e := errs.New(errs.Usage, "%s is not a command that only reads", name).
		WithHint("use one of: %s", strings.Join(names, ", ")).WithArg("command")
	switch {
	case ok && op.Spec().Creates:
		e = e.WithHint("use pixopher_%s", name)
	case ok:
		e = e.WithHint("put it in the script of pixopher_run")
	case name == "look" || name == "export" || name == "run":
		e = e.WithHint("use pixopher_%s", name)
	case slices.Contains(historyActions, name):
		e = e.WithHint("use pixopher_history with action %s", name)
	}
	return nil, nil, e
}

// historyCommands are the actions of the history tool.
var (
	historyCommands = []ops.Spec{command.LogSpec, command.UndoSpec, command.RedoSpec, command.CheckpointSpec, command.RestoreSpec}
	historyActions  = func() []string {
		var names []string
		for _, spec := range historyCommands {
			names = append(names, spec.Name)
		}
		return names
	}()
)

func (s *Server) historyTool() tool {
	fields := []ops.ArgSpec{{Name: "action", Kind: ops.KindEnum, Required: true, Enum: historyActions,
		Help: "log lists what was done; undo and redo take a run back or bring it back; checkpoint names the current state; restore returns to a rev or a checkpoint"}}
	for _, spec := range historyCommands {
		for _, a := range spec.Args {
			if slices.ContainsFunc(fields, func(f ops.ArgSpec) bool { return f.Name == a.Name }) {
				continue
			}
			a.Required = false // only for its action
			a.Flag = true
			fields = append(fields, a)
		}
	}
	fields = append(withHelp(fields, map[string]string{
		"n":     "undo, redo: how many runs (entries with step)",
		"step":  "undo, redo: count the steps of a run instead of whole runs",
		"any":   "undo: take back the latest runs by anyone, not only yours",
		"force": "undo, redo: go on even when later changes touched the same pixels",
		"limit": "log: how many entries to list; 0 lists all",
		"name":  "checkpoint: its name, not only digits; a name used before moves here",
		"to":    "restore: a rev from log, or a checkpoint's name",
	}), changeFields...)
	return tool{
		name: "history", title: "Undo and history",
		desc:   "List, undo or redo changes, or name a state and return to it. Nothing is lost: undo and restore are changes that can be undone too.",
		fields: fields,
		run: func(file string, in input) ([]sdk.Content, error) {
			action := in["action"]
			spec := historyCommands[slices.Index(historyActions, action)]
			takes := spec.Args
			if action != "log" {
				takes = append(slices.Clone(takes), changeFields...)
			}
			for _, f := range fields[1:] {
				v, given := in[f.Name]
				// Some clients fill in every default, so those pass.
				if !given || v == f.Default || v == "false" || slices.ContainsFunc(takes, func(a ops.ArgSpec) bool { return a.Name == f.Name }) {
					continue
				}
				return nil, errs.New(errs.Usage, "%s doesn't go with action %s", fieldName(f.Name), action).
					WithHint("%s takes %s", action, strings.Join(fieldNames(takes), ", ")).WithArg(f.Name)
			}
			args, err := in.args(spec.Args)
			if err != nil {
				return nil, err
			}
			c, err := in.args(changeFields)
			if err != nil {
				return nil, err
			}
			opt := command.Options(c, s.cfg.Author, s.cfg.Now)
			switch action {
			case "log":
				res, err := command.Log(s.cfg.Backend, file, args)
				if err != nil {
					return nil, err
				}
				return jsonLine(res)
			case "checkpoint":
				return result(s.cfg.Backend.Checkpoint(file, args.String("name"), opt))
			case "restore":
				return result(s.cfg.Backend.Restore(file, args.String("to"), opt))
			}
			return result(command.Undo(s.cfg.Backend, file, args, action == "redo", opt))
		},
	}
}

func (s *Server) exportTool() tool {
	specs := command.ExportSpec.Args
	return tool{
		name: "export", title: "Export to a file", destructive: true,
		desc:   "Write the document as PNG, GIF, SVG, JSON, JPEG, WebP, ICO, a sprite sheet, or a timelapse of how it was drawn. It replaces the file that is there and makes missing directories.",
		fields: specs,
		run: func(file string, in input) ([]sdk.Content, error) {
			args, err := in.args(specs)
			if err != nil {
				return nil, err
			}
			var files []command.File
			var warnings []string
			if args.Bool("timelapse") {
				files, warnings, err = command.Timelapse(s.cfg.Backend, file, args)
			} else {
				files, warnings, err = command.Export(s.cfg.Backend, []string{file}, args)
			}
			if err != nil {
				return nil, err
			}
			// Checked here, when the placeholders of the paths are filled in.
			for i, f := range files {
				if files[i].Path, err = s.root.file(f.Path, f.Arg); err != nil {
					return nil, err
				}
			}
			written, err := command.WriteFiles(files)
			if err != nil {
				return nil, err
			}
			return jsonLine(command.ExportResult{OK: true, Written: written, Warnings: warnings})
		},
	}
}

// readFile reads a file that an argument of an op names, when it is inside
// the root.
func (s *Server) readFile(path, arg string) ([]byte, error) {
	rel, err := s.root.file(path, arg)
	if err != nil {
		return nil, err
	}
	return command.ReadFile(rel, arg)
}

// observe runs an op that only reads.
func (s *Server) observe(op ops.Op, file string, args ops.Args) (ops.Report, error) {
	if cmp, ok := op.(ops.Comparer); ok {
		since := args.String(cmp.BaseArg())
		// Anything but a rev is a file to compare with.
		if strings.Trim(since, "0123456789") != "" {
			base, err := s.root.file(since, cmp.BaseArg())
			if err != nil {
				return nil, err
			}
			since = base
		}
		d, base, err := engine.Compare(s.cfg.Backend, file, since)
		if err != nil {
			return nil, err
		}
		return ops.ObserveAgainst(cmp, d, base, args)
	}
	d, err := s.cfg.Backend.Load(file)
	if err != nil {
		return nil, err
	}
	return ops.Observe(op.(ops.Observer), d, args)
}

// report is a report as --json prints it.
func report(rep ops.Report, err error) ([]sdk.Content, error) {
	if err != nil {
		return nil, err
	}
	if f, ok := rep.(interface{ Failure() *errs.Error }); ok {
		if e := f.Failure(); e != nil { // lint --fail-on
			return nil, e
		}
	}
	line, err := ops.ReportJSON(rep)
	if err != nil {
		return nil, err
	}
	return textContent(string(line)), nil
}

// result is the outcome of a change as --json prints it.
func result(res engine.Result, err error) ([]sdk.Content, error) {
	if err != nil {
		return nil, err
	}
	return jsonLine(res)
}
