package cli

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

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
	"variant", "variants", "sheet", "cols", "atlas", "atlas-format", "css-vars"}

// exportTimelapse writes the history of the document at path as a GIF
// (D155): `export --timelapse out.gif`.
func (st *state) exportTimelapse(cmd *cobra.Command, args ops.Args, path string) error {
	out := args.String("out")
	if f := args.String("format"); f != "" && f != "gif" || f == "" && strings.ToLower(filepath.Ext(out)) != ".gif" {
		return errs.New(errs.UnsupportedFormat, "a timelapse is a gif, not %q", out).
			WithHint("name the output .gif").WithArg("out")
	}
	for _, f := range notWithTimelapse {
		if given(args, f) {
			return errs.New(errs.Usage, "--%s doesn't go with --timelapse", f).WithArg(f)
		}
	}
	opt, err := timelapseOptions(args)
	if err != nil {
		return err
	}
	d, chain, err := st.cfg.backend.History(path)
	if err != nil {
		return err
	}
	for _, f := range []string{"from", "to"} {
		if args.Has(f) && args.Int(f) > d.Rev {
			return errs.New(errs.OutOfBounds, "--%s %d is after the document's rev %d", f, args.Int(f), d.Rev).WithArg(f)
		}
	}
	if args.Has("from") && args.Int("from") < chain.Oldest(d.Rev) {
		return errs.New(errs.NoHistory, "the history log can't reach rev %d", args.Int("from")).
			WithHint("the oldest rev it reaches is %d", chain.Oldest(d.Rev)).WithArg("from")
	}
	frames, warnings, err := engine.Timelapse(d, chain, opt)
	if err != nil {
		return err
	}
	if b := frames[0].Image.Bounds(); max(b.Dx(), b.Dy()) > export.MaxSide {
		return errs.New(errs.TooLarge, "the timelapse is %dx%d px at --scale %d", b.Dx(), b.Dy(), opt.Scale).
			WithHint("exports are at most %d px a side; use a smaller --scale", export.MaxSide).WithArg("scale")
	}
	gf := make([]export.GIFFrame, len(frames))
	for i, f := range frames {
		gf[i] = export.GIFFrame{Image: f.Image, DurationMS: f.DurationMS, Index: i}
	}
	var buf bytes.Buffer
	ws, err := export.GIF(&buf, gf, export.GIFOptions{Scale: 1, Loop: args.Int("loop")})
	if err != nil {
		if tm, ok := errors.AsType[*export.TooManyColorsError](err); ok {
			return errs.New(errs.TooLarge, "%s", tm.Error()).
				WithHint("a timelapse holds every color its history used; try --from a later rev").WithArg("out")
		}
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	warnings = append(append(append([]string{}, chain.Warnings...), warnings...), ws...)
	if err := writeOutput(out, buf.Bytes()); err != nil {
		return err
	}
	if *st.json {
		return writeJSON(cmd.OutOrStdout(), exportResult{true, []string{out}, warnings})
	}
	for _, w := range warnings {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", w)
	}
	if _, err := fmt.Fprintln(cmd.OutOrStdout(), out); err != nil {
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	return nil
}

// timelapseOptions reads and checks the flags of a timelapse.
func timelapseOptions(args ops.Args) (engine.TimelapseOptions, error) {
	opt := engine.TimelapseOptions{
		From: -1, To: -1, FPS: engine.DefaultFPS, Duration: engine.DefaultDuration, HoldLast: engine.DefaultHoldLast,
		Frame: -1, Scale: args.Int("scale"), Captions: args.Bool("captions"),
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
