package command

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

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/export"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
	"github.com/CeyhunBoran/pixopher/internal/render"
)

// exportFormats are the values of --format, each also a file extension. jpeg
// is jpg.
var exportFormats = []string{"png", "gif", "svg", "json", "jpg", "jpeg", "webp", "ico"}

// Stdout is the output of an export that goes to stdout instead of a file.
// ./- is a file of that name.
const Stdout = "-"

// ExportOutHelp describes the output of export where there is no stdout to
// write to, as in MCP.
const ExportOutHelp = "output file; the format comes from its extension (.png .gif .svg .json .jpg .jpeg .webp .ico); may hold {name} {frame} {tag} {layer} {variant} {scale}"

// ExportSpec is export, which changes no document and writes files outside
// it, so it is a plain command, not a registry op; MCP gets it as its own
// tool. Its arguments parse like a generated command's.
var ExportSpec = ops.Spec{
	Name:    "export",
	Group:   "output",
	Summary: "Write the document as an image, an animation, a sprite sheet, an icon, SVG or JSON",
	Args: []ops.ArgSpec{
		{Name: "out", Kind: ops.KindString, Required: true, Help: ExportOutHelp + "; - writes one file to stdout and needs --format"},
		{Name: "format", Kind: ops.KindEnum, Flag: true, Enum: exportFormats, Help: "the format, when the extension doesn't say"},
		{Name: "scale", Kind: ops.KindInt, Flag: true, Default: "1", Help: fmt.Sprintf("integer nearest-neighbor upscale, 1 to %d; not for json and ico", export.MaxScale)},
		{Name: "bg", Kind: ops.KindColor, Flag: true, Help: "fill what is transparent with this solid color (default: white for jpg, nothing for the others)"},
		{Name: "rgba", Kind: ops.KindBool, Flag: true, Help: fmt.Sprintf("png: write truecolor even with %d colors or fewer", export.MaxIndexed)},
		{Name: "frame", Kind: ops.KindString, Flag: true, Help: "export this frame (index or tag:<name>)"},
		{Name: "tag", Kind: ops.KindString, Flag: true, Help: "export the frames of this tag"},
		{Name: "all-frames", Kind: ops.KindBool, Flag: true, Help: "export every frame"},
		{Name: "layer", Kind: ops.KindString, Flag: true, Help: "export only this layer (name or index), even when hidden"},
		{Name: "composite", Kind: ops.KindBool, Flag: true, Help: "export the composite of the visible layers (the default)"},
		{Name: "each-layer", Kind: ops.KindBool, Flag: true, Help: "export every layer on its own; needs {layer} in the path"},
		{Name: "include-hidden", Kind: ops.KindBool, Flag: true, Help: "draw hidden layers too"},
		{Name: "variant", Kind: ops.KindString, Flag: true, Help: "export in the colors of this variant (default: the document's palette)"},
		{Name: "variants", Kind: ops.KindString, Flag: true, Help: "all exports every variant but not the document's own palette, which is called default; or list them, such as default,night; several need {variant} in the path"},
		{Name: "sheet", Kind: ops.KindEnum, Flag: true, Enum: []string{export.SheetGrid, export.SheetRow, export.SheetCol, export.SheetPacked}, Help: "png, webp: put the frames on one sprite sheet; packed cuts off clear edges, takes several documents and has the same layout in every variant"},
		{Name: "pack", Kind: ops.KindEnum, Flag: true, Enum: []string{packFrames, packRegions, packParts}, Help: "with --sheet packed: what to put on it, whole frames, the regions of each frame, or the saved parts (default frames)"},
		{Name: "padding", Kind: ops.KindInt, Flag: true, Help: fmt.Sprintf("with --sheet packed: clear pixels around each picture, before --scale, 0 to %d (default %d)", maxPadding, defaultPadding)},
		{Name: "cols", Kind: ops.KindInt, Flag: true, Help: fmt.Sprintf("with --sheet grid: columns (default: the frames, at most %d)", export.DefaultSheetCols)},
		{Name: "atlas", Kind: ops.KindString, Flag: true, Help: "with --sheet: also write the rects, durations, tags and anchors to this JSON file, and with packed the data"},
		{Name: "atlas-format", Kind: ops.KindEnum, Flag: true, Enum: []string{export.AtlasPixopher, export.AtlasAseprite, export.AtlasAsepriteArray}, Help: "with --atlas: the JSON layout (default pixopher)"},
		{Name: "loop", Kind: ops.KindInt, Flag: true, Help: "gif: how many times it plays, 0 forever (default 0)"},
		{Name: "css-vars", Kind: ops.KindBool, Flag: true, Help: "svg: write palette colors as CSS custom properties"},
		{Name: "quality", Kind: ops.KindInt, Flag: true, Help: fmt.Sprintf("jpg: 1 to 100, higher is sharper and larger (default %d)", export.DefaultQuality)},
		{Name: "sizes", Kind: ops.KindString, Flag: true, Help: fmt.Sprintf("ico: the sizes in the icon, such as 16,32,48, each 1 to %d; needed for an ico, and in place of --scale", export.MaxIconSize)},
		{Name: "resample", Kind: ops.KindEnum, Flag: true, Enum: []string{"nearest"}, Help: "ico: allow sizes that aren't a multiple of the canvas; pixels come out uneven or get lost"},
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
		"export lamp.pxo tree.pxo --out town.png --sheet packed --atlas town.json",
		"export 'town-{variant}.png' --sheet packed --pack regions --variants all --atlas town.json",
		"export 'out/{name}-{frame}.svg' --all-frames",
		"export 'out/potion-{variant}.png' --variants all",
		"export hero.jpg --scale 8 --bg '#1a1c2c'",
		"export favicon.ico --sizes 16,32,48,256",
		"export a.pxo b.pxo --out 'assets/{name}.png' --scale 4",
		"export --timelapse drawing.gif --scale 8 --captions",
		"export hero.pxo - --format png > hero.png",
	},
}

// OutFlag is --out: an output path template that goes with any number of
// documents instead of the positional path (docs/export-import.md).
var OutFlag = ops.ArgSpec{
	Name: "out", Kind: ops.KindString, Flag: true,
	Help: "output path for every document given, in place of the positional path; use {name} to tell them apart",
}

// ExportUsage replaces the usage line made from ExportSpec, which can't
// show that a document may go before the path. Several need --out.
const ExportUsage = "export [doc.pxo] <out>"

// ExportResult is the --json output of export.
type ExportResult struct {
	OK       bool     `json:"ok"`
	Written  []string `json:"written"`
	Warnings []string `json:"warnings"`
}

// Export renders every document in paths with the same arguments. It writes
// nothing: the caller gets every file, or an error for the first document
// that fails. version is that of pixopher, for the formats that say it.
func Export(b engine.Backend, paths []string, args ops.Args, version string) (files []File, warnings []string, err error) {
	if err := checkStdout(args); err != nil {
		return nil, nil, err
	}
	if args.String("sheet") == export.SheetPacked {
		return exportPacked(b, paths, args)
	}
	if len(paths) > 1 && args.Has("sheet") && !strings.Contains(args.String("out"), "{name}") {
		return nil, nil, errs.New(errs.Usage, "a %s sheet holds the frames of one document", args.String("sheet")).
			WithHint("--sheet packed puts several documents on one sheet; {name} in the path writes a sheet for each").WithArg("sheet")
	}
	warnings = []string{}
	seen := map[string]string{}
	for _, path := range paths {
		fs, ws, err := exportPath(b, path, args, version, seen)
		if err != nil {
			if len(paths) > 1 {
				err = inDocument(path, err)
			}
			return nil, nil, err
		}
		files = append(files, fs...)
		for _, w := range ws {
			// Files of one export tend to have the same one, so once is enough.
			if !slices.Contains(warnings, w) {
				warnings = append(warnings, w)
			}
		}
	}
	return files, warnings, nil
}

// checkStdout checks the flags of an export to stdout, which takes one file and
// has no extension that tells the format.
func checkStdout(args ops.Args) error {
	if args.String("atlas") == Stdout {
		return errs.New(errs.Usage, "the atlas can't go to stdout").
			WithHint("give --atlas a path, such as sheet.json").WithArg("atlas")
	}
	if args.String("out") != Stdout {
		return nil
	}
	if args.Has("atlas") {
		return errs.New(errs.Usage, "a sheet with an atlas can't go to stdout, because the atlas names the image file").
			WithHint("give the image a path, such as sheet.png").WithArg("out")
	}
	if !args.Has("format") {
		return errs.New(errs.Usage, "an export to stdout needs --format").
			WithHint("such as --format png").WithArg("format")
	}
	return nil
}

func exportPath(b engine.Backend, path string, args ops.Args, version string, seen map[string]string) ([]File, []string, error) {
	d, err := b.Load(path)
	if err != nil {
		return nil, nil, err
	}
	return exportDoc(d, docName(path), args, version, seen)
}

// inDocument names the document that err is about, unless err does already.
func inDocument(path string, err error) error {
	e, ok := errors.AsType[*errs.Error](err)
	if !ok || strings.Contains(e.Message, path) {
		return err
	}
	named := *e
	named.Message = path + ": " + e.Message
	return &named
}

// docName is what {name} stands for: the document's file name without .pxo.
func docName(path string) string { return strings.TrimSuffix(filepath.Base(path), engine.Ext) }

// notDocument refuses an output that is named like a document, its history
// log or its lock. An export there would replace the drawing without its
// lock, and undo could not bring it back.
func notDocument(path, arg string) error {
	name := strings.ToLower(filepath.Clean(path))
	for _, end := range []string{engine.Ext, pxofile.LogPath(engine.Ext), engine.LockPath(engine.Ext)} {
		if strings.HasSuffix(name, end) {
			return errs.New(errs.UnsupportedFormat, "an export can't replace the document file %q", path).
				WithHint("undo can't bring a document back; use another file name").WithArg(arg)
		}
	}
	return nil
}

// WriteFiles writes files, each atomically, creating their directories. It
// returns the paths written.
func WriteFiles(files []File) ([]string, error) {
	written := []string{}
	for _, f := range files {
		if dir := filepath.Dir(f.Path); dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return written, &errs.Error{Code: errs.IO, Message: err.Error()}
			}
		}
		if err := engine.WriteFile(f.Path, f.Data); err != nil {
			return written, err
		}
		written = append(written, f.Path)
	}
	return written, nil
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

// File is a file that a command is going to write.
type File struct {
	Path string
	Data []byte
	Arg  string // the argument the path came from
}

// exportDoc renders one document as the arguments say. It returns the files
// to write and fails when one of them would have the path of another in
// seen, which it fills.
func exportDoc(d *doc.Doc, name string, args ops.Args, version string, seen map[string]string) (files []File, warnings []string, err error) {
	out := args.String("out")
	format, err := exportFormat(args)
	if err != nil {
		return nil, nil, err
	}
	if err := checkExportFlags(args, format); err != nil {
		return nil, nil, err
	}
	sizes, err := iconSizes(d, args, format)
	if err != nil {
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
	perFrame := sheet == "" && format != "gif" && format != "json"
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
		if err := claim(seen, o.path, "out"); err != nil {
			return nil, nil, err
		}
		data, ws, err := renderOutput(o.variant.doc, args, format, version, *o, sizes)
		if err != nil {
			return nil, nil, err
		}
		warnings = append(warnings, ws...)
		files = append(files, File{o.path, data, "out"})
		if args.Has("atlas") {
			vals["frame"] = "all"
			apath, err := expand(args.String("atlas"), "atlas", vals)
			if err != nil {
				return nil, nil, err
			}
			if err := claim(seen, apath, "atlas"); err != nil {
				return nil, nil, err
			}
			files = append(files, File{apath, atlasData(d, name, args, *o, filepath.Base(o.path)), "atlas"})
		}
	}
	return files, warnings, nil
}

// exportFormat is the format that the arguments ask for: --format, or the
// extension of the output.
func exportFormat(args ops.Args) (string, error) {
	out := args.String("out")
	format := args.String("format")
	switch format {
	case "jpeg":
		format = "jpg"
	case "":
		switch ext := strings.ToLower(filepath.Ext(out)); ext {
		case ".jpeg":
			format = "jpg"
		case ".png", ".gif", ".svg", ".json", ".jpg", ".webp", ".ico":
			format = ext[1:]
		default:
			return "", errs.New(errs.UnsupportedFormat, "can't export to %q: unknown format %q", out, ext).
				WithHint("use .png, .gif, .svg, .json, .jpg, .webp or .ico, or --format").WithArg("out")
		}
	}
	return format, nil
}

// claim checks that an export may write path, and that no other file of it has
// the same one.
func claim(seen map[string]string, path, arg string) error {
	if err := notDocument(path, arg); err != nil {
		return err
	}
	// ./a.png is a.png, and on many systems A.png is too: there the second
	// file would replace the first. Refused everywhere, so that an export
	// that works on one system works on the others.
	file := filepath.Clean(path)
	same := strings.ToLower(file)
	if before, ok := seen[same]; ok && filepath.Clean(before) != file {
		return errs.New(errs.Usage, "%q and %q are the same file on systems that ignore case", before, path).
			WithHint("give them names that differ in more than capital letters").WithArg(arg)
	} else if ok {
		hint := "add {name}, {frame}, {layer} or {variant} to the path, whichever tells the files apart"
		if path == Stdout {
			return errs.New(errs.Usage, "stdout takes one file, and this export makes several").
				WithHint("give a path instead of -, with {name}, {frame}, {layer} or {variant} in it, whichever tells the files apart").WithArg(arg)
		}
		return errs.New(errs.Usage, "more than one file would be written to %q", path).WithHint("%s", hint).WithArg(arg)
	}
	seen[same] = path // as typed, for the message
	return nil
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
	for _, c := range []struct {
		flag    string
		formats []string
	}{{"rgba", []string{"png"}}, {"sheet", []string{"png", "webp"}}, {"loop", []string{"gif"}}, {"css-vars", []string{"svg"}},
		{"quality", []string{"jpg"}}, {"sizes", []string{"ico"}}, {"resample", []string{"ico"}}} {
		if given(args, c.flag) && !slices.Contains(c.formats, format) {
			return errs.New(errs.Usage, "--%s only applies to %s", c.flag, strings.Join(c.formats, " and ")).
				WithHint("this export is %s", format).WithArg(c.flag)
		}
	}
	if format == "json" && args.Int("scale") != 1 {
		return errs.New(errs.Usage, "--scale doesn't go with json").
			WithHint("the file has one color for each pixel of the drawing").WithArg("scale")
	}
	for _, f := range []string{"cols", "atlas", "atlas-format"} {
		if args.Has(f) && !args.Has("sheet") {
			return errs.New(errs.Usage, "--%s needs --sheet", f).WithArg(f)
		}
	}
	if args.Has("atlas-format") && !args.Has("atlas") {
		return errs.New(errs.Usage, "--atlas-format needs --atlas").WithArg("atlas-format")
	}
	for _, f := range []string{"pack", "padding"} {
		if args.Has(f) && args.String("sheet") != export.SheetPacked {
			return errs.New(errs.Usage, "--%s needs --sheet packed", f).WithArg(f)
		}
	}
	if args.String("sheet") == export.SheetPacked && args.Bool("each-layer") {
		return errs.New(errs.Usage, "--each-layer doesn't go with --sheet packed").WithHint("run it once for each layer, with --layer").WithArg("each-layer")
	}
	if args.String("pack") == packParts {
		for _, f := range []string{"frame", "tag", "all-frames", "layer", "composite", "include-hidden"} {
			if given(args, f) {
				return errs.New(errs.Usage, "--%s doesn't go with --pack parts", f).WithHint("a part is a picture of its own, on no layer and no frame").WithArg(f)
			}
		}
	}
	if n := args.Int("padding"); n < 0 || n > maxPadding {
		return errs.New(errs.Usage, "padding must be 0 to %d, not %d", maxPadding, n).WithArg("padding")
	}
	if args.Has("cols") && args.String("sheet") != export.SheetGrid {
		return errs.New(errs.Usage, "--cols only applies to --sheet grid").WithArg("cols")
	}
	if s := args.Int("scale"); s < 1 || s > export.MaxScale {
		return errs.New(errs.Usage, "scale must be 1 to %d, not %d", export.MaxScale, s).WithArg("scale")
	}
	if args.Has("quality") && (args.Int("quality") < 1 || args.Int("quality") > 100) {
		return errs.New(errs.Usage, "quality must be 1 to 100, not %d", args.Int("quality")).WithArg("quality")
	}
	if err := checkLoop(args); err != nil {
		return err
	}
	if n := countSet(args, "frame", "tag", "all-frames"); n > 1 {
		return errs.New(errs.Usage, "use only one of --frame, --tag and --all-frames").WithArg("frame")
	}
	if n := countSet(args, "layer", "composite", "each-layer"); n > 1 {
		return errs.New(errs.Usage, "use only one of --layer, --composite and --each-layer").WithArg("layer")
	}
	return nil
}

// checkLoop checks --loop, of a GIF.
func checkLoop(args ops.Args) error {
	if n := args.Int("loop"); args.Has("loop") && (n < 0 || n > export.MaxGIFLoop) {
		return errs.New(errs.Usage, "--loop must be 0 to %d, not %d", export.MaxGIFLoop, n).WithHint("0 plays forever").WithArg("loop")
	}
	return nil
}

// standardSizes are the icon sizes that a hint suggests.
var standardSizes = []int{16, 32, 48, 256}

// iconSizes reads --sizes for a document, and is nil for any other format
// than ico.
func iconSizes(d *doc.Doc, args ops.Args, format string) ([]int, error) {
	if format != "ico" {
		return nil, nil
	}
	if args.Int("scale") != 1 {
		return nil, errs.New(errs.Usage, "--scale doesn't go with ico").
			WithHint("--sizes says how large its images are").WithArg("scale")
	}
	if d.W != d.H {
		side := max(d.W, d.H)
		// The next standard size, when there is one, makes a useful icon.
		if i := slices.IndexFunc(standardSizes, func(n int) bool { return n >= side }); i >= 0 {
			side = standardSizes[i]
		}
		return nil, errs.New(errs.Usage, "an icon is square, and this canvas is %dx%d", d.W, d.H).
			WithHint("make it square first, for example with: resize %dx%d --anchor c", side, side).WithArg("out")
	}
	var fit []string
	if !slices.Contains(standardSizes, d.W) && d.W > standardSizes[0] {
		fit = append(fit, strconv.Itoa(d.W))
	}
	for _, n := range standardSizes {
		if n%d.W == 0 {
			fit = append(fit, strconv.Itoa(n))
		}
	}
	hint := fmt.Sprintf("multiples of %d fit this canvas exactly, such as --sizes %s; --resample nearest allows others", d.W, strings.Join(fit, ","))
	switch {
	case d.W > export.MaxIconSize:
		hint = fmt.Sprintf("this canvas is larger than the largest icon, %d; --resample nearest allows smaller sizes, but drops pixels", export.MaxIconSize)
	case len(fit) == 0:
		hint = fmt.Sprintf("multiples of %d fit this canvas exactly, such as --sizes %d; --resample nearest allows others", d.W, export.MaxIconSize/d.W*d.W)
	}
	if !args.Has("sizes") {
		return nil, errs.New(errs.Usage, "an ico needs --sizes").WithHint("%s", hint).WithArg("sizes")
	}
	var sizes []int
	for t := range strings.SplitSeq(args.String("sizes"), ",") {
		n, err := strconv.Atoi(strings.TrimSpace(t))
		if err != nil || n < 1 || n > export.MaxIconSize {
			return nil, errs.New(errs.Usage, "bad icon size %q", t).
				WithHint("give sizes from 1 to %d, such as 16,32,48", export.MaxIconSize).WithArg("sizes")
		}
		if slices.Contains(sizes, n) {
			return nil, errs.New(errs.Usage, "icon size %d is given twice", n).WithArg("sizes")
		}
		if n%d.W != 0 && !args.Has("resample") {
			return nil, errs.New(errs.Usage, "icon size %d is not a multiple of the %dx%d canvas", n, d.W, d.H).
				WithHint("%s", hint).WithArg("sizes")
		}
		sizes = append(sizes, n)
	}
	return sizes, nil
}

// background resolves --bg in the colors of d, which can be those of a
// variant. It is nil when nothing is to be filled.
func background(d *doc.Doc, args ops.Args, format string) (*doc.RGBA, error) {
	if !args.Has("bg") {
		if format == "jpg" {
			return &doc.RGBA{R: 255, G: 255, B: 255, A: 255}, nil
		}
		return nil, nil
	}
	c, err := solid(d, args.String("bg"), "bg")
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// solid resolves a background color that the argument arg gives.
func solid(d *doc.Doc, s, arg string) (doc.RGBA, error) {
	c, err := color.Resolve(d, s)
	if err != nil {
		if e, ok := errors.AsType[*errs.Error](err); ok {
			e.Arg = arg
		}
		return doc.RGBA{}, err
	}
	if c.Color.A != 255 {
		return doc.RGBA{}, errs.New(errs.Usage, "the background %q is see-through", s).
			WithHint("give a solid color, such as #1a1c2c").WithArg(arg)
	}
	return c.Color, nil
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
// its own. A reference layer is only exported when --layer names it.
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
			if (l.Visible || hidden) && !l.Reference {
				vs = append(vs, view{label: l.Name, opt: render.Options{Layers: []int{i}, IncludeHidden: true}})
			}
		}
		if len(vs) == 0 {
			return nil, errs.New(errs.Usage, "there is no visible layer to export").
				WithHint("use --include-hidden").WithArg("each-layer")
		}
		return vs, nil
	}
	return []view{{label: "composite", opt: render.Options{IncludeHidden: hidden, NoReference: true}}}, nil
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
func renderOutput(d *doc.Doc, args ops.Args, format, version string, o output, sizes []int) ([]byte, []string, error) {
	scale := args.Int("scale")
	bg, err := background(d, args, format)
	if err != nil {
		return nil, nil, err
	}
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
	if bg != nil {
		for i, img := range imgs {
			imgs[i] = export.Flatten(img, *bg)
		}
	}
	if format != "svg" && format != "json" && format != "ico" {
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
	prefer := make([]doc.RGBA, len(d.Palette.Entries))
	for i, e := range d.Palette.Entries {
		prefer[i] = e.Color
	}
	switch format {
	case "png":
		if err := export.PNG(&buf, imgs[0], export.PNGOptions{Scale: scale, RGBA: args.Bool("rgba"), Palette: prefer}); err != nil {
			return nil, nil, &errs.Error{Code: errs.IO, Message: err.Error()}
		}
	case "webp":
		if err := export.WebP(&buf, imgs[0], scale, prefer); err != nil {
			return nil, nil, &errs.Error{Code: errs.IO, Message: err.Error()}
		}
	case "jpg":
		quality := export.DefaultQuality
		if args.Has("quality") {
			quality = args.Int("quality")
		}
		if err := export.JPEG(&buf, imgs[0], scale, quality); err != nil {
			return nil, nil, &errs.Error{Code: errs.IO, Message: err.Error()}
		}
		warnings = []string{export.JPEGWarning}
	case "ico":
		if err := export.ICO(&buf, imgs[0], sizes); err != nil {
			return nil, nil, &errs.Error{Code: errs.IO, Message: err.Error()}
		}
		var smaller, uneven []string
		for _, n := range sizes {
			switch {
			case n < w:
				smaller = append(smaller, strconv.Itoa(n))
			case n%w != 0:
				uneven = append(uneven, strconv.Itoa(n))
			}
		}
		if len(smaller) > 0 {
			warnings = append(warnings, fmt.Sprintf("icon size %s is smaller than the %dx%d canvas: rows and columns are left out, and thin lines can disappear", strings.Join(smaller, ", "), w, h))
		}
		if len(uneven) > 0 {
			warnings = append(warnings, fmt.Sprintf("icon size %s is not a multiple of the %dx%d canvas: some pixels are wider than others", strings.Join(uneven, ", "), w, h))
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
		if err := export.Dump(&buf, imgs, ds, version); err != nil {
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
