package command

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/export"
	"github.com/CeyhunBoran/pixopher/internal/importer"
	"github.com/CeyhunBoran/pixopher/internal/lint"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/render"
)

// LookFile is where look writes the sheet when -o is not given.
const LookFile = ".pixopher/look.png"

// LookSpec is look, which changes no document, but writes a file and needs
// the history log, so like export it is a plain command, not a registry op;
// MCP gets it as its own tool.
var LookSpec = ops.Spec{
	Name:    "look",
	Group:   "output",
	Summary: "Write a preview sheet PNG: zooms, backgrounds, silhouette, changes since the last look, frames, and the art repeated in tile mode",
	Args: []ops.ArgSpec{
		{Name: "out", Short: "o", Kind: ops.KindString, Flag: true, Help: "output PNG (default " + LookFile + ")"},
		{Name: "zoom", Kind: ops.KindInt, Flag: true, Help: fmt.Sprintf("zoom of the large tiles, 1 to %d (default %d), lowered to fit %d px", render.MaxZoom, render.LookZoom, render.LookMaxSide)},
		{Name: "frame", Kind: ops.KindString, Flag: true, Help: "frame to show large (index or tag:<name>); default: the active frame"},
		{Name: "critique", Kind: ops.KindBool, Flag: true, Help: "lint the frame shown large, box the findings in red on the grid tile and print them"},
		{Name: "variants", Kind: ops.KindBool, Flag: true, Help: "add a tile per variant, showing the frame in its colors"},
		{Name: "on", Kind: ops.KindString, Flag: true, Help: "add the art at 1x and 2x on this background, with some of it around: a solid color, or an image file (" + importer.ImageFormats + "). An image smaller than the canvas repeats"},
		{Name: "at", Kind: ops.KindPoint, Flag: true, Help: "with --on and an image: the point of it, as x,y, where the top left corner of the canvas goes (default: the art in the middle; 0,0 when the image repeats)"},
		{Name: "no-labels", Kind: ops.KindBool, Flag: true, Help: "leave out the tile labels and frame numbers, for a sheet of pixels only"},
	},
	Examples: []string{
		"look",
		"look hero.pxo -o shots/hero.png --zoom 4",
		"look --frame 2 --json",
		"look --critique",
		"look --variants",
		"look --on '#8c1d18'",
		"look --on scene.png --at 40,12",
		"look --no-labels",
	},
}

// LookResult is the --json output of look.
type LookResult struct {
	OK      bool   `json:"ok"`
	Path    string `json:"path,omitempty"` // where the sheet was written; the caller sets it
	Rev     int    `json:"rev"`
	Frame   int    `json:"frame"`
	Size    [2]int `json:"size"`              // of the sheet, in pixels
	Zoom    int    `json:"zoom"`              // of the large tiles
	Since   *int   `json:"since,omitempty"`   // rev of the last look; absent when unknown
	Changed *int   `json:"changed,omitempty"` // canvas pixels changed since then, or for a new frame, that differ from the frame before it
	// The frame that changed counts against; absent when Since is.
	Compared *lookFrame `json:"compared,omitempty"`
	// The frames that look different than at the last look, and those it didn't
	// have, whichever frame is shown large; absent when Since is.
	ChangedFrames []int      `json:"changed_frames,omitzero"`
	Tiles         []lookTile `json:"tiles"`
	// With --critique, what `lint` reports for the frame; findings is then
	// written even when there are none.
	Findings []lint.Finding  `json:"findings,omitzero"`
	Omitted  map[string]int  `json:"omitted,omitempty"`
	Counts   *ops.LintCounts `json:"counts,omitempty"`
	Disabled []string        `json:"disabled,omitempty"`
	Warnings []string        `json:"warnings"`
}

// lookFrame is a frame of the document at a rev.
type lookFrame struct {
	Rev   int `json:"rev"`
	Frame int `json:"frame"`
}

type lookTile struct {
	Name string `json:"name"`
	Rect [4]int `json:"rect"` // [x, y, w, h] on the sheet
}

// Sheet is a preview sheet that Look made.
type Sheet struct {
	Result LookResult
	PNG    []byte
	Report *ops.LintReport // with --critique
}

// Look renders the preview sheet of the document at path. It writes
// nothing; once the sheet has been shown, Seen records the look. read reads the
// image of --on.
func Look(b engine.Backend, reg *ops.Registry, path string, read ops.ReadFile, args ops.Args) (*Sheet, error) {
	zoom := render.LookZoom
	if args.Has("zoom") {
		zoom = args.Int("zoom")
		if zoom < 1 || zoom > render.MaxZoom {
			return nil, errs.New(errs.Usage, "zoom must be 1 to %d, not %d", render.MaxZoom, zoom).WithArg("zoom")
		}
	}
	// Only .png, so that a slip can't overwrite the document.
	if out := args.String("out"); args.Has("out") && !strings.EqualFold(filepath.Ext(out), ".png") {
		return nil, errs.New(errs.UnsupportedFormat, "look writes PNG, not %q", out).
			WithHint("use a path that ends in .png").WithArg("out")
	}

	l, err := engine.Look(b, path)
	if err != nil {
		return nil, err
	}
	d := l.Doc
	frame := d.ActiveFrame()
	if args.Has("frame") {
		if frame, err = ops.ResolveFrame(d, "frame", args.String("frame")); err != nil {
			return nil, err
		}
	}
	on, err := backdrop(d, read, args)
	if err != nil {
		return nil, err
	}
	var report *ops.LintReport
	var marks []image.Point
	if args.Bool("critique") {
		if report, err = critique(reg, d, frame); err != nil {
			return nil, err
		}
		for _, f := range report.Findings {
			if f.At != nil {
				marks = append(marks, image.Pt(f.At[0], f.At[1]))
			}
		}
		report.Limit(ops.LintLimit) // the sheet has a box for each one all the same
	}
	sheet := render.Look(d, frame, l.Base, render.LookOptions{Zoom: zoom, Labels: !args.Bool("no-labels"), Marks: marks})
	sheet.AddRepeat(d, frame)
	if on != nil {
		sheet.AddOn(d, frame, *on)
	}
	warnings := append([]string{}, l.Warnings...)
	if args.Bool("variants") {
		if len(d.Variants) == 0 {
			warnings = append(warnings, "the document has no variants")
		}
		sheet.AddVariants(d, frame, doc.SortedKeys(d.Variants))
	}
	size := sheet.Image.Rect.Size()
	if args.Has("zoom") && sheet.Zoom < zoom {
		warnings = append(warnings, fmt.Sprintf("zoom %d doesn't fit %d px, so %d is used", zoom, render.LookMaxSide, sheet.Zoom))
	}
	if size.X > render.LookMaxSide || size.Y > render.LookMaxSide {
		warnings = append(warnings, fmt.Sprintf("the sheet is %dx%d px, larger than %d", size.X, size.Y, render.LookMaxSide))
	}
	var buf bytes.Buffer
	if err := export.PNG(&buf, sheet.Image, export.PNGOptions{}); err != nil {
		return nil, &errs.Error{Code: errs.IO, Message: err.Error()}
	}

	res := LookResult{
		OK: true, Rev: d.Rev, Frame: frame, Size: [2]int{size.X, size.Y}, Zoom: sheet.Zoom, Warnings: warnings,
	}
	if l.Base != nil {
		res.Since, res.Changed = &l.Since, &sheet.Changed
		res.ChangedFrames = sheet.Frames
		res.Compared = &lookFrame{l.Since, sheet.Against}
		if sheet.Own {
			res.Compared.Rev = d.Rev
		}
	}
	if report != nil {
		res.Findings, res.Omitted, res.Counts, res.Disabled = report.Findings, report.Omitted, &report.Counts, report.Disabled
	}
	for _, t := range sheet.Tiles {
		res.Tiles = append(res.Tiles, lookTile{t.Name, [4]int{t.Rect.Min.X, t.Rect.Min.Y, t.Rect.Dx(), t.Rect.Dy()}})
	}
	return &Sheet{Result: res, PNG: buf.Bytes(), Report: report}, nil
}

// backdrop is what --on and --at ask for, nil without them.
func backdrop(d *doc.Doc, read ops.ReadFile, args ops.Args) (*render.Backdrop, error) {
	on := args.String("on")
	switch {
	case !args.Has("on") && args.Has("at"):
		return nil, errs.New(errs.Usage, "--at is a point of the image of --on").
			WithHint("add --on with an image file, such as --on scene.png").WithArg("at")
	case !args.Has("on"):
		return nil, nil
	case !isPath(on):
		c, err := solid(d, on, "on")
		if err != nil {
			if e, ok := errors.AsType[*errs.Error](err); ok && e.Hint == "" {
				e.Hint = "give a color, or an image file with its extension, such as scene.png"
			}
			return nil, err
		}
		if args.Has("at") {
			return nil, errs.New(errs.Usage, "--at needs an image, and %q is a color", on).
				WithHint("leave out --at").WithArg("at")
		}
		return &render.Backdrop{W: 1, H: 1, Pix: []doc.RGBA{c}, Repeats: true}, nil
	}
	data, err := read(on, "on")
	if err != nil {
		return nil, err
	}
	im, err := importer.ReadImage(filepath.Base(on), data, false)
	if err != nil {
		if e, ok := errors.AsType[*errs.Error](err); ok {
			e.Arg = "on"
		}
		return nil, err
	}
	b := &render.Backdrop{W: im.W, H: im.H, Pix: im.Frames[0].Pix, Repeats: im.W < d.W || im.H < d.H}
	if !b.Repeats {
		b.At = image.Pt((im.W-d.W)/2, (im.H-d.H)/2)
	}
	if args.Has("at") {
		p, ok := args["at"].(doc.Point)
		if !ok { // an anchor or region, which are places in the drawing
			return nil, errs.New(errs.Usage, "--at is a point of the image, so it can't be an anchor or region of the drawing").
				WithHint("give x,y, such as 40,12").WithArg("at")
		}
		b.At = image.Pt(p.X, p.Y)
		if !b.Repeats && !image.Rect(0, 0, d.W, d.H).Add(b.At).In(image.Rect(0, 0, im.W, im.H)) {
			return nil, errs.New(errs.OutOfBounds, "the %dx%d canvas at %d,%d isn't inside the %dx%d image", d.W, d.H, p.X, p.Y, im.W, im.H).
				WithHint("--at can be 0,0 to %d,%d", im.W-d.W, im.H-d.H).WithArg("at")
		}
	}
	return b, nil
}

// isPath tells an image file from a color: names of colors have no dot or
// slash, and keys, which can, are at most two characters or behind key:.
func isPath(s string) bool {
	return len(s) > 2 && !strings.HasPrefix(s, "key:") && strings.ContainsAny(s, `./\`)
}

// Seen records that the sheet of the document at path was shown, so the next
// look highlights what changed since. A state that can't be saved only
// costs the next look its highlights, so it is a warning.
func (s *Sheet) Seen(path string) {
	if err := engine.RecordLook(path, s.Result.Rev); err != nil {
		s.Result.Warnings = append(s.Result.Warnings, fmt.Sprintf("can't record this look: %v", err))
	}
}

// critique is the report of the lint op for frame, with every finding, so that look --critique
// and lint can't disagree.
func critique(reg *ops.Registry, d *doc.Doc, frame int) (*ops.LintReport, error) {
	op, _ := reg.Lookup("lint")
	r, err := op.(ops.Observer).Observe(d, ops.Args{"frame": strconv.Itoa(frame)})
	if err != nil {
		return nil, err
	}
	return r.(*ops.LintReport), nil
}
