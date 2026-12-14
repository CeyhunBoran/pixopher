package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// Flags every generated command takes besides its op's own
// (docs/cli.md#common-flags-all-mutating-commands). --json is also a
// persistent root flag, so help lists it under the global flags.
var (
	fileFlag = ops.ArgSpec{
		Name: "file", Short: "f", Kind: ops.KindString, Flag: true,
		Help: "document to act on (default: $PIXOPHER_FILE, the file set by use, or the only *.pxo here)",
	}
	jsonFlag    = ops.ArgSpec{Name: "json", Kind: ops.KindBool, Flag: true}
	mutateFlags = []ops.ArgSpec{
		{Name: "message", Short: "m", Kind: ops.KindString, Flag: true, Help: "caption for this transaction"},
		{Name: "as", Kind: ops.KindString, Flag: true, Help: "author label (default $PIXOPHER_AUTHOR or cli)"},
		{Name: "expect-rev", Kind: ops.KindInt, Flag: true, Help: "fail with rev_conflict unless the document is at this rev"},
		dryRunFlag,
		noServerFlag,
	}
	noServerFlag = ops.ArgSpec{Name: "no-server", Kind: ops.KindBool, Flag: true, Help: "don't forward to a running serve daemon"}
	dryRunFlag   = ops.ArgSpec{Name: "dry-run", Kind: ops.KindBool, Flag: true, Help: "report the change without writing anything"}
	// Creating ops (D39) take no -f: the file is their own positional.
	// They write no history entry, so -m, --as and --expect-rev don't apply.
	createFlags = []ops.ArgSpec{
		dryRunFlag,
		noServerFlag,
		{Name: "force", Kind: ops.KindBool, Flag: true, Help: "replace an existing document and remove its history"},
	}
)

// addOpCommand adds the command generated from op's spec. A name with
// spaces, such as "palette add", becomes a subcommand of a group command.
// It panics on specs it can't turn into a command (a flag that clashes
// with a common one), which any test that builds the tree catches.
func addOpCommand(root *cobra.Command, op ops.Op, st *state) {
	spec := op.Spec()
	common := append([]ops.ArgSpec{fileFlag, jsonFlag}, mutateFlags...)
	helpFlags := append([]ops.ArgSpec{fileFlag}, mutateFlags...)
	// ops.Registry.Register has checked that the op implements what its
	// spec says: Mutator, Creator or Observer (D52).
	switch {
	case !spec.Mutates:
		// Observation ops only read (D38, D52): no -m, --as, --expect-rev
		// or --dry-run.
		common = []ops.ArgSpec{fileFlag, jsonFlag}
		helpFlags = []ops.ArgSpec{fileFlag}
	case spec.Creates:
		common = append([]ops.ArgSpec{jsonFlag}, createFlags...)
		helpFlags = createFlags
	}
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
		Use:     useLine(words[len(words)-1], spec),
		Short:   spec.Summary,
		Long:    longHelp(spec),
		Example: examples(spec),
		Args:    cobra.ArbitraryArgs,
		// ops.Split parses the flags, so batch scripts and the CLI read
		// arguments the same way and negative coordinates (-2,-2) are not
		// mistaken for flags. The flag set below only feeds help.
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, tokens []string) error {
			return st.runOp(cmd, op, common, tokens)
		},
	}
	for _, a := range append(slices.Clone(spec.Args), helpFlags...) {
		if a.Flag {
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
	c := &cobra.Command{Use: name, Short: name + " commands", Args: cobra.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		return c.Help()
	}}
	parent.AddCommand(c)
	return c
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
	if spec.Creates {
		return st.runCreate(cmd, op.(ops.Creator), c, pos, flags)
	}
	// A Comparer's document is its first positional only when a second one
	// follows: `diff cur.pxo old.pxo`. A lone .pxo is what to compare with.
	cmp, isCmp := op.(ops.Comparer)
	docFirst := !isCmp || len(pos) > 1
	args, path, err := st.resolveDoc(spec.Args, c, pos, flags, docFirst)
	if g, ok := gridArg(spec); ok && ops.Missing(err, g) {
		// A grid that is not on the command line comes from stdin (D64).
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
	res, err := st.writer(c).Apply(path, []engine.Step{{Msg: c.String("message"), Calls: []ops.Call{call}}}, st.options(c))
	return st.report(cmd, res, err)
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
	pos, flags, err := ops.Split(append(slices.Clone(common), own...), tokens)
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
// never the document, so a Comparer's lone file is its base (D115).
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
	opt := engine.Options{Author: c.String("as"), DryRun: c.Bool("dry-run"), Message: c.String("message"), Now: st.cfg.now}
	if opt.Author == "" {
		opt.Author = st.cfg.getenv("PIXOPHER_AUTHOR")
	}
	if c.Has("expect-rev") {
		n := c.Int("expect-rev")
		opt.ExpectRev = &n
	}
	return opt
}

// runCreate runs a creating op such as new (D39): the document is the op's
// own file positional, so there is no file resolution.
func (st *state) runCreate(cmd *cobra.Command, op ops.Creator, c ops.Args, pos []string, flags map[string]string) error {
	spec := op.Spec()
	args, err := ops.Build(spec.Args, pos, flags)
	if err != nil {
		return err
	}
	opt := engine.Options{DryRun: c.Bool("dry-run"), Force: c.Bool("force"), Now: st.cfg.now}
	call := ops.Call{Op: op, Args: args, Line: ops.Format(spec, args)}
	res, err := st.writer(c).Create(args.String("file"), call, opt)
	return st.report(cmd, res, err)
}

// runObserve runs an observation op (D38): it loads the document without a
// lock, so it never waits for a writer, and prints the op's report.
func (st *state) runObserve(cmd *cobra.Command, op ops.Observer, args ops.Args, path string) error {
	d, err := st.cfg.backend.Load(path)
	if err != nil {
		return st.report(cmd, engine.Result{}, err)
	}
	rep, err := ops.Observe(op, d, args)
	return st.printReport(cmd, rep, err)
}

// runCompare runs a Comparer (diff, D115): like an observation op, with the
// state of the document that its base argument names.
func (st *state) runCompare(cmd *cobra.Command, op ops.Comparer, args ops.Args, path string) error {
	d, base, err := engine.Compare(st.cfg.backend, path, args.String(op.BaseArg()))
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
			// A failing report (lint --fail-on, D111) is an error, so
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
// "ok": true before the report's own fields (D52).
func writeReport(w io.Writer, rep ops.Report) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(rep); err != nil {
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	body := bytes.TrimSpace(buf.Bytes())
	if len(body) < 2 || body[0] != '{' {
		return &errs.Error{Code: errs.IO, Message: fmt.Sprintf("report %T is not a JSON object", rep)}
	}
	line := []byte(`{"ok":true`)
	if rest := body[1:]; string(rest) != "}" {
		line = append(line, ',')
		line = append(line, rest...)
	} else {
		line = append(line, '}')
	}
	line = append(line, '\n')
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
	if len(res.Undone) > 0 {
		line += "  undid " + txList(res.Undone)
	}
	if len(res.Redone) > 0 {
		line += "  redid " + txList(res.Redone)
	}
	if res.DryRun {
		line += "  (dry run)"
	}
	for _, w := range res.Warnings {
		_, _ = fmt.Fprintf(errOut, "warning: %s\n", w)
	}
	if _, err := fmt.Fprintln(out, line); err != nil {
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	return nil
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

// useLine is the usage line: `rect <at> <size> <color> [--fill]`-style,
// with `[name]` for optional and `...` for repeated positionals. Cobra
// appends [flags].
func useLine(name string, spec ops.Spec) string {
	parts := []string{name}
	var group, tail []string
	required, least := false, 0
	for _, a := range spec.Args {
		switch {
		case a.Flag:
		case a.Repeat:
			group = append(group, "<"+a.Name+">")
			required, least = a.Required, a.Min
		case len(group) > 0:
			tail = append(tail, "<"+a.Name+">")
		case a.Required:
			parts = append(parts, "<"+a.Name+">")
		default:
			parts = append(parts, "["+a.Name+"]")
		}
	}
	if len(group) > 0 {
		// A repeat group (D40): `<at> <color> [<at> <color> ...]`, written
		// Min times when it has a minimum (D65).
		one := strings.Join(group, " ")
		if required {
			for range max(least, 1) {
				parts = append(parts, one)
			}
		}
		parts = append(parts, "["+one+" ...]")
	}
	return strings.Join(append(parts, tail...), " ")
}

var kindHelp = map[ops.ArgKind]string{
	ops.KindString:    "text",
	ops.KindInt:       "integer",
	ops.KindPoint:     "point x,y",
	ops.KindSize:      "size w,h or wxh",
	ops.KindRect:      "rect x,y,w,h or x,y w,h",
	ops.KindColor:     "color: key, name, ramp step, #hex or .",
	ops.KindEnum:      "one of",
	ops.KindGrid:      "letter grid",
	ops.KindArea:      "rect x,y,w,h or x,y w,h, or one pixel x,y",
	ops.KindHalfPoint: "point x,y on pixel edges, whole or .5 (pixel x spans x..x+1)",
	ops.KindNumber:    "decimal number",
	ops.KindMask:      "%region, or a layer name or index",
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
		kind := kindHelp[a.Kind]
		if a.Kind == ops.KindEnum {
			kind += " " + strings.Join(a.Enum, ", ")
		}
		line := fmt.Sprintf("  %-*s  %s", width, a.Name, kind)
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
