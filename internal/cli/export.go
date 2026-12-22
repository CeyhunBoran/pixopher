package cli

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/export"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/render"
)

// export changes no document and writes files outside it, so it is a
// plain command, not a registry op; MCP gets it as its own tool. Its
// arguments parse like a generated command's.
var exportSpec = ops.Spec{
	Name:    "export",
	Group:   "output",
	Summary: "Write the document as an image, an animation, a sprite sheet, SVG or JSON",
	Args: []ops.ArgSpec{
		{Name: "out", Kind: ops.KindString, Required: true, Help: "output file; the format comes from its extension (.png .gif .svg .json); may hold {name} {frame} {tag} {layer} {variant} {scale}"},
		{Name: "format", Kind: ops.KindEnum, Flag: true, Enum: []string{"png", "gif", "svg", "json"}, Help: "the format, when the extension doesn't say"},
		{Name: "scale", Kind: ops.KindInt, Flag: true, Default: "1", Help: fmt.Sprintf("integer nearest-neighbor upscale, 1 to %d", export.MaxScale)},
		{Name: "rgba", Kind: ops.KindBool, Flag: true, Help: fmt.Sprintf("png: write truecolor even with %d colors or fewer", export.MaxIndexed)},
		{Name: "frame", Kind: ops.KindString, Flag: true, Help: "export this frame (index or tag:<name>)"},
		{Name: "tag", Kind: ops.KindString, Flag: true, Help: "export the frames of this tag"},
		{Name: "all-frames", Kind: ops.KindBool, Flag: true, Help: "export every frame"},
		{Name: "layer", Kind: ops.KindString, Flag: true, Help: "export only this layer (name or index), even when hidden"},
		{Name: "composite", Kind: ops.KindBool, Flag: true, Help: "export the composite of the visible layers (the default)"},
		{Name: "each-layer", Kind: ops.KindBool, Flag: true, Help: "export every layer on its own; needs {layer} in the path"},
		{Name: "include-hidden", Kind: ops.KindBool, Flag: true, Help: "draw hidden layers too"},
		{Name: "variant", Kind: ops.KindString, Flag: true, Help: "export in the colors of this variant (default: the document's palette)"},
		{Name: "variants", Kind: ops.KindString, Flag: true, Help: "export all variants, or the ones listed such as default,night; several need {variant} in the path"},
		{Name: "sheet", Kind: ops.KindEnum, Flag: true, Enum: []string{export.SheetGrid, export.SheetRow, export.SheetCol}, Help: "png: put the frames on one sprite sheet"},
		{Name: "cols", Kind: ops.KindInt, Flag: true, Help: fmt.Sprintf("with --sheet grid: columns (default: the frames, at most %d)", export.DefaultSheetCols)},
		{Name: "atlas", Kind: ops.KindString, Flag: true, Help: "with --sheet: also write the frame rects, durations, tags and anchors to this JSON file"},
		{Name: "atlas-format", Kind: ops.KindEnum, Flag: true, Enum: []string{export.AtlasPixopher, export.AtlasAseprite, export.AtlasAsepriteArray}, Help: "with --atlas: the JSON layout (default pixopher)"},
		{Name: "loop", Kind: ops.KindInt, Flag: true, Help: "gif: how many times it plays, 0 forever (default 0)"},
		{Name: "css-vars", Kind: ops.KindBool, Flag: true, Help: "svg: write palette colors as CSS custom properties"},
		{Name: "timelapse", Kind: ops.KindBool, Flag: true, Help: "gif: the drawing as it happened, from the history log, one frame per step"},
		{Name: "fps", Kind: ops.KindInt, Flag: true, Help: fmt.Sprintf("with --timelapse: frames per second, 1 to %d (default %d)", engine.MaxFPS, engine.DefaultFPS)},
		{Name: "from", Kind: ops.KindInt, Flag: true, Help: "with --timelapse: the first rev (default: the oldest the log reaches)"},
		{Name: "to", Kind: ops.KindInt, Flag: true, Help: "with --timelapse: the last rev (default: the document's)"},
		{Name: "per-tx", Kind: ops.KindBool, Flag: true, Help: "with --timelapse: one frame per transaction (a whole run) instead of per step"},
		{Name: "per-pixel", Kind: ops.KindBool, Flag: true, Help: fmt.Sprintf("with --timelapse: draw each step in up to %d frames, a few pixels at a time", engine.PixelFrames)},
		{Name: "captions", Kind: ops.KindBool, Flag: true, Help: "with --timelapse: write what each step did under the art"},
		{Name: "duration", Kind: ops.KindString, Flag: true, Help: fmt.Sprintf("with --timelapse: the longest it runs before the hold, such as 30s, sped up to fit; 0 for no limit (default %s)", engine.DefaultDuration)},
		{Name: "hold-last", Kind: ops.KindString, Flag: true, Help: fmt.Sprintf("with --timelapse: how much longer the last frame shows (default %s)", engine.DefaultHoldLast)},
	},
	Examples: []string{
		"export hero.png --scale 8",
		"export hero.pxo out/hero@4x.png --scale 4 --json",
		"export idle.gif --tag idle --scale 4",
		"export sheet.png --sheet row --atlas sheet.json",
		"export 'out/{name}-{frame}.svg' --all-frames",
		"export 'out/potion-{variant}.png' --variants all",
		"export a.pxo b.pxo --out 'assets/{name}.png' --scale 4",
		"export --timelapse drawing.gif --scale 8 --captions",
	},
}

// outFlag is --out: an output path template that goes with any number of
// documents instead of the positional path (docs/export-import.md).
var outFlag = ops.ArgSpec{
	Name: "out", Kind: ops.KindString, Flag: true,
	Help: "output path for every document given, in place of the positional path; use {name} to tell them apart",
}

// exportUsage replaces the usage line made from exportSpec, which can't
// show that several documents go before the path.
const exportUsage = "export [doc.pxo...] <out>"

func newExportCmd(st *state) *cobra.Command {
	common := []ops.ArgSpec{fileFlag, jsonFlag, outFlag}
	cmd := historyCmd(st, exportSpec, common, nil)
	cmd.Use = exportUsage
	cmd.RunE = func(cmd *cobra.Command, tokens []string) error {
		if wantsHelp(tokens) {
			return cmd.Help()
		}
		pos, flags, c, err := st.split(exportSpec.Args, common, tokens)
		if err != nil {
			return err
		}
		if !c.Has("out") {
			args, path, err := st.resolve(exportSpec.Args, c, pos, flags)
			if err != nil {
				return err
			}
			if args.Bool("timelapse") {
				return st.exportTimelapse(cmd, args, path)
			}
			return st.exportDocs(cmd, args, []string{path})
		}
		// --out: every .pxo positional is an input, and the template is the
		// output of each.
		var inputs []string
		for _, p := range pos {
			if !strings.HasSuffix(p, engine.Ext) {
				return errs.New(errs.Usage, "%q is not a document, and the output is already given with --out", p).WithArg("out")
			}
			inputs = append(inputs, p)
		}
		if f := c.String("file"); f != "" {
			inputs = append(inputs, f)
		}
		var paths []string
		var args ops.Args
		for _, in := range inputs {
			a, path, err := st.resolve(exportSpec.Args, ops.Args{"file": in}, []string{c.String("out")}, flags)
			if err != nil {
				return err
			}
			args, paths = a, append(paths, path)
		}
		if len(paths) == 0 {
			a, path, err := st.resolve(exportSpec.Args, c, []string{c.String("out")}, flags)
			if err != nil {
				return err
			}
			args, paths = a, []string{path}
		}
		return st.exportDocs(cmd, args, paths)
	}
	return cmd
}

// exportResult is the --json output of export.
type exportResult struct {
	OK       bool     `json:"ok"`
	Written  []string `json:"written"`
	Warnings []string `json:"warnings"`
}

// exportDocs exports every document in paths with the same arguments and
// prints what was written.
func (st *state) exportDocs(cmd *cobra.Command, args ops.Args, paths []string) error {
	// Plan and render everything first, and write only when nothing failed,
	// so a mistake in the last document leaves no files behind.
	written, warnings := []string{}, []string{}
	var files []exportFile
	seen := map[string]bool{}
	for _, path := range paths {
		d, err := st.cfg.backend.Load(path)
		if err != nil {
			return st.report(cmd, engine.Result{}, err)
		}
		name := strings.TrimSuffix(filepath.Base(path), engine.Ext)
		fs, ws, err := exportDoc(d, name, args, seen)
		if err != nil {
			return err
		}
		files, warnings = append(files, fs...), append(warnings, ws...)
	}
	for _, f := range files {
		if err := writeOutput(f.path, f.data); err != nil {
			return err
		}
		written = append(written, f.path)
	}
	if *st.json {
		return writeJSON(cmd.OutOrStdout(), exportResult{true, written, warnings})
	}
	for _, w := range warnings {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", w)
	}
	for _, w := range written {
		if _, err := fmt.Fprintln(cmd.OutOrStdout(), w); err != nil {
			return &errs.Error{Code: errs.IO, Message: err.Error()}
		}
	}
	return nil
}

// view is one picture of a frame to export: the layers it draws, and the
// text {layer} stands for.
type view struct {
	label string
	opt   render.Options
}

// output is one file to write: its path and what goes in it.
type output struct {
	path    string
	frames  []int // document frame indexes, in the order they go in the file
	view    view
	variant variantView
}

// variantView is one coloring of the document to export, and the text
// {variant} stands for.
type variantView struct {
	label string
	doc   *doc.Doc
}

var placeholder = regexp.MustCompile(`\{([a-z]+)\}`)

// expand fills the placeholders of a path template. Only the names
// in vals are allowed; text in braces that isn't a lowercase word is left
// alone.
func expand(tpl, arg string, vals map[string]string) (string, error) {
	var bad error
	out := placeholder.ReplaceAllStringFunc(tpl, func(m string) string {
		v, ok := vals[m[1:len(m)-1]]
		if !ok && bad == nil {
			bad = errs.New(errs.Usage, "unknown placeholder %s in %q", m, tpl).
				WithHint("use {name}, {frame}, {tag}, {layer}, {variant} or {scale}").WithArg(arg)
		}
		return v
	})
	return out, bad
}

// exportFile is a file an export is going to write.
type exportFile struct {
	path string
	data []byte
}

// exportDoc renders one document as the arguments say. It returns the files
// to write and fails when one of them would have the path of another in
// seen, which it fills.
func exportDoc(d *doc.Doc, name string, args ops.Args, seen map[string]bool) (files []exportFile, warnings []string, err error) {
	out := args.String("out")
	format := args.String("format")
	if format == "" {
		switch ext := strings.ToLower(filepath.Ext(out)); ext {
		case ".png", ".gif", ".svg", ".json":
			format = ext[1:]
		default:
			return nil, nil, errs.New(errs.UnsupportedFormat, "can't export to %q: unknown format %q", out, ext).
				WithHint("use .png, .gif, .svg or .json, or --format").WithArg("out")
		}
	}
	if err := checkExportFlags(args, format); err != nil {
		return nil, nil, err
	}
	scale := args.Int("scale")
	sheet := args.String("sheet")
	frames, err := exportFrames(d, args, format, sheet != "")
	if err != nil {
		return nil, nil, err
	}
	views, err := exportViews(d, args)
	if err != nil {
		return nil, nil, err
	}

	variants, err := exportVariants(d, name, args)
	if err != nil {
		return nil, nil, err
	}

	// Which files: one per variant, view and frame, or one per variant and
	// view for formats that hold the frames together.
	perFrame := (format == "png" && sheet == "") || format == "svg"
	var outs []output
	for _, variant := range variants {
		for _, v := range views {
			if perFrame {
				for _, f := range frames.list {
					outs = append(outs, output{frames: []int{f}, view: v, variant: variant})
				}
			} else {
				outs = append(outs, output{frames: frames.play(format), view: v, variant: variant})
			}
		}
	}
	tagText := "all"
	if frames.tag != "" {
		tagText = frames.tag
	}
	claim := func(path, arg string) error {
		if seen[path] {
			hint := "add {name}, {frame}, {layer} or {variant} to the path, whichever tells the files apart"
			return errs.New(errs.Usage, "more than one file would be written to %q", path).WithHint("%s", hint).WithArg(arg)
		}
		seen[path] = true
		return nil
	}
	for i := range outs {
		o := &outs[i]
		frame := "all"
		if perFrame {
			frame = strconv.Itoa(o.frames[0])
		}
		vals := map[string]string{
			"name": name, "frame": frame, "tag": tagText, "layer": o.view.label,
			"variant": o.variant.label, "scale": strconv.Itoa(scale),
		}
		if o.path, err = expand(out, "out", vals); err != nil {
			return nil, nil, err
		}
		if err := claim(o.path, "out"); err != nil {
			return nil, nil, err
		}
		data, ws, err := renderOutput(o.variant.doc, args, format, *o)
		if err != nil {
			return nil, nil, err
		}
		warnings = append(warnings, ws...)
		files = append(files, exportFile{o.path, data})
		if args.Has("atlas") {
			vals["frame"] = "all"
			apath, err := expand(args.String("atlas"), "atlas", vals)
			if err != nil {
				return nil, nil, err
			}
			if err := claim(apath, "atlas"); err != nil {
				return nil, nil, err
			}
			files = append(files, exportFile{apath, atlasData(d, name, args, *o, filepath.Base(o.path))})
		}
	}
	return files, warnings, nil
}

// writeOutput writes one export file, atomically, creating its directory.
func writeOutput(path string, data []byte) error {
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return &errs.Error{Code: errs.IO, Message: err.Error()}
		}
	}
	return engine.WriteFile(path, data)
}

// checkExportFlags rejects options that don't belong with the format, and
// flags that can't be combined.
func checkExportFlags(args ops.Args, format string) error {
	if args.Bool("timelapse") {
		// Only --out gets here with it: a timelapse is of one document.
		return errs.New(errs.Usage, "--timelapse writes one document's history; give its output without --out").WithArg("out")
	}
	for _, f := range timelapseOnly {
		if given(args, f) {
			return errs.New(errs.Usage, "--%s needs --timelapse", f).WithArg(f)
		}
	}
	for _, c := range []struct{ flag, format string }{{"rgba", "png"}, {"sheet", "png"}, {"loop", "gif"}, {"css-vars", "svg"}} {
		if given(args, c.flag) && format != c.format {
			return errs.New(errs.Usage, "--%s only applies to %s", c.flag, c.format).
				WithHint("this export is %s", format).WithArg(c.flag)
		}
	}
	for _, f := range []string{"cols", "atlas", "atlas-format"} {
		if args.Has(f) && !args.Has("sheet") {
			return errs.New(errs.Usage, "--%s needs --sheet", f).WithArg(f)
		}
	}
	if args.Has("atlas-format") && !args.Has("atlas") {
		return errs.New(errs.Usage, "--atlas-format needs --atlas").WithArg("atlas-format")
	}
	if args.Has("cols") && args.String("sheet") != export.SheetGrid {
		return errs.New(errs.Usage, "--cols only applies to --sheet grid").WithArg("cols")
	}
	if s := args.Int("scale"); s < 1 || s > export.MaxScale {
		return errs.New(errs.Usage, "scale must be 1 to %d, not %d", export.MaxScale, s).WithArg("scale")
	}
	if args.Has("loop") && args.Int("loop") < 0 {
		return errs.New(errs.Usage, "--loop must be 0 or more, not %d", args.Int("loop")).WithArg("loop")
	}
	if n := countSet(args, "frame", "tag", "all-frames"); n > 1 {
		return errs.New(errs.Usage, "use only one of --frame, --tag and --all-frames").WithArg("frame")
	}
	if n := countSet(args, "layer", "composite", "each-layer"); n > 1 {
		return errs.New(errs.Usage, "use only one of --layer, --composite and --each-layer").WithArg("layer")
	}
	return nil
}

// boolFlags are the export flags that are switches.
var boolFlags = []string{"rgba", "all-frames", "composite", "each-layer", "include-hidden", "css-vars",
	"timelapse", "per-tx", "per-pixel", "captions"}

// given reports whether a flag was given: a switch when it is true, any
// other flag when it has a value.
func given(args ops.Args, name string) bool {
	if slices.Contains(boolFlags, name) {
		return args.Bool(name)
	}
	return args.Has(name)
}

// countSet counts how many of the named flags are given.
func countSet(args ops.Args, names ...string) int {
	n := 0
	for _, name := range names {
		if given(args, name) {
			n++
		}
	}
	return n
}

// frameSet is the frames an export covers.
type frameSet struct {
	list []int // in document order
	tag  string
	d    *doc.Doc
}

// play is the frames in the order a file of that format holds them: a GIF
// goes through them as the tag plays; everything else in document order.
func (fs frameSet) play(format string) []int {
	if format == "gif" && fs.tag != "" {
		for _, t := range fs.d.Tags {
			if t.Name == fs.tag {
				return t.Sequence()
			}
		}
	}
	return fs.list
}

// exportFrames picks the frames: --frame, --tag or --all-frames, else the
// active frame for a single image and every frame for the formats that hold
// an animation (gif, json, a sheet).
func exportFrames(d *doc.Doc, args ops.Args, format string, sheet bool) (frameSet, error) {
	fs := frameSet{d: d}
	switch {
	case args.Has("frame"):
		f, err := ops.ResolveFrame(d, "frame", args.String("frame"))
		if err != nil {
			return fs, err
		}
		fs.list = []int{f}
	case args.Has("tag"):
		name := args.String("tag")
		i := slices.IndexFunc(d.Tags, func(t doc.Tag) bool { return t.Name == name })
		if i < 0 {
			_, err := ops.ResolveFrame(d, "tag", "tag:"+name)
			return fs, err
		}
		t := d.Tags[i]
		for f := t.From; f <= t.To; f++ {
			fs.list = append(fs.list, f)
		}
		fs.tag = name
	case args.Bool("all-frames") || format == "gif" || format == "json" || sheet:
		for f := range d.Frames {
			fs.list = append(fs.list, f)
		}
	default:
		fs.list = []int{d.ActiveFrame()}
	}
	return fs, nil
}

// exportViews picks the pictures of each frame: the composite (the default,
// with --include-hidden for hidden layers too), one layer, or every layer on
// its own.
func exportViews(d *doc.Doc, args ops.Args) ([]view, error) {
	hidden := args.Bool("include-hidden")
	switch {
	case args.Has("layer"):
		i, err := ops.ResolveLayer(d, "layer", args.String("layer"))
		if err != nil {
			return nil, err
		}
		return []view{{label: d.Layers[i].Name, opt: render.Options{Layers: []int{i}, IncludeHidden: true}}}, nil
	case args.Bool("each-layer"):
		var vs []view
		for i, l := range d.Layers {
			if l.Visible || hidden {
				vs = append(vs, view{label: l.Name, opt: render.Options{Layers: []int{i}, IncludeHidden: true}})
			}
		}
		if len(vs) == 0 {
			return nil, errs.New(errs.Usage, "there is no visible layer to export").
				WithHint("use --include-hidden").WithArg("each-layer")
		}
		return vs, nil
	}
	return []view{{label: "composite", opt: render.Options{IncludeHidden: hidden}}}, nil
}

// exportVariants picks the colorings: the document's palette, the one of
// --variant, or those of --variants, where all is every variant the
// document has, without its own palette.
func exportVariants(d *doc.Doc, name string, args ops.Args) ([]variantView, error) {
	plain := variantView{doc.BaseVariant, d}
	pick := func(arg, v string) (variantView, error) {
		if v == doc.BaseVariant {
			return plain, nil
		}
		o, ok := d.Variants[v]
		if !ok {
			return variantView{}, ops.UnknownVariant(d, arg, v)
		}
		return variantView{v, d.WithVariant(o)}, nil
	}
	var arg string
	var names []string
	switch {
	case args.Has("variant") && args.Has("variants"):
		return nil, errs.New(errs.Usage, "use only one of --variant and --variants").WithArg("variants")
	case args.Has("variant"):
		arg, names = "variant", []string{args.String("variant")}
	case args.String("variants") == doc.AllVariants:
		arg, names = "variants", doc.SortedKeys(d.Variants)
		if len(names) == 0 {
			return nil, errs.New(errs.Usage, "%s has no variants", name).
				WithHint("add one with: variant add <name>").WithArg(arg)
		}
	case args.Has("variants"):
		arg, names = "variants", strings.Split(args.String("variants"), ",")
	default:
		return []variantView{plain}, nil
	}
	out := make([]variantView, len(names))
	for i, n := range names {
		if slices.Contains(names[:i], n) {
			return nil, errs.New(errs.Usage, "variant %q is given twice", n).WithArg(arg)
		}
		v, err := pick(arg, n)
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

// renderOutput makes the bytes of one output file.
func renderOutput(d *doc.Doc, args ops.Args, format string, o output) ([]byte, []string, error) {
	scale := args.Int("scale")
	imgs := make([]*image.NRGBA, len(o.frames))
	for i, f := range o.frames {
		imgs[i] = render.CompositeWith(d, f, o.view.opt)
	}
	w, h := d.W, d.H
	if args.Has("sheet") {
		sheet, _ := export.Sheet(imgs, args.String("sheet"), args.Int("cols"))
		w, h = sheet.Rect.Dx(), sheet.Rect.Dy()
		imgs = []*image.NRGBA{sheet}
	}
	if format != "svg" && format != "json" {
		if side := max(w, h); side*scale > export.MaxSide {
			what := "canvas"
			if args.Has("sheet") {
				what = "sheet"
			}
			return nil, nil, errs.New(errs.TooLarge, "a %dx%d %s at --scale %d is %dx%d px", w, h, what, scale, w*scale, h*scale).
				WithHint("exports are at most %d px a side; the largest scale here is %d", export.MaxSide, export.MaxSide/side).
				WithArg("scale")
		}
	}
	var buf bytes.Buffer
	var warnings []string
	switch format {
	case "png":
		prefer := make([]doc.RGBA, len(d.Palette.Entries))
		for i, e := range d.Palette.Entries {
			prefer[i] = e.Color
		}
		if err := export.PNG(&buf, imgs[0], export.PNGOptions{Scale: scale, RGBA: args.Bool("rgba"), Palette: prefer}); err != nil {
			return nil, nil, &errs.Error{Code: errs.IO, Message: err.Error()}
		}
	case "svg":
		opt := export.SVGOptions{Scale: scale}
		if args.Bool("css-vars") {
			opt.Vars = export.SVGVars(d)
		}
		if err := export.SVG(&buf, imgs[0], opt); err != nil {
			return nil, nil, &errs.Error{Code: errs.IO, Message: err.Error()}
		}
	case "gif":
		gf := make([]export.GIFFrame, len(imgs))
		for i, img := range imgs {
			gf[i] = export.GIFFrame{Image: img, DurationMS: d.Frames[o.frames[i]].DurationMS, Index: o.frames[i]}
		}
		ws, err := export.GIF(&buf, gf, export.GIFOptions{Scale: scale, Loop: args.Int("loop")})
		if err != nil {
			if tm, ok := errors.AsType[*export.TooManyColorsError](err); ok {
				return nil, nil, errs.New(errs.TooLarge, "%s", tm.Error()).
					WithHint("use fewer colors, or export png frames or a sprite sheet").WithArg("out")
			}
			return nil, nil, &errs.Error{Code: errs.IO, Message: err.Error()}
		}
		warnings = ws
	case "json":
		ds := make([]int, len(o.frames))
		for i, f := range o.frames {
			ds[i] = d.Frames[f].DurationMS
		}
		if err := export.Dump(&buf, imgs, ds); err != nil {
			return nil, nil, &errs.Error{Code: errs.IO, Message: err.Error()}
		}
	}
	return buf.Bytes(), warnings, nil
}

// atlasData is the JSON for the sheet o, written at the file called
// imageName.
func atlasData(d *doc.Doc, name string, args ops.Args, o output, imageName string) []byte {
	scale := args.Int("scale")
	imgs := make([]*image.NRGBA, len(o.frames))
	for i := range o.frames {
		imgs[i] = image.NewNRGBA(image.Rect(0, 0, d.W, d.H))
	}
	sheet, rects := export.Sheet(imgs, args.String("sheet"), args.Int("cols"))
	frames := make([]export.SheetFrame, len(o.frames))
	for i, f := range o.frames {
		anchors := map[string]doc.Point{}
		for n, p := range d.Anchors {
			anchors[n] = doc.Point{X: p.X * scale, Y: p.Y * scale}
		}
		for n, p := range d.Frames[f].Anchors {
			anchors[n] = doc.Point{X: p.X * scale, Y: p.Y * scale}
		}
		r := rects[i]
		frames[i] = export.SheetFrame{
			Index: f, DurationMS: d.Frames[f].DurationMS, Anchors: anchors,
			Rect: image.Rect(r.Min.X*scale, r.Min.Y*scale, r.Max.X*scale, r.Max.Y*scale),
		}
	}
	format := args.String("atlas-format")
	if format == "" {
		format = export.AtlasPixopher
	}
	size := image.Pt(sheet.Rect.Dx()*scale, sheet.Rect.Dy()*scale)
	data, _ := export.Atlas(format, imageName, name, size, scale, frames, d.Tags)
	return data
}
