package command

import (
	"fmt"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// undo, redo, log, checkpoint and restore work on the history log rather
// than through an op's Apply, so they are engine commands, not registry ops.
// Their
// arguments still parse with ops.Split, like generated commands.
var (
	countArg = ops.ArgSpec{Name: "n", Kind: ops.KindInt, Default: "1", Help: "how many transactions (entries with --step)"}
	stepFlag = ops.ArgSpec{Name: "step", Kind: ops.KindBool, Flag: true, Help: "count history entries (steps of a run) instead of transactions"}
	UndoSpec = ops.Spec{
		Name:    "undo",
		Group:   "history",
		Summary: "Undo your last transactions",
		Args: []ops.ArgSpec{
			countArg, stepFlag,
			{Name: "any", Kind: ops.KindBool, Flag: true, Help: "undo the latest transactions by anyone, not only yours"},
			{Name: "force", Kind: ops.KindBool, Flag: true, Help: "undo even when later changes touched the same pixels or header"},
		},
		Examples: []string{"undo", "undo 3", "undo --step", "undo --any --as reviewer"},
	}
	RedoSpec = ops.Spec{
		Name:    "redo",
		Group:   "history",
		Summary: "Redo what you last undid",
		Args: []ops.ArgSpec{
			countArg, stepFlag,
			{Name: "force", Kind: ops.KindBool, Flag: true, Help: "redo even when later changes touched the same pixels or header"},
		},
		Examples: []string{"redo", "redo 2", "redo --step"},
	}
	CheckpointSpec = ops.Spec{
		Name:    "checkpoint",
		Group:   "history",
		Summary: "Name the document as it is now, to restore it later",
		Args: []ops.ArgSpec{{Name: "name", Kind: ops.KindString, Required: true,
			Help: fmt.Sprintf("1 to %d printable characters, not only digits; a name used before moves here", history.MaxCheckpointName)}},
		Examples: []string{`checkpoint "before arms"`, "checkpoint base --json"},
	}
	RestoreSpec = ops.Spec{
		Name:    "restore",
		Group:   "history",
		Summary: "Bring the document back to a rev or a checkpoint, as one change that undo takes back",
		Args: []ops.ArgSpec{{Name: "to", Kind: ops.KindString, Required: true,
			Help: "a rev from `pxo log`, or a checkpoint's name"}},
		Examples: []string{`restore "before arms"`, "restore 12", "restore 0 --dry-run --json"},
	}
	LogSpec = ops.Spec{
		Name:     "log",
		Group:    "history",
		Summary:  "Show the document's history, newest first",
		Args:     []ops.ArgSpec{{Name: "limit", Kind: ops.KindInt, Flag: true, Default: "20", Help: "how many entries to show; 0 shows all"}},
		Examples: []string{"log", "log --limit 5 --json"},
	}
)

// ReplaySpec is replay, which plays the history log in the terminal viewer,
// rebuilt from the log's deltas. It works on the history log rather than
// through an op's Apply, so it is not a registry op.
var ReplaySpec = ops.Spec{
	Name:    "replay",
	Group:   "history",
	Summary: "Play the document's history in the terminal, step by step",
	Args: []ops.ArgSpec{
		{Name: "from", Kind: ops.KindInt, Flag: true, Help: "the first rev (default: the oldest the log reaches)"},
		{Name: "to", Kind: ops.KindInt, Flag: true, Help: "the last rev (default: the document's)"},
		{Name: "speed", Kind: ops.KindString, Flag: true, Default: "1x",
			Help: "how fast: 1x shows each step for half a second, 2x for a quarter; 0.1x to 100x"},
		{Name: "mode", Kind: ops.KindEnum, Flag: true, Enum: []string{"auto", "halfblock", "kitty", "ascii"}, Default: "auto",
			Help: "how to draw, as for watch"},
	},
	Examples: []string{"replay", "replay --from 12 --speed 4x", "replay hero.pxo --mode ascii"},
}

// Undo runs undo, or redo, with the arguments of its spec.
func Undo(b engine.Backend, path string, args ops.Args, redo bool, opt engine.Options) (engine.Result, error) {
	n := args.Int("n")
	if n < 1 {
		return engine.Result{}, errs.New(errs.Usage, "n must be at least 1, not %d", n).WithArg("n")
	}
	return b.Undo(path, history.Request{
		Redo: redo, N: n, Step: args.Bool("step"), Any: args.Bool("any"), Force: args.Bool("force"),
	}, opt)
}

// LogResult is the --json output of log.
type LogResult struct {
	OK       bool               `json:"ok"`
	Rev      int                `json:"rev"`
	Entries  []history.LogEntry `json:"entries"`
	Warnings []string           `json:"warnings"`
}

// Log reads the history of the document at path, newest first.
func Log(b engine.Backend, path string, args ops.Args) (*LogResult, error) {
	limit := args.Int("limit")
	if limit < 0 {
		return nil, errs.New(errs.Usage, "limit must be 0 or more, not %d", limit).WithArg("limit")
	}
	d, chain, err := b.History(path)
	if err != nil {
		return nil, err
	}
	warnings := chain.Warnings
	if warnings == nil {
		warnings = []string{}
	}
	if gap := chain.Oldest(d.Rev); gap < d.Rev && gap >= chain.Entries[0].Rev {
		warnings = append(warnings, fmt.Sprintf("the history log has no entry for rev %d, so no rev before it can be restored", gap))
	}
	return &LogResult{true, d.Rev, chain.Log(limit), warnings}, nil
}
