package engine

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"strings"
	"time"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/export"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
	"github.com/CeyhunBoran/pixopher/internal/render"
)

// Timelapse limits and defaults (docs/live-view.md#replay-and-timelapse-done).
const (
	DefaultFPS      = 12
	MaxFPS          = 50
	DefaultDuration = 20 * time.Second
	MaxDuration     = 10 * time.Minute
	DefaultHoldLast = 2 * time.Second
	MaxHoldLast     = time.Minute
	// PixelFrames is the most frames --per-pixel splits one step into; a
	// step that changes more pixels shows them in that many even groups.
	PixelFrames = 32
)

// TimelapseOptions say what a timelapse shows.
type TimelapseOptions struct {
	From, To int // revs; From < 0 is the oldest the log reaches, To < 0 the document's
	FPS      int // frames per second, 1 to MaxFPS
	PerTx    bool
	PerPixel bool
	Duration time.Duration // longest the frames before the hold may last; 0 for no limit
	HoldLast time.Duration // how much longer the last frame shows
	Frame    int           // the document frame to show; < 0 for each rev's active frame
	Scale    int
	Captions bool
	// MaxSide is the largest width or height of a frame, checked before
	// any frame is scaled up; 0 for no limit.
	MaxSide int
}

// TimelapseFrame is one frame of a timelapse. Its image has one pixel for each
// of the art: at a large scale, a few hundred enlarged ones would take gigabytes.
type TimelapseFrame struct {
	Image      *image.NRGBA
	Caption    func() *image.NRGBA // draws the strip under the enlarged image; nil without captions
	DurationMS int
}

// state is one picture a timelapse may show: the document once entry
// (an index into the walked entries, -1 for the start) has applied pixels
// of its pixel deltas, all of them when pixels < 0.
type state struct {
	entry  int
	pixels int
}

// Timelapse renders the history of d, the document c was built for, as
// frames: the document at From, then one frame per history
// entry up to To (per transaction with PerTx, a step drawn in up to
// PixelFrames parts with PerPixel), evenly thinned to fit Duration at FPS,
// with the last frame held HoldLast longer. Frames that look the same as
// the one before are merged into it. Each frame is the composite of the
// visible layers, on a canvas as big as the largest rev shown.
func Timelapse(d *doc.Doc, c history.Chain, opt TimelapseOptions) ([]TimelapseFrame, []string, error) {
	from, to := opt.From, opt.To
	if from < 0 {
		from = c.Oldest(d.Rev)
	}
	if to < 0 {
		to = d.Rev
	}
	if from > to {
		return nil, nil, errs.New(errs.Usage, "--from %d is after --to %d", from, to).WithArg("from")
	}
	w, err := history.Walk(d, c, from, to)
	if err != nil {
		return nil, nil, err
	}
	var entries []pxofile.Entry
	for _, e := range c.Entries {
		if e.Rev > from && e.Rev <= to {
			entries = append(entries, e)
		}
	}
	plan, err := timelapsePlan(entries, opt)
	if err != nil {
		return nil, nil, err
	}
	var warnings []string
	delayCS := max((100+opt.FPS/2)/opt.FPS, 1) // GIF delays are in hundredths
	if limit := int(opt.Duration / (time.Duration(delayCS) * 10 * time.Millisecond)); opt.Duration > 0 && len(plan) > max(limit, 2) {
		limit = max(limit, 2)
		warnings = append(warnings, fmt.Sprintf("sped up to fit %s: %d of %d frames kept", opt.Duration, limit, len(plan)))
		plan = thin(plan, limit)
	}

	type shot struct {
		art     *image.NRGBA
		caption string
	}
	shots := make([]shot, 0, len(plan))
	maxW, maxH := w.Doc.W, w.Doc.H
	take := func(caption string) {
		f := opt.Frame
		if f < 0 {
			f = w.Doc.ActiveFrame()
		}
		shots = append(shots, shot{render.Art(w.Doc, f), caption})
		maxW, maxH = max(maxW, w.Doc.W), max(maxH, w.Doc.H)
	}
	next := 0 // the next state of plan to take
	if plan[0].entry < 0 {
		take(fmt.Sprintf("%d start", from))
		next++
	}
	for i := 0; next < len(plan); i++ {
		e, _ := w.Next()
		caption := fmt.Sprintf("%d %s", e.Rev, describe(e))
		_, err := w.Step(func(n, _ int) {
			for next < len(plan) && plan[next].entry == i && plan[next].pixels == n {
				take(caption)
				next++
			}
		})
		if err != nil {
			return nil, nil, err
		}
		for next < len(plan) && plan[next].entry == i && plan[next].pixels < 0 {
			take(caption)
			next++
		}
	}

	if opt.MaxSide > 0 {
		w, h := maxW*opt.Scale, maxH*opt.Scale
		if opt.Captions {
			h += render.CaptionHeight(opt.Scale)
		}
		if max(w, h) > opt.MaxSide {
			return nil, nil, errs.New(errs.TooLarge, "the timelapse would be %dx%d px at --scale %d", w, h, opt.Scale).
				WithHint("frames are at most %d px a side; use a smaller --scale", opt.MaxSide).WithArg("scale")
		}
	}
	var frames []TimelapseFrame
	var strip []byte // of the last frame
	for _, s := range shots {
		f := TimelapseFrame{Image: pad(s.art, maxW, maxH), DurationMS: delayCS * 10}
		same := len(frames) > 0 && bytes.Equal(f.Image.Pix, frames[len(frames)-1].Image.Pix)
		if opt.Captions {
			f.Caption = func() *image.NRGBA { return render.Caption(maxW, max(opt.Scale, 1), s.caption) }
			pix := f.Caption().Pix
			same = same && bytes.Equal(pix, strip)
			strip = pix
		}
		if same {
			frames[len(frames)-1].DurationMS += f.DurationMS
			continue
		}
		frames = append(frames, f)
	}
	frames[len(frames)-1].DurationMS += int(opt.HoldLast / time.Millisecond)
	return frames, warnings, nil
}

// timelapsePlan lists the states a timelapse shows, before thinning: the
// start, then one per entry, per transaction or per group of pixels.
func timelapsePlan(entries []pxofile.Entry, opt TimelapseOptions) ([]state, error) {
	plan := []state{{entry: -1, pixels: -1}}
	for i, e := range entries {
		switch {
		case opt.PerTx:
			if i+1 < len(entries) && entries[i+1].Tx == e.Tx {
				continue // only the last step of a transaction
			}
			plan = append(plan, state{i, -1})
		case opt.PerPixel:
			n, err := history.PixelCount(e)
			if err != nil {
				return nil, err
			}
			if n == 0 {
				plan = append(plan, state{i, -1})
				continue
			}
			parts := min(n, PixelFrames)
			for j := 1; j < parts; j++ {
				plan = append(plan, state{i, (j*n + parts - 1) / parts})
			}
			plan = append(plan, state{i, -1})
		default:
			plan = append(plan, state{i, -1})
		}
	}
	return plan, nil
}

// thin keeps n of the states in plan, evenly spread, the first and the last
// among them.
func thin(plan []state, n int) []state {
	out := make([]state, 0, n)
	last := len(plan) - 1
	for i := range n {
		out = append(out, plan[(i*last+(n-1)/2)/(n-1)])
	}
	return out
}

// pad puts art at the top left of a w×h transparent canvas.
func pad(art *image.NRGBA, w, h int) *image.NRGBA {
	if art.Rect.Dx() == w && art.Rect.Dy() == h {
		return art
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range art.Rect.Dy() {
		copy(out.Pix[y*out.Stride:], art.Pix[y*art.Stride:y*art.Stride+art.Rect.Dx()*4])
	}
	return out
}

// describe is what an entry says it did, for a caption: its message, else
// its logged lines.
func describe(e pxofile.Entry) string {
	switch {
	case e.Kind == pxofile.KindUndo || e.Kind == pxofile.KindRedo:
		return fmt.Sprintf("%s of rev %d", e.Kind, e.Target)
	case e.Kind == pxofile.KindCheckpoint:
		return fmt.Sprintf("checkpoint %q", e.Name)
	case e.Msg != "":
		return e.Msg
	}
	return strings.Join(e.Ops, "; ")
}

// TimelapseGIF checks opt.From and opt.To against d and the reach of its
// log, renders the timelapse and encodes it as a GIF that plays loop times
// (0 forever). The warnings are the log's, the timelapse's and the GIF's.
// `export --timelapse` and the web viewer's Record share it, so they give
// the same bytes.
func TimelapseGIF(d *doc.Doc, c history.Chain, opt TimelapseOptions, loop int) ([]byte, []string, error) {
	for _, f := range []struct {
		name string
		rev  int
	}{{"from", opt.From}, {"to", opt.To}} {
		if f.rev > d.Rev {
			return nil, nil, errs.New(errs.OutOfBounds, "--%s %d is after the document's rev %d", f.name, f.rev, d.Rev).WithArg(f.name)
		}
	}
	if opt.From >= 0 && opt.From < c.Oldest(d.Rev) {
		return nil, nil, errs.New(errs.NoHistory, "the history log can't reach rev %d", opt.From).
			WithHint("the oldest rev it reaches is %d", c.Oldest(d.Rev)).WithArg("from")
	}
	frames, warnings, err := Timelapse(d, c, opt)
	if err != nil {
		return nil, nil, err
	}
	gf := make([]export.GIFFrame, len(frames))
	for i, f := range frames {
		gf[i] = export.GIFFrame{Image: f.Image, Below: f.Caption, DurationMS: f.DurationMS, Index: i}
	}
	var buf bytes.Buffer
	ws, err := export.GIF(&buf, gf, export.GIFOptions{Scale: opt.Scale, Loop: loop})
	if err != nil {
		if tm, ok := errors.AsType[*export.TooManyColorsError](err); ok {
			return nil, nil, errs.New(errs.TooLarge, "%s", tm.Error()).
				WithHint("a timelapse holds every color its history used; try --from a later rev").WithArg("out")
		}
		return nil, nil, &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	return buf.Bytes(), append(append(append([]string{}, c.Warnings...), warnings...), ws...), nil
}
