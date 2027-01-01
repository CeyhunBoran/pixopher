package cli

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/command"
	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/guide"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// addOpCommand adds the command generated from op's spec. A name with
// spaces, such as "palette add", becomes a subcommand of a group command.
// It panics on specs it can't turn into a command (a flag that clashes
// with a common one), which any test that builds the tree catches.
func addOpCommand(root *cobra.Command, op ops.Op, st *state) {
	spec := op.Spec()
	// ops.Registry.Register has checked that the op implements what its
	// spec says: Mutator, Creator or Observer.
	common := command.CommonFlags[string(guide.KindOf(spec))]
	reserved := map[string]bool{"help": true, "h": true}
	for _, c := range common {
		reserved[c.Name] = true
		if c.Short != "" {
			reserved[c.Short] = true
		}
	}
	for _, a := range spec.Args {
		if a.Flag && (reserved[a.Name] || a.Short != "" && reserved[a.Short]) {
			panic(fmt.Sprintf("cli: %s: flag %q clashes with a common flag", spec.Name, a.Name))
		}
	}

	words := strings.Fields(spec.Name)
	parent := root
	for _, w := range words[:len(words)-1] {
		parent = groupCommand(parent, w)
	}
	cmd := &cobra.Command{
		Use:     guide.Usage(words[len(words)-1], spec),
		Short:   spec.Summary,
		Long:    longHelp(spec),
		Example: examples(spec),
		Args:    cobra.ArbitraryArgs,
		// ops.Split parses the flags, so batch scripts and the CLI read
		// arguments the same way and negative coordinates (-2,-2) are not
		// mistaken for flags. The flag set below only feeds help.
		DisableFlagParsing: true,
		ValidArgsFunction:  st.completeArgs(spec.Args, common),
		RunE: func(cmd *cobra.Command, tokens []string) error {
			return st.runOp(cmd, op, common, tokens)
		},
	}
	for _, a := range append(slices.Clone(spec.Args), common...) {
		if a.Flag && a.Name != command.JSONFlag.Name {
			addHelpFlag(cmd.Flags(), a)
		}
	}
	// An op that is also the group of others (lint, with lint fix) can be
	// added after them. It takes over the group command made for them.
	for _, c := range parent.Commands() {
		if c.Name() == cmd.Name() {
			for _, sub := range c.Commands() {
				c.RemoveCommand(sub)
				cmd.AddCommand(sub)
			}
			parent.RemoveCommand(c)
		}
	}
	parent.AddCommand(cmd)
}

// groupCommand returns parent's subcommand called name, creating a command
// that only groups others when there is none.
func groupCommand(parent *cobra.Command, name string) *cobra.Command {
	for _, c := range parent.Commands() {
		if c.Name() == name {
			return c
		}
	}
	// The flags are parsed after the check for a wrong second word: a flag of the
	// command that was meant is not one of the group.
	c := &cobra.Command{Use: name, Short: name + " commands", DisableFlagParsing: true, Args: cobra.ArbitraryArgs, RunE: func(c *cobra.Command, tokens []string) error {
		if wantsHelp(tokens) {
			return c.Help()
		}
		if word, ok := firstWord(tokens); ok {
			e := errs.New(errs.Usage, "unknown command %q for %q", word, c.CommandPath())
			if hint := commandHint(c, word); hint != "" {
				return e.WithHint("%s", hint)
			}
			return e
		}
		c.DisableFlagParsing = false
		if err := c.ParseFlags(tokens); err != nil {
			return c.FlagErrorFunc()(c, err)
		}
		return c.Help()
	}}
	parent.AddCommand(c)
	return c
}

// firstWord returns the first of tokens that is no flag and no flag's value. A
// flag that isn't one of the common ones without a value is taken to have one.
func firstWord(tokens []string) (string, bool) {
	for i := 0; i < len(tokens); i++ {
		t := tokens[i]
		switch {
		case t == "--":
			i++
			return tokenAt(tokens, i)
		case !strings.HasPrefix(t, "-") || t == "-":
			return t, true
		case strings.Contains(t, "=") || slices.ContainsFunc(command.CommonFlags[string(guide.Change)], func(a ops.ArgSpec) bool {
			return a.Kind == ops.KindBool && t == "--"+a.Name
		}):
		default:
			i++
		}
	}
	return "", false
}

func tokenAt(tokens []string, i int) (string, bool) {
	if i < len(tokens) {
		return tokens[i], true
	}
	return "", false
}

// commandHint is the hint for name, which is no subcommand of c: the one it is
// likely a typo of, or the command that lists the layers or frames. It is "" for
// anything else.
func commandHint(c *cobra.Command, name string) string {
	if g := c.Name(); (name == "list" || name == "ls") && (g == "layer" || g == "frame") {
		return fmt.Sprintf("`pxo info` lists the %ss", g)
	}
	var names []string
	for _, sub := range c.Commands() {
		if sub.IsAvailableCommand() {
			names = append(names, sub.Name())
		}
	}
	if best := color.Closest(name, names); best != "" {
		path := strings.TrimPrefix(c.CommandPath()+" "+best, c.Root().Name()+" ")
		return fmt.Sprintf("did you mean %q?", path)
	}
	return ""
}

func (st *state) runOp(cmd *cobra.Command, op ops.Op, common []ops.ArgSpec, tokens []string) error {
	if wantsHelp(tokens) {
		return cmd.Help()
	}
	spec := op.Spec()
	pos, flags, c, err := st.split(spec.Args, common, tokens)
	if err != nil {
		return err
	}
	// lint is a command and the group of lint fix: `lint fxi` is a typo of that.
	if len(pos) > 0 && cmd.HasSubCommands() && !strings.HasSuffix(pos[0], engine.Ext) {
		if hint := commandHint(cmd, pos[0]); hint != "" {
			return errs.New(errs.Usage, "unexpected argument %q", pos[0]).WithHint("%s", hint)
		}
	}
	if spec.Creates {
		return st.runCreate(cmd, op.(ops.Creator), c, pos, flags)
	}
	// A Comparer's document is its first positional only when a second one
	// follows: `diff cur.pxo old.pxo`. A lone .pxo is what to compare with.
	cmp, isCmp := op.(ops.Comparer)
	// So is the document that palette sync and part sync read from.
	lone := isCmp || slices.ContainsFunc(spec.Args, func(a ops.ArgSpec) bool {
		return !a.Flag && a.Kind == ops.KindFile && a.Source != ops.SourceNone
	})
	docFirst := !lone || len(pos) > 1
	args, path, err := st.resolveDoc(spec.Args, c, pos, flags, docFirst)
	if g, ok := gridArg(spec); ok && ops.Missing(err, g) {
		// A grid that is not on the command line comes from stdin.
		var tok string
		if tok, err = readGrid(cmd, g); err != nil {
			return err
		}
		args, path, err = st.resolve(spec.Args, c, append(pos, tok), flags)
	}
	if err != nil {
		return err
	}
	if isCmp {
		return st.runCompare(cmd, cmp, args, path)
	}
	if o, ok := op.(ops.Observer); ok {
		return st.runObserve(cmd, o, args, path)
	}
	call := ops.Call{Op: op.(ops.Mutator), Args: args, Line: ops.Format(spec, args)}
	if err := ops.Inline(&call, fileReader(cmd, spec)); err != nil {
		return err
	}
	res, err := st.writer(c).Apply(path, []engine.Step{engine.NewStep(c.String("message"), []ops.Call{call})}, st.options(c))
	if err := st.report(cmd, res, err); err != nil || res.Ramp == nil || *st.json {
		return err
	}
	// ramp gen: the ramp it made, as palette list shows it.
	if _, err := fmt.Fprintf(cmd.OutOrStdout(), "ramp %s  %s\n", args.String("name"), res.Ramp.Text()); err != nil {
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	return nil
}

// gridArg returns the name of spec's grid positional, if it has one.
func gridArg(spec ops.Spec) (string, bool) {
	for _, a := range spec.Args {
		if !a.Flag && a.Kind == ops.KindGrid {
			return a.Name, true
		}
	}
	return "", false
}

// readGrid reads a letter grid, one row per line, from stdin and returns
// it as one token (ops.GridText).
func readGrid(cmd *cobra.Command, name string) (string, error) {
	data, err := io.ReadAll(cmd.InOrStdin())
	if err != nil {
		return "", (&errs.Error{Code: errs.IO, Message: err.Error()}).WithArg(name)
	}
	tok, err := ops.GridText(string(data))
	if e, ok := errors.AsType[*errs.Error](err); ok {
		e.Arg = name
	}
	return tok, err
}

// fileReader reads the files that a command of spec names. An image can be - for
// stdin.
func fileReader(cmd *cobra.Command, spec ops.Spec) ops.ReadFile {
	return func(path, arg string) ([]byte, error) {
		image := slices.ContainsFunc(spec.Args, func(a ops.ArgSpec) bool {
			return a.Name == arg && a.Kind == ops.KindFile && a.Source == ops.SourceNone
		})
		if path == command.Stdin && image {
			return command.ReadStdin(cmd.InOrStdin(), arg)
		}
		return command.ReadFile(path, arg)
	}
}

// wantsHelp reports whether -h or --help comes before any `--`.
func wantsHelp(tokens []string) bool {
	for _, t := range tokens {
		if t == "--" {
			break
		}
		if t == "-h" || t == "--help" {
			return true
		}
	}
	return false
}

// split parses tokens against a command's own arguments plus the common
// flags. It returns the positionals and flags still in text form and the
// parsed common flags, and settles whether output is JSON.
func (st *state) split(own, common []ops.ArgSpec, tokens []string) ([]string, map[string]string, ops.Args, error) {
	// The command's own flags come first: of two that a typo is equally close
	// to, the hint names the first.
	pos, flags, err := ops.Split(append(slices.Clone(own), common...), tokens)
	if err != nil {
		return nil, nil, nil, err
	}
	c, err := ops.Build(common, nil, flags)
	if err != nil {
		return nil, nil, nil, err
	}
	jsonOut := st.envJSON()
	if c.Has("json") {
		jsonOut = c.Bool("json")
	}
	st.json = &jsonOut
	return pos, flags, c, nil
}

// resolve builds a command's own arguments and resolves its document: -f,
// a leading positional ending in .pxo, or the usual fallbacks.
func (st *state) resolve(own []ops.ArgSpec, c ops.Args, pos []string, flags map[string]string) (ops.Args, string, error) {
	return st.resolveDoc(own, c, pos, flags, true)
}

// resolveDoc is resolve; with docFirst false a positional ending in .pxo is
// never the document, so a Comparer's lone file is its base.
func (st *state) resolveDoc(own []ops.ArgSpec, c ops.Args, pos []string, flags map[string]string, docFirst bool) (ops.Args, string, error) {
	file := c.String("file")
	if docFirst && len(pos) > 0 && strings.HasSuffix(pos[0], engine.Ext) {
		if file != "" {
			return nil, "", errs.New(errs.Usage, "the document is given twice: -f %s and %s", file, pos[0]).WithArg("file")
		}
		file, pos = pos[0], pos[1:]
	}
	args, err := ops.Build(own, pos, flags)
	if err != nil {
		return nil, "", err
	}
	path, err := engine.ResolveFile(file, st.cfg.getenv("PIXOPHER_FILE"))
	if err != nil {
		return nil, "", err
	}
	return args, path, nil
}

// writer is the backend a command writes through: the configured one, which
// forwards to a running server, or direct mode with --no-server.
func (st *state) writer(c ops.Args) engine.Backend {
	if c.Bool("no-server") {
		return engine.Direct{}
	}
	return st.cfg.backend
}

// options turns the parsed common flags of a mutating command into engine
// options.
func (st *state) options(c ops.Args) engine.Options {
	return command.Options(c, st.cfg.getenv("PIXOPHER_AUTHOR"), st.cfg.now)
}

// runCreate runs a creating op such as new: the document is the op's
// own file positional, so there is no file resolution.
func (st *state) runCreate(cmd *cobra.Command, op ops.Creator, c ops.Args, pos []string, flags map[string]string) error {
	spec := op.Spec()
	args, err := ops.Build(spec.Args, pos, flags)
	if err != nil {
		return err
	}
	opt := engine.Options{DryRun: c.Bool("dry-run"), Force: c.Bool("force"), Now: st.cfg.now}
	call := ops.Call{Op: op, Args: args, Line: ops.Format(spec, args)}
	if err := ops.Inline(&call, fileReader(cmd, spec)); err != nil {
		return err
	}
	res, err := st.writer(c).Create(args.String("file"), call, opt)
	return st.report(cmd, res, err)
}

// runObserve runs an observation op: it loads the document without a
// lock, so it never waits for a writer, and prints the op's report.
func (st *state) runObserve(cmd *cobra.Command, op ops.Observer, args ops.Args, path string) error {
	d, err := st.cfg.backend.Load(path)
	if err != nil {
		return st.report(cmd, engine.Result{}, err)
	}
	rep, err := ops.Observe(op, d, args)
	return st.printReport(cmd, rep, err)
}

// runCompare runs a Comparer (diff): like an observation op, with the
// state of the document that its base argument names.
func (st *state) runCompare(cmd *cobra.Command, op ops.Comparer, args ops.Args, path string) error {
	d, base, err := engine.Compare(st.cfg.backend, path, args.String(op.BaseArg()), nil)
	if err != nil {
		return st.report(cmd, engine.Result{}, err)
	}
	rep, err := ops.ObserveAgainst(op, d, base, args)
	return st.printReport(cmd, rep, err)
}

// printReport prints the report of an observation op, or its error.
func (st *state) printReport(cmd *cobra.Command, rep ops.Report, err error) error {
	if err != nil {
		return st.report(cmd, engine.Result{}, err)
	}
	if f, ok := rep.(interface{ Failure() *errs.Error }); ok {
		if e := f.Failure(); e != nil {
			// A failing report (lint --fail-on) is an error, so
			// --json prints only the error envelope, with the report in its
			// details. The human form prints the report first, so the
			// findings are not lost behind the one-line error.
			if !*st.json {
				if _, err := io.WriteString(cmd.OutOrStdout(), rep.Text()); err != nil {
					return &errs.Error{Code: errs.IO, Message: err.Error()}
				}
			}
			return e
		}
	}
	if *st.json {
		return writeReport(cmd.OutOrStdout(), rep)
	}
	if _, err := io.WriteString(cmd.OutOrStdout(), rep.Text()); err != nil {
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	return nil
}

// writeReport writes an observation report as one line of JSON, with
// "ok": true before the report's own fields.
func writeReport(w io.Writer, rep ops.Report) error {
	line, err := ops.ReportJSON(rep)
	if err != nil {
		return err
	}
	if _, err := w.Write(line); err != nil {
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	return nil
}

// report prints a transaction result, or returns its error.
func (st *state) report(cmd *cobra.Command, res engine.Result, err error) error {
	if err != nil {
		if _, ok := errors.AsType[*errs.Error](err); !ok {
			// Every engine error is structured; anything else comes from
			// the file system.
			err = &errs.Error{Code: errs.IO, Message: err.Error()}
		}
		return err
	}
	if *st.json {
		return writeJSON(cmd.OutOrStdout(), res)
	}
	return printResult(cmd.OutOrStdout(), cmd.ErrOrStderr(), res)
}

// printResult writes the human form of a transaction result:
// `ok rev 13  +24px  bbox 6,1 4,3`, with `  undid t_0012` for an undo
// (`redid` for a redo), `  (dry run)` appended for a dry run, and warnings
// on stderr.
func printResult(out, errOut io.Writer, res engine.Result) error {
	line := fmt.Sprintf("ok rev %d  +%dpx", res.Rev, res.Changed)
	if len(res.BBox) == 4 {
		line += fmt.Sprintf("  bbox %d,%d %d,%d", res.BBox[0], res.BBox[1], res.BBox[2], res.BBox[3])
	}
	if im := res.Imported; im != nil {
		line += fmt.Sprintf("  size %dx%d", im.Size[0], im.Size[1])
		if im.Scale > 0 {
			line += fmt.Sprintf("  scale %d", im.Scale)
		}
		line += fmt.Sprintf("  colors %d", im.Colors)
	}
	if len(res.Undone) > 0 {
		line += "  undid " + txList(res.Undone)
	}
	if len(res.Redone) > 0 {
		line += "  redid " + txList(res.Redone)
	}
	if res.Restored != nil {
		line += fmt.Sprintf("  restored rev %d", *res.Restored)
	}
	if res.Checkpoint != "" {
		line += "  checkpoint " + ops.Quote(res.Checkpoint)
	}
	if res.DryRun {
		line += "  (dry run)"
	}
	// What the lines of a script made or fixed, or lint fix by itself.
	lines := []string{line}
	for _, name := range slices.Sorted(maps.Keys(res.Ramps)) {
		lines = append(lines, fmt.Sprintf("ramp %s  %s", name, res.Ramps[name].Text()))
	}
	if res.Fixed != nil {
		lines = append(lines, fixedText(res.Fixed))
	}
	for _, w := range res.Warnings {
		_, _ = fmt.Fprintf(errOut, "warning: %s\n", w)
	}
	if _, err := fmt.Fprintln(out, strings.Join(lines, "\n")); err != nil {
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	return nil
}

// fixedText is what lint fix changed: `fixed orphan-pixel 3, doubled-line 1`.
func fixedText(fixed []ops.RuleCount) string {
	if len(fixed) == 0 {
		return "fixed nothing"
	}
	parts := make([]string, len(fixed))
	for i, f := range fixed {
		parts[i] = fmt.Sprintf("%s %d", f.Rule, f.Count)
	}
	return "fixed " + strings.Join(parts, ", ")
}

// txList is the distinct tx ids of ts, in order, comma-separated.
func txList(ts []engine.Target) string {
	var ids []string
	for _, t := range ts {
		if !slices.Contains(ids, t.Tx) {
			ids = append(ids, t.Tx)
		}
	}
	return strings.Join(ids, ", ")
}

// longHelp is the summary followed by one line per positional argument.
func longHelp(spec ops.Spec) string {
	var b strings.Builder
	b.WriteString(spec.Summary)
	width := 0
	for _, a := range spec.Args {
		if !a.Flag {
			width = max(width, len(a.Name))
		}
	}
	if width == 0 {
		return b.String()
	}
	b.WriteString("\n\nArguments:\n")
	for _, a := range spec.Args {
		if a.Flag {
			continue
		}
		line := fmt.Sprintf("  %-*s  %s", width, a.Name, guide.TypeText(a))
		if a.Help != "" {
			line += "; " + a.Help
		}
		if a.Default != "" {
			line += fmt.Sprintf(" (default %s)", a.Default)
		}
		b.WriteString(line + "\n")
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func examples(spec ops.Spec) string {
	lines := make([]string, len(spec.Examples))
	for i, e := range spec.Examples {
		lines[i] = "  pxo " + e
	}
	return strings.Join(lines, "\n")
}

// helpValue shows a flag's kind and default in help. Generated commands
// parse flags with ops.Split, so Set is never used for parsing.
type helpValue struct {
	kind ops.ArgKind
	text string
}

func (v *helpValue) String() string     { return v.text }
func (v *helpValue) Set(s string) error { v.text = s; return nil }
func (v *helpValue) Type() string       { return v.kind.String() }

func addHelpFlag(fs *pflag.FlagSet, a ops.ArgSpec) {
	help := a.Help
	if a.Kind == ops.KindEnum {
		help = strings.TrimSpace(help + " (one of: " + strings.Join(a.Enum, ", ") + ")")
	}
	if a.Kind == ops.KindBool {
		fs.BoolP(a.Name, a.Short, a.Default == "true", help)
		return
	}
	fs.VarP(&helpValue{kind: a.Kind, text: a.Default}, a.Name, a.Short, help)
}
