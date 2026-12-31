// Package cli builds the cobra command tree: commands generated from the op
// registry plus the non-op commands such as version, use and completion.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/server"
	"github.com/CeyhunBoran/pixopher/internal/tui"
)

// config is what commands take from the outside world, so tests can
// replace it.
type config struct {
	ops     *ops.Registry
	backend engine.Backend
	getenv  func(string) string
	now     func() time.Time
	stdin   io.Reader // run's script when it names none; os.Stdin when nil
	// ctx ends serve; context.Background when nil. serving, when set, is
	// called once serve is listening.
	ctx     context.Context
	serving func()
	// open shows a URL in the user's browser, for serve --open.
	open func(url string) error

	// isTerminal and watch are what the viewer needs from the terminal:
	// whether stdout is one, and showing a model on it.
	isTerminal func(io.Writer) bool
	watch      func(tui.Model, string, engine.Backend) error
	replay     func(tui.Model, *tui.Player) error
	// tmuxOption reads an option of the tmux pane the viewer runs in, with
	// what it inherits; nil leaves tmux unasked.
	tmuxOption func(name string) (string, error)
	// otherInstall is the warning of version about the program's other
	// name, or ""; nil doesn't look.
	otherInstall func() string
}

func defaultConfig() config {
	return config{
		ops: ops.Default, getenv: os.Getenv, now: time.Now,
		isTerminal: isTerminal, watch: tui.Run, replay: tui.Replay, open: openBrowser,
		tmuxOption: tmuxOption, otherInstall: findOtherInstall,
	}
}

// state is shared by the commands of one run.
type state struct {
	cfg config
	// json is set once a command has read its flags; until then a failing
	// run scans the raw arguments to decide how to print the error.
	json *bool
}

// NewRoot returns the root command for the built-in ops. Build information
// is printed by the version command.
func NewRoot(info BuildInfo) *cobra.Command {
	return newRoot(info, &state{cfg: defaultConfig()})
}

func newRoot(info BuildInfo, st *state) *cobra.Command {
	if st.cfg.backend == nil {
		st.cfg.backend = &server.Client{Getenv: st.cfg.getenv, Build: info.String()}
	}
	root := &cobra.Command{
		Use:   "pixopher",
		Short: "A pixel art CLI for agents to draw with while humans watch live",
		// Execute prints errors once, in the format --json asks for.
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	// --version is the same line as the version command, as plain text. The
	// flag is declared here, with no -v, so cobra does not add its own.
	root.Version = info.String()
	root.SetVersionTemplate("{{.Version}}\n")
	root.Flags().Bool("version", false, "print the version, like the version command")
	root.PersistentFlags().Bool("json", false, "machine-readable output (PIXOPHER_JSON=1 turns it on everywhere)")
	// cobra would put its suggestions into the message, on lines of their own.
	root.DisableSuggestions = true
	root.SetFlagErrorFunc(func(c *cobra.Command, err error) error {
		e := &errs.Error{Code: errs.Usage, Message: err.Error()}
		if unknown, ok := errors.AsType[*pflag.NotExistError](err); ok {
			var names []string
			c.Flags().VisitAll(func(f *pflag.Flag) { names = append(names, f.Name) })
			e.Hint = ops.FlagHint(unknown.GetSpecifiedName(), names)
		}
		return e
	})
	root.AddCommand(newVersionCmd(info, st), newUseCmd(st))
	root.AddCommand(newHistoryCmds(st)...)
	groupCommand(root, "palette").AddCommand(newPaletteSaveCmd(st), newPaletteLibraryCmd(st))
	groupCommand(root, "tileset").AddCommand(newAutotileCmd(st))
	root.AddCommand(newExportCmd(info, st), newLookCmd(st), newRunCmd(st), newWatchCmd(st), newReplayCmd(st), newServeCmd(info, st), newMCPCmd(info, st))
	root.AddCommand(newSchemaCmd(st), newGuideCmd(st), newDocsCmd(st))
	addCompletionCmds(root)
	root.SetHelpCommand(newHelpCmd(st))
	for _, op := range st.cfg.ops.All() {
		addOpCommand(root, op, st)
	}
	return root
}

// Execute runs the command tree with args (without the program name) and
// returns the process exit code (docs/cli.md#exit-codes-done).
func Execute(info BuildInfo, args []string, stdout, stderr io.Writer) int {
	return execute(info, defaultConfig(), args, stdout, stderr)
}

func execute(info BuildInfo, cfg config, args []string, stdout, stderr io.Writer) int {
	st := &state{cfg: cfg}
	root := newRoot(info, st)
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	if cfg.stdin != nil {
		root.SetIn(cfg.stdin)
	}
	if cfg.ctx != nil {
		root.SetContext(cfg.ctx)
	}
	cmd, err := root.ExecuteC()
	if err == nil {
		return errs.ExitOK
	}
	e, ok := errors.AsType[*errs.Error](err)
	if !ok {
		// Errors that are not ours come from cobra: unknown commands and
		// wrong argument counts.
		e = &errs.Error{Code: errs.Usage, Message: err.Error()}
		var name string
		if n, _ := fmt.Sscanf(e.Message, "unknown command %q", &name); n == 1 {
			e.Hint = commandHint(root, name)
		}
	}
	if e.Code == errs.Usage && e.Hint == "" && cmd != nil {
		e.Hint = fmt.Sprintf("see `%s --help`", cmd.CommandPath())
	}
	if st.jsonOn(cmd, args) {
		_ = writeJSON(stdout, struct {
			OK    bool        `json:"ok"`
			Error *errs.Error `json:"error"`
		}{false, e})
	} else {
		_, _ = fmt.Fprintf(stderr, "error[%s]: %s\n", e.Code, e.Message)
		if e.Hint != "" {
			_, _ = fmt.Fprintf(stderr, "hint: %s\n", e.Hint)
		}
	}
	return errs.ExitCode(e.Code)
}

// positionals checks a plain command's positional arguments the way
// generated commands do: a missing or extra one is a usage error, and arg
// names the missing one.
func positionals(names ...string) cobra.PositionalArgs {
	return func(_ *cobra.Command, args []string) error {
		if len(args) < len(names) {
			n := names[len(args)]
			return errs.New(errs.Usage, "missing argument <%s>", n).WithArg(n)
		}
		if len(args) > len(names) {
			return errs.New(errs.Usage, "unexpected argument %q", args[len(names)])
		}
		return nil
	}
}

// jsonOn reports whether output is JSON: an explicit --json flag wins, then
// PIXOPHER_JSON. When cmd's flags were not (fully) parsed, as for an
// unknown command or a bad flag, args are scanned for --json instead.
func (st *state) jsonOn(cmd *cobra.Command, args []string) bool {
	if st.json != nil {
		return *st.json
	}
	if cmd != nil && cmd.Flags().Parsed() {
		if f := cmd.Flags().Lookup("json"); f != nil && f.Changed {
			return f.Value.String() == "true"
		}
	}
	for _, a := range args {
		if a == "--" {
			break
		}
		if a == "--json" {
			return true
		}
		if v, ok := strings.CutPrefix(a, "--json="); ok {
			if b, err := strconv.ParseBool(v); err == nil {
				return b
			}
		}
	}
	return st.envJSON()
}

// envJSON reports whether PIXOPHER_JSON is true (1, t, true, ... as
// strconv.ParseBool reads it).
func (st *state) envJSON() bool {
	b, _ := strconv.ParseBool(st.cfg.getenv("PIXOPHER_JSON"))
	return b
}

// writeJSON writes v as one line of JSON. HTML characters are not escaped,
// so hints such as `<file>` stay readable.
func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	return nil
}
