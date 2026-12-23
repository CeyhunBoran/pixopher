package command

import (
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/export"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// timelapseOnly are the export flags that only go with --timelapse.
var timelapseOnly = []string{"fps", "from", "to", "per-tx", "per-pixel", "captions", "duration", "hold-last"}

// notWithTimelapse are the export flags a timelapse has no use for: it is
// always the composite of the visible layers in the document's colors.
var notWithTimelapse = []string{"rgba", "tag", "all-frames", "layer", "composite", "each-layer", "include-hidden",
	"variant", "variants", "sheet", "cols", "atlas", "atlas-format", "css-vars", "bg", "quality", "sizes", "resample"}

// Timelapse renders the history of the document at path as a GIF, for
// export --timelapse. Like Export it writes nothing.
func Timelapse(b engine.Backend, path string, args ops.Args) (files []File, warnings []string, err error) {
	out := args.String("out")
	if f := args.String("format"); f != "" && f != "gif" || f == "" && strings.ToLower(filepath.Ext(out)) != ".gif" {
		return nil, nil, errs.New(errs.UnsupportedFormat, "a timelapse is a gif, not %q", out).
			WithHint("name the output .gif").WithArg("out")
	}
	for _, f := range notWithTimelapse {
		if given(args, f) {
			return nil, nil, errs.New(errs.Usage, "--%s doesn't go with --timelapse", f).WithArg(f)
		}
	}
	opt, err := timelapseOptions(args)
	if err != nil {
		return nil, nil, err
	}
	frame := "all"
	if opt.Frame >= 0 {
		frame = strconv.Itoa(opt.Frame)
	}
	// The values of an export of every layer in the document's own colors,
	// which is what a timelapse shows.
	if out, err = expand(out, "out", map[string]string{
		"name": docName(path), "frame": frame, "tag": "all", "layer": "composite",
		"variant": doc.BaseVariant, "scale": strconv.Itoa(opt.Scale),
	}); err != nil {
		return nil, nil, err
	}
	if err := notDocument(out, "out"); err != nil {
		return nil, nil, err
	}
	d, chain, err := b.History(path)
	if err != nil {
		return nil, nil, err
	}
	data, warnings, err := engine.TimelapseGIF(d, chain, opt, args.Int("loop"))
	if err != nil {
		return nil, nil, err
	}
	return []File{{out, data, "out"}}, warnings, nil
}

// timelapseOptions reads and checks the flags of a timelapse.
func timelapseOptions(args ops.Args) (engine.TimelapseOptions, error) {
	opt := engine.TimelapseOptions{
		From: -1, To: -1, FPS: engine.DefaultFPS, Duration: engine.DefaultDuration, HoldLast: engine.DefaultHoldLast,
		Frame: -1, Scale: args.Int("scale"), Captions: args.Bool("captions"), MaxSide: export.MaxSide,
		PerTx: args.Bool("per-tx"), PerPixel: args.Bool("per-pixel"),
	}
	if opt.PerTx && opt.PerPixel {
		return opt, errs.New(errs.Usage, "use only one of --per-tx and --per-pixel").WithArg("per-tx")
	}
	if opt.Scale < 1 || opt.Scale > export.MaxScale {
		return opt, errs.New(errs.Usage, "scale must be 1 to %d, not %d", export.MaxScale, opt.Scale).WithArg("scale")
	}
	if args.Has("loop") && args.Int("loop") < 0 {
		return opt, errs.New(errs.Usage, "--loop must be 0 or more, not %d", args.Int("loop")).WithArg("loop")
	}
	if args.Has("fps") {
		if opt.FPS = args.Int("fps"); opt.FPS < 1 || opt.FPS > engine.MaxFPS {
			return opt, errs.New(errs.Usage, "fps must be 1 to %d, not %d", engine.MaxFPS, opt.FPS).WithArg("fps")
		}
	}
	for _, f := range []struct {
		name string
		to   *int
	}{{"from", &opt.From}, {"to", &opt.To}} {
		if args.Has(f.name) {
			if *f.to = args.Int(f.name); *f.to < 0 {
				return opt, errs.New(errs.Usage, "--%s must be a rev, 0 or more", f.name).WithArg(f.name)
			}
		}
	}
	if opt.From >= 0 && opt.To >= 0 && opt.From > opt.To {
		return opt, errs.New(errs.Usage, "--from %d is after --to %d", opt.From, opt.To).WithArg("from")
	}
	if args.Has("frame") {
		n, err := strconv.Atoi(args.String("frame"))
		if err != nil || n < 0 {
			return opt, errs.New(errs.Usage, "with --timelapse, --frame is a frame index, not %q", args.String("frame")).WithArg("frame")
		}
		opt.Frame = n
	}
	for _, f := range []struct {
		name     string
		to       *time.Duration
		min, max time.Duration
		hint     string
	}{
		{"duration", &opt.Duration, time.Second, engine.MaxDuration, "a duration from 1s to 10m, such as 30s, or 0 for no limit"},
		{"hold-last", &opt.HoldLast, 0, engine.MaxHoldLast, "a duration from 0 to 1m, such as 2s"},
	} {
		if !args.Has(f.name) {
			continue
		}
		v, err := time.ParseDuration(args.String(f.name))
		if err == nil && (v == 0 || v >= f.min && v <= f.max) {
			*f.to = v
			continue
		}
		return opt, errs.New(errs.Usage, "bad --%s %q", f.name, args.String(f.name)).WithHint("%s", f.hint).WithArg(f.name)
	}
	return opt, nil
}
