package mcp

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/CeyhunBoran/pixopher/internal/command"
	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/guide"
	"github.com/CeyhunBoran/pixopher/internal/importer"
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
	return []tool{s.guideTool(), s.listTool(), s.newTool(), s.importTool(), s.runTool(), s.lookTool(), s.showTool(), s.lintTool(), s.infoTool(), s.readTool(), s.historyTool(), s.exportTool(), s.autotileTool()}
}

// manualTools is how the manual describes the commands that are tools, or
// actions of one, with the fields that the tools really have.
func (s *Server) manualTools() map[string]guide.Tool {
	out := map[string]guide.Tool{}
	returns := map[string]string{
		"new":    "One line of JSON, such as `{\"ok\":true,\"rev\":0,\"changed\":0,\"warnings\":[]}`.",
		"import": "One line of JSON, such as " + guide.ImportJSON + ". `scale` is there with `detect_scale`.",
		"run":    "One line of JSON, such as `{\"ok\":true,\"rev\":13,\"changed\":24,\"bbox\":[6,1,4,3],\"warnings\":[]}`.",
		"look":   "The sheet as an image, then one line of JSON that starts with `\"ok\":true`.",
		"show":   "The grid as text, with rulers and a legend.",
		"export": "One line of JSON with the paths, such as `{\"ok\":true,\"written\":[\"out/hero.png\"],\"warnings\":[]}`.",
	}
	const other = "One line of JSON that starts with `\"ok\":true`."
	for _, t := range []tool{s.newTool(), s.importTool(), s.runTool(), s.lookTool(), s.showTool(), s.lintTool(), s.infoTool(), s.exportTool()} {
		r := returns[t.name]
		if r == "" {
			r = other
		}
		out[t.name] = guide.Tool{Call: "`pixopher_" + t.name + "`", Fields: append([]ops.ArgSpec{fileField}, t.fields...), Returns: r}
	}
	autotile := s.autotileTool()
	out[command.AutotileSpec.Name] = guide.Tool{Call: "`pixopher_" + autotile.name + "`", Fields: append([]ops.ArgSpec{fileField}, autotile.fields...),
		Returns: "One line of JSON that starts with `\"ok\":true` and has the `rect` of every tile with the neighbors it is for. With `preview`, the map as an image comes first."}
	history := s.historyTool().fields
	for _, spec := range historyCommands {
		fields := []ops.ArgSpec{fileField}
		for _, f := range history {
			if slices.ContainsFunc(spec.Args, func(a ops.ArgSpec) bool { return a.Name == f.Name }) ||
				spec.Name != "log" && slices.ContainsFunc(changeFields, func(a ops.ArgSpec) bool { return a.Name == f.Name }) {
				fields = append(fields, f)
			}
		}
		out[spec.Name] = guide.Tool{Call: "`pixopher_history` with the `action` `" + spec.Name + "`", Fields: fields, Returns: other}
	}
	out["palette save"] = guide.Tool{Call: "`pixopher_export`", Returns: returns["export"], Fields: []ops.ArgSpec{fileField, {
		Name: "out", Kind: ops.KindString, Required: true, Help: "the palette file, ending in .hex, .gpl, .pal or .ase; a .png would be the drawing",
	}}}
	out["palette library"] = guide.Tool{Call: "the resource `pixopher://palettes`",
		Returns: "The resource `pixopher://palettes` has every built-in palette with its colors and ramps, and the topic `palettes` of `pixopher_guide` has the list to choose from. " +
			"A document made with one shows its colors with `palette list`."}
	return out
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
			if e, ok := s.manual.Lookup(topic); ok {
				return textContent(s.manual.Page(e)), nil
			}
			if page := s.manual.GroupPage(topic); page != "" {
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

// maxListed is how many documents list returns, and maxVisited how many files
// and directories it looks at: the root can be a home directory.
const (
	maxListed  = 500
	maxVisited = 100_000
)

// listing is what list returns.
type listing struct {
	OK        bool     `json:"ok"`
	Documents []string `json:"documents"`
	Warnings  []string `json:"warnings"`
}

func (s *Server) listTool() tool {
	fields := []ops.ArgSpec{{Name: "dir", Kind: ops.KindString, Flag: true, Help: "only what is in this directory, relative to the server's root (default: the root)"}}
	return tool{
		name: "list", title: "List the documents", readOnly: true, noFile: true, fields: fields,
		desc: "List the .pxo documents there are, with the paths that the other tools take as file. Hidden directories are left out.",
		run: func(_ string, in input) ([]sdk.Content, error) {
			dir := "."
			if in["dir"] != "" {
				var err error
				if dir, err = s.root.file(in["dir"], "dir"); err != nil {
					return nil, err
				}
			}
			if fi, err := os.Stat(dir); err != nil {
				return nil, errs.New(errs.IO, "can't list %s: %s", dir, reason(err)).WithArg("dir")
			} else if !fi.IsDir() {
				return nil, errs.New(errs.Usage, "%s is not a directory", dir).WithArg("dir")
			}
			// The walk doesn't follow links, but dir itself may be one.
			target, err := filepath.EvalSymlinks(dir)
			if err != nil {
				return nil, errs.New(errs.IO, "can't list %s: %s", dir, reason(err)).WithArg("dir")
			}
			if f, err := os.Open(target); err != nil {
				return nil, errs.New(errs.IO, "can't list %s: %s", dir, reason(err)).WithArg("dir")
			} else if err := f.Close(); err != nil {
				return nil, errs.New(errs.IO, "can't list %s: %s", dir, reason(err)).WithArg("dir")
			}
			return jsonLine(s.list(target, maxListed, maxVisited))
		},
	}
}

// list finds the documents in dir, sorted by path within each directory, up to
// most of them and after a look at up to visits files. What leads out of the
// root is left out, and what can't be read gives a warning.
func (s *Server) list(dir string, most, visits int) listing {
	res := listing{OK: true, Documents: []string{}, Warnings: []string{}}
	seen, closed := 0, []string{}
	_ = filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		seen++
		switch {
		case err != nil:
			if e != nil && e.IsDir() {
				closed = append(closed, filepath.ToSlash(path))
				return fs.SkipDir
			}
			return nil
		case seen > visits:
			res.Warnings = append(res.Warnings, fmt.Sprintf("there are more than %d files, and only those were looked at; name a directory with dir", visits))
			return fs.SkipAll
		case e.IsDir():
			if path != dir && strings.HasPrefix(e.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		case !strings.HasSuffix(e.Name(), ops.Ext) || e.Name() == ops.Ext:
			return nil
		}
		file, err := s.root.document(path, "dir")
		if err != nil {
			return nil //nolint:nilerr // a link that leads out is no document here
		}
		if fi, err := os.Stat(file); err != nil || !fi.Mode().IsRegular() {
			return nil //nolint:nilerr // nor is a directory
		}
		if len(res.Documents) == most {
			res.Warnings = append(res.Warnings, fmt.Sprintf("only the first %d documents are listed; name a directory with dir", most))
			return fs.SkipAll
		}
		res.Documents = append(res.Documents, file)
		return nil
	})
	if len(closed) > 0 {
		res.Warnings = append(res.Warnings, fmt.Sprintf("directories that can't be read were left out: %d, the first is %s", len(closed), closed[0]))
	}
	return res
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
		fields: append(withHelp(fieldsOf(spec.Args, "file"), map[string]string{"image": ops.ImageHelp}), common...),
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
			if err := makeDir(file, "file", opt.DryRun); err != nil {
				return nil, err
			}
			res, err := s.cfg.Backend.Create(file, call, opt)
			return result(res, err)
		},
	}
}

// makeDir makes the directory of a new document, because without a shell the
// client can't. A path that is refused later anyway makes none.
func makeDir(file, arg string, dryRun bool) error {
	dir := filepath.Dir(file)
	if dir == "." || dryRun || !strings.HasSuffix(file, ops.Ext) {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return errs.New(errs.IO, "can't make the directory of %s: %s", file, reason(err)).WithArg(arg)
	}
	return nil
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
			"Call it after every run. critique also lints and marks the findings on the grid. on shows the art on a color or image of the game.",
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
			for _, f := range []string{engine.StateFile, engine.StateLock} {
				if _, err := s.root.file(f, "file"); err != nil {
					return nil, err
				}
			}
			sheet, err := command.Look(s.cfg.Backend, s.cfg.Ops, file, s.readFile, args)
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

// outsideTool says what to use here for each of script.Outside.
var outsideTool = map[string]string{
	"checkpoint": "pixopher_history with action checkpoint", "log": "pixopher_history with action log",
	"redo": "pixopher_history with action redo", "restore": "pixopher_history with action restore",
	"undo":   "pixopher_history with action undo",
	"export": "pixopher_export", "palette save": "pixopher_export",
	"look": "pixopher_look", "tileset autotile": "pixopher_autotile",
	"replay": "`pxo replay` in a terminal",
}

// outsideHint has the whole hint for those of script.Outside that no tool runs.
var outsideHint = map[string]string{
	"palette library": "the resource pixopher://palettes has the built-in palettes with their colors, and pixopher_guide with the topic palettes helps to choose",
	"run":             "put the lines of the other script into this one",
}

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
	case name == "palette save":
		e = e.WithHint("use pixopher_export with an out such as hero.gpl")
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
	specs := withHelp(command.ExportSpec.Args, map[string]string{
		"out": command.ExportOutHelp + "; .hex, .gpl, .pal or .ase saves the palette instead, and then nothing else is given",
	})
	return tool{
		name: "export", title: "Export to a file", destructive: true,
		desc:   "Write the document as PNG, GIF, SVG, JSON, JPEG, WebP, ICO, a sprite sheet, or a timelapse of how it was drawn, or its palette as HEX, GPL, PAL or ASE. It replaces the file that is there and makes missing directories.",
		fields: specs,
		run: func(file string, in input) ([]sdk.Content, error) {
			args, err := in.args(specs)
			if err != nil {
				return nil, err
			}
			if args.String("out") == command.Stdout {
				return nil, errs.New(errs.Usage, "an export goes to a file here, not to stdout").
					WithHint("give a path inside the root, such as hero.png").WithArg("out")
			}
			var files []command.File
			var warnings []string
			switch {
			case importer.IsPaletteOutput(args.String("out")):
				if err := onlyOut(in, specs); err != nil {
					return nil, err
				}
				files, warnings, err = command.PaletteSave(s.cfg.Backend, file, args)
			case args.Bool("timelapse"):
				files, warnings, err = command.Timelapse(s.cfg.Backend, file, args)
			default:
				files, warnings, err = command.Export(s.cfg.Backend, []string{file}, args, s.cfg.Version)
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

func (s *Server) autotileTool() tool {
	common := fieldsOf(command.AutotileFlags, "file", "json")
	args := slices.Clone(command.AutotileSpec.Args)
	args[slices.IndexFunc(args, func(a ops.ArgSpec) bool { return a.Name == "out" })].Required = true
	return tool{
		name: "autotile", title: "Make a tileset", destructive: true,
		desc: "Make a new .pxo document with every tile that a terrain needs (blob47 or wang16) from five tiles drawn side by side: island, column, row, cross, fill. " +
			"With preview it also shows a map made of them. Read the topic tiles of pixopher_guide first.",
		fields: append(args, common...),
		run: func(file string, in input) ([]sdk.Content, error) {
			args, err := in.args(command.AutotileSpec.Args)
			if err != nil {
				return nil, err
			}
			c, err := in.args(common)
			if err != nil {
				return nil, err
			}
			if args.Has("out") {
				if args["out"], err = s.root.document(args.String("out"), "out"); err != nil {
					return nil, err
				}
			}
			if args.Has("preview") {
				if args["preview"], err = s.root.file(args.String("preview"), "preview"); err != nil {
					return nil, err
				}
			}
			if err := makeDir(args.String("out"), "out", c.Bool("dry-run")); err != nil {
				return nil, err
			}
			res, err := command.Autotile(s.cfg.Backend, file, args, engine.Options{DryRun: c.Bool("dry-run"), Force: c.Bool("force"), Now: s.cfg.Now})
			if err != nil {
				return nil, err
			}
			line, err := jsonLine(res)
			if err != nil || res.Map == nil {
				return line, err
			}
			return append([]sdk.Content{&sdk.ImageContent{Data: res.Map, MIMEType: "image/png"}}, line...), nil
		},
	}
}

// onlyOut refuses the fields that an export has and a palette file doesn't.
func onlyOut(in input, specs []ops.ArgSpec) error {
	if strings.Contains(in["out"], "{") {
		return errs.New(errs.Usage, "the path of a palette file has no placeholders").WithArg("out")
	}
	for _, a := range specs {
		// Some clients fill in every default, so those pass.
		if v, given := in[a.Name]; given && a.Name != "out" && v != a.Default && v != "false" {
			return errs.New(errs.Usage, "%s doesn't go with a palette file", fieldName(a.Name)).
				WithHint("a palette is saved with file and out only").WithArg(a.Name)
		}
	}
	return nil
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
		inRoot := func(since string) (string, error) { return s.root.file(since, cmp.BaseArg()) }
		d, base, err := engine.Compare(s.cfg.Backend, file, args.String(cmp.BaseArg()), inRoot)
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
