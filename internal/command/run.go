package command

import (
	"time"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/script"
)

// maxPace is the longest --pace delay. Pacing is cosmetic, so a longer one
// is a mistake.
const maxPace = 10 * time.Second

// RunSpec is run, which applies a batch script through the engine, so like
// undo it is not a registry op. Its arguments parse with ops.Split like a
// generated command's.
var RunSpec = ops.Spec{
	Name:    "run",
	Group:   "batch",
	Summary: "Apply a batch script as one transaction",
	Args: []ops.ArgSpec{
		{Name: "script", Kind: ops.KindString, Help: "script file, or - for stdin (default: stdin)"},
		{Name: "pace", Kind: ops.KindString, Flag: true, Help: "delay between ops for viewers of a served document, such as 40ms"},
		{Name: "continue-on-error", Kind: ops.KindBool, Flag: true, Help: "skip lines that fail and report them as warnings"},
	},
	Examples: []string{"run draw.pxs -m 'block in'", "run - < draw.pxs", "run draw.pxs --continue-on-error --json"},
}

// Run applies the batch script that read returns to the document at path
// through b, with the arguments of RunSpec. opt.Message captions the steps
// that have no `--- message`. The arguments are checked before the script is
// read. file reads the files that lines name (palette load).
func Run(b engine.Backend, reg *ops.Registry, path string, read func() (string, error), file ops.ReadFile, args ops.Args, opt engine.Options) (engine.Result, error) {
	steps, err := runSteps(reg, read, file, args, &opt)
	if err != nil {
		return engine.Result{}, err
	}
	return b.Apply(path, steps, opt)
}

func runSteps(reg *ops.Registry, read func() (string, error), file ops.ReadFile, args ops.Args, opt *engine.Options) ([]engine.Step, error) {
	opt.ContinueOnError = args.Bool("continue-on-error")
	pace, err := pace(args)
	if err != nil {
		return nil, err
	}
	// Only `serve` has viewers to pace for. In direct mode nothing sets
	// opt.OnOp and the script runs at full speed.
	opt.Pace = pace
	src, err := read()
	if err != nil {
		return nil, err
	}
	parsed, err := script.Parse(src, reg, file, opt.ContinueOnError)
	if err != nil {
		return nil, err
	}
	steps := make([]engine.Step, len(parsed))
	for i, s := range parsed {
		if s.Msg == "" {
			s.Msg = opt.Message
		}
		steps[i] = engine.Step{Msg: s.Msg, Calls: s.Calls}
	}
	return steps, nil
}

// pace reads --pace; 0 when it is not given.
func pace(args ops.Args) (time.Duration, error) {
	if !args.Has("pace") {
		return 0, nil
	}
	d, err := time.ParseDuration(args.String("pace"))
	if err != nil || d < 0 || d > maxPace {
		return 0, errs.New(errs.Usage, "bad pace %q", args.String("pace")).
			WithHint("pace is a duration from 0 to %s, such as 40ms", maxPace).WithArg("pace")
	}
	return d, nil
}
