package ops

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/color"
	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/importer"
	"github.com/CeyhunBoran/pixopher/internal/lint"
)

// import and layer import turn an image file into pixels
// (docs/export-import.md#import-done).

func init() {
	Default.Register(importOp{})
	Default.Register(layerImportOp{})
}

// The palettes of an import that are no palette of their own.
const (
	paletteKeep     = "keep"
	paletteDoc      = "doc"
	paletteQuantize = "quantize"
)

// manyColors is how many colors an import takes without a word.
const manyColors = 64

// smallFrame is the side below which the frames of a sheet are likely a mistake,
// when the numbers of --sheet would also do as the size of a frame.
const smallFrame = 8

// ImageHelp describes the image of an import where there is no stdin to read, as
// in MCP.
const ImageHelp = "a " + importer.ImageFormats + " file"

var (
	imageArg    = ArgSpec{Name: "image", Kind: KindFile, Required: true, Help: ImageHelp + ", or - for stdin"}
	pixelateArg = ArgSpec{Name: "pixelate", Kind: KindSize, Flag: true, Help: "shrink a large image to fit this size, such as 32x32, keeping its proportions and crisp edges"}
	detectArg   = ArgSpec{Name: "detect-scale", Kind: KindBool, Flag: true, Help: "find out how many times pixel art was enlarged, and import it at its real size"}
	rampsArg    = ArgSpec{Name: "ramps", Kind: KindEnum, Flag: true, Enum: []string{rampsNone, rampsAuto}, Default: rampsNone,
		Help: "auto groups the colors that are in no ramp into ramps, by hue and from dark to light, so that they can be shaded"}
)

const (
	rampsNone = "none"
	rampsAuto = "auto"
)

func importPaletteHelp(own string) string {
	return own + "; quantize:16 reduces the image to that many colors; or a palette to match, as a file ending in " + importer.PaletteFiles + ", a built-in one or a list such as '#1a1c2c=ink,#b13e53'"
}

// readPicture reads the image of a call at the size it is imported at. With
// frames it has every frame, else the first. It also returns what to warn
// about.
func readPicture(args Args, frames bool) (*picture, []string, error) {
	f, err := args.File("image")
	if err != nil {
		return nil, nil, err
	}
	if args.Bool("detect-scale") && args.Has("pixelate") {
		return nil, nil, errs.New(errs.Usage, "--detect-scale and --pixelate can't be combined").
			WithHint("--detect-scale is for enlarged pixel art, --pixelate for any other image").WithArg("pixelate")
	}
	im, err := importer.ReadImage(filepath.Base(f.Path), f.Data, frames && !args.Has("sheet"))
	if err != nil {
		return nil, nil, withArg(err, "image")
	}
	var notes []string
	scale := 0
	switch n := 0; {
	case args.Bool("detect-scale"):
		n = im.FindScale()
		// Art with a margin also looks like smaller blocks from the corner on:
		// 4 times with a margin of 2 is made of blocks of 2.
		if b := im.FindBlocks(); b.N > n {
			n = b.N
			im.ShrinkBlocks(b)
			where := fmt.Sprintf("the enlarged pixels start at %d,%d and not at the image's corner", b.X, b.Y)
			if b.X == 0 && b.Y == 0 {
				where = "the enlarged pixels don't fill the image's right or bottom side"
			}
			notes = append(notes, fmt.Sprintf("%s: %d times, which makes it %dx%d; if that is wrong, use --pixelate with the right size", where, n, im.W, im.H))
		} else if n > 1 {
			if im.ExactScale() == 1 {
				notes = append(notes, fmt.Sprintf("the image is not sharp, so its scale is a guess: %d times, which makes it %dx%d; if that is wrong, use --pixelate with the right size", n, im.W/n, im.H/n))
			}
			im.Shrink(im.W/n, im.H/n)
		} else {
			notes = append(notes, "no enlarged pixels of one size were found, so the image is imported at its own size; if it is enlarged, use --pixelate with the real size")
		}
		scale = n
	case !args.Has("pixelate"):
		if n = im.FindScale(); n == 1 {
			break
		}
		if b := im.FindBlocks(); b.N > n {
			notes = append(notes, fmt.Sprintf("the image looks like pixel art enlarged %d times, with a margin; --detect-scale imports it at its real size", b.N))
		} else {
			notes = append(notes, fmt.Sprintf("the image looks like pixel art enlarged %d times; --detect-scale imports it at %dx%d", n, im.W/n, im.H/n))
		}
	}
	if args.Has("sheet") {
		if im.Skipped > 0 {
			return nil, nil, errs.New(errs.Usage, "the image is an animation, not a sprite sheet").
				WithHint("import its frames with --frames instead").WithArg("sheet")
		}
		s, w, h := args.Size("sheet"), im.W, im.H
		if err := im.Split(s.W, s.H); err != nil {
			return nil, nil, withArg(err, "sheet")
		}
		if min(im.W, im.H) < smallFrame && im.W <= s.W && im.H <= s.H {
			notes = append(notes, fmt.Sprintf("the frames are only %dx%d: --sheet takes how many columns and rows the sheet has, not the size of a frame; for frames of %dx%d use --sheet %dx%d",
				im.W, im.H, s.W, s.H, w/s.W, h/s.H))
		}
	}
	if args.Has("pixelate") {
		s := args.Size("pixelate")
		if im.W <= s.W && im.H <= s.H {
			notes = append(notes, fmt.Sprintf("the image is %dx%d, which fits already, so --pixelate does nothing", im.W, im.H))
		}
		im.Fit(s.W, s.H)
	}
	return &picture{im, scale}, notes, nil
}

// picture is an image as it is imported.
type picture struct {
	*importer.Image
	// scale is how many times --detect-scale found it enlarged, 1 for not at
	// all, and 0 without the flag.
	scale int
}

// quantizeTo reads quantize:N. ok is false for any other palette.
func quantizeTo(text string) (n int, ok bool, err error) {
	rest, ok := strings.CutPrefix(text, paletteQuantize)
	if !ok || rest != "" && rest[0] != ':' {
		return 0, false, nil
	}
	n, bad := strconv.Atoi(strings.TrimPrefix(rest, ":"))
	if bad != nil || n < 2 || n > 256 {
		return 0, true, errs.New(errs.Usage, "bad palette %q", text).
			WithHint("say how many colors, from 2 to 256, such as quantize:16").WithArg("palette")
	}
	return n, true, nil
}

// harden makes the pixels of im solid or clear, except those whose color is in
// keep, and returns a warning when that changed any.
func harden(im *importer.Image, keep []doc.Entry) []string {
	known := map[doc.RGBA]bool{}
	for _, e := range keep {
		known[e.Color] = true
	}
	n := im.Harden(func(c doc.RGBA) bool { return known[c] })
	if n == 0 {
		return nil
	}
	return []string{fmt.Sprintf("%s that were partly see-through are solid or clear now; --palette keep keeps them", plural(n, "pixel"))}
}

// matcher finds the palette entry for a color.
type matcher struct {
	entries []doc.Entry
	labs    []color.Lab
	known   map[doc.RGBA]doc.Index
}

func newMatcher(entries []doc.Entry) *matcher {
	m := &matcher{entries: entries, labs: make([]color.Lab, len(entries)), known: map[doc.RGBA]doc.Index{{}: doc.Transparent}}
	for i := len(entries) - 1; i > 0; i-- { // the first of two equal ones wins
		m.labs[i] = color.ToLab(entries[i].Color)
		if c := entries[i].Color; c.A != 0 {
			m.known[c] = doc.Index(i)
		}
	}
	return m
}

// closest returns the entry that looks most like c: itself when it is there.
// It is transparent only when there is no other entry.
func (m *matcher) closest(c doc.RGBA) doc.Index {
	if v, ok := m.known[c]; ok {
		return v
	}
	lab := color.ToLab(c)
	best, at := 0.0, doc.Transparent
	for i := 1; i < len(m.entries); i++ {
		if diff := color.MatchDistance(lab, m.labs[i], c.A, m.entries[i].Color.A); at == doc.Transparent || diff < best {
			best, at = diff, doc.Index(i)
		}
	}
	m.known[c] = at
	return at
}

// indices maps a frame to palette entries.
func (m *matcher) indices(p importer.Picture) []doc.Index {
	out := make([]doc.Index, len(p.Pix))
	for i, c := range p.Pix {
		out[i] = m.closest(c)
	}
	return out
}

// all maps every frame of im.
func (m *matcher) all(im *importer.Image) [][]doc.Index {
	out := make([][]doc.Index, len(im.Frames))
	for i, p := range im.Frames {
		out[i] = m.indices(p)
	}
	return out
}

// ---- import

type importOp struct{}

func (importOp) paletteArg() string { return "palette" }

func (importOp) Spec() Spec {
	return Spec{
		Name: "import", Group: "document", Summary: "Create a document from an image", Mutates: true, Creates: true,
		Args: []ArgSpec{
			imageArg,
			{Name: "file", Kind: KindString, Required: true, Help: "path of the new document, ending in .pxo"},
			{Name: "palette", Kind: KindString, Flag: true, Default: paletteKeep, Help: importPaletteHelp("keep takes the image's own colors")},
			pixelateArg, detectArg,
			{Name: "frames", Kind: KindBool, Flag: true, Help: "import every frame of an animated GIF, with its timing"},
			{Name: "sheet", Kind: KindSize, Flag: true, Help: "cut a sprite sheet of this many columns and rows, such as 8x1, into frames"},
			rampsArg,
		},
		Examples: []string{
			"import hero.png hero.pxo", "import hero@4x.png hero.pxo --detect-scale --ramps auto",
			"import photo.jpg photo.pxo --pixelate 64x64 --palette quantize:16",
			"import walk.gif walk.pxo --frames", "import walk.png walk.pxo --sheet 8x1 --palette pico-8.hex",
		},
	}
}

func (importOp) Create(args Args) (*doc.Doc, Made, error) {
	var none Made
	if err := newFile(args); err != nil {
		return nil, none, err
	}
	if args.Bool("frames") && args.Has("sheet") {
		return nil, none, errs.New(errs.Usage, "--frames and --sheet can't be combined").
			WithHint("--frames reads an animated GIF, --sheet cuts one image into frames").WithArg("sheet")
	}
	im, notes, err := readPicture(args, args.Bool("frames"))
	if err != nil {
		return nil, none, err
	}
	if args.Bool("frames") && len(im.Frames) == 1 {
		return nil, none, errs.New(errs.Usage, "the image has one frame").
			WithHint("to cut a sprite sheet into frames, give its columns and rows: --sheet 8x1").WithArg("frames")
	}
	if im.Skipped > 0 {
		notes = append(notes, fmt.Sprintf("only the first of %d frames is imported; --frames imports them all", im.Skipped+1))
	}
	if im.W > doc.MaxSize || im.H > doc.MaxSize {
		return nil, none, errs.New(errs.TooLarge, "the image is %dx%d, and a canvas is at most %dx%d", im.W, im.H, doc.MaxSize, doc.MaxSize).
			WithHint("shrink it with --pixelate 64x64, or with --detect-scale when it is enlarged pixel art").WithArg("image")
	}
	d, err := doc.New(im.W, im.H)
	if err != nil {
		return nil, none, err
	}

	src := source{}
	text := args.String("palette")
	n, quantize, err := quantizeTo(text)
	switch {
	case err != nil:
		return nil, none, err
	case text == paletteDoc:
		return nil, none, errs.New(errs.Usage, "a new document has no palette to match").
			WithHint("--palette doc is for layer import; use keep, quantize:16 or a palette").WithArg("palette")
	case quantize:
		notes = append(notes, harden(im.Image, nil)...)
		im.Quantize(n)
		fallthrough
	case text == paletteKeep:
		colors := im.Colors()
		if len(colors) > doc.MaxKeys(2) {
			return nil, none, errs.New(errs.PaletteFull, "the image has %d colors, and a palette holds %d", len(colors), doc.MaxKeys(2)).
				WithHint("reduce them with --palette quantize:16").WithArg("palette")
		}
		if len(colors) > manyColors {
			notes = append(notes, fmt.Sprintf("the image has %d colors, which is hard to edit as pixel art; --palette quantize:16 reduces them", len(colors)))
		}
		for _, c := range colors {
			src.list = append(src.list, importer.Swatch{Color: c})
		}
	default:
		if src, err = importSource(text, "keep or quantize:16"); err != nil {
			return nil, none, err
		}
	}
	if err := src.newPalette(d); err != nil {
		return nil, none, withArg(err, "palette")
	}
	notes = append(notes, harden(im.Image, d.Palette.Entries)...)

	m := newMatcher(d.Palette.Entries)
	d.Frames = d.Frames[:0]
	for f, p := range im.Frames {
		fr := doc.Frame{DurationMS: doc.DefaultDurationMS}
		if p.MS > 0 {
			fr.DurationMS = p.MS
		}
		d.Frames = append(d.Frames, fr)
		if pix := m.indices(p); slices.ContainsFunc(pix, func(v doc.Index) bool { return v != doc.Transparent }) {
			d.Cels[doc.CelKey{Frame: f}] = &doc.Cel{Pix: pix}
		}
	}
	if len(d.Cels) == 0 {
		notes = append(notes, "the image is fully transparent, so the document is empty")
	}
	if args.String("ramps") == rampsAuto {
		autoRamps(d)
	}
	return d, Made{Warnings: notes, Imported: &Imported{Size: []int{d.W, d.H}, Scale: im.scale, Colors: d.Palette.Len() - 1}}, nil
}

// Imported is what import says of the document it made, besides what every
// new one has.
type Imported struct {
	Size   []int `json:"size"`            // [width, height]
	Scale  int   `json:"scale,omitempty"` // with --detect-scale: how many times the image was enlarged
	Colors int   `json:"colors"`          // in the palette
}

// Apply does nothing: Create has the pixels.
func (importOp) Apply(*Ctx, Args) error { return nil }

// importSource is paletteSource with a hint that has the other choices, own.
func importSource(text, own string) (source, error) {
	src, err := paletteSource("palette", text)
	if e, ok := errors.AsType[*errs.Error](err); ok && !strings.HasPrefix(text, "#") {
		e.Hint = "use " + own + ", or a palette: " + strings.TrimPrefix(e.Hint, "use ")
	}
	return src, err
}

// ---- layer import

type layerImportOp struct{}

func (layerImportOp) paletteArg() string { return "palette" }

// referenceOpacity is the opacity of an imported reference: faint enough to
// tell it from the drawing on top.
const referenceOpacity = 128

func (layerImportOp) Spec() Spec {
	return Spec{
		Name: "layer import", Group: "layers", Mutates: true,
		Summary: "Add an image as a new layer, or as a reference to draw over",
		Args: []ArgSpec{
			imageArg,
			{Name: "name", Kind: KindString, Required: true, Help: "new layer name"},
			{Name: "at", Kind: KindPoint, Flag: true, Default: "0,0", Help: "where the image's top-left corner goes"},
			{Name: "palette", Kind: KindString, Flag: true, Default: paletteDoc, Help: importPaletteHelp("doc matches the document's palette and adds no color; keep adds the image's own colors")},
			pixelateArg, detectArg,
			{Name: "frames", Kind: KindBool, Flag: true, Help: "import every frame of an animated GIF, from frame 0 on; the document gets the frames it lacks, and a --reference repeats when it is shorter"},
			{Name: "reference", Kind: KindBool, Flag: true, Help: "a picture to draw over: at the bottom, in every frame, locked, half see-through, and left out of exports and lint"},
			{Name: "opacity", Kind: KindInt, Flag: true, Help: "0..255 (default: 255, or 128 with --reference)"},
			belowArg, aboveArg,
		},
		Examples: []string{
			"layer import sketch.png sketch --reference --pixelate 32x32", "layer import hat.png hat --at 8,2",
			"layer import logo.png logo --palette keep --above body", "layer import walk.gif ref --reference --frames",
		},
	}
}

func (layerImportOp) Apply(ctx *Ctx, args Args) error {
	d := ctx.Doc
	name, ref := args.String("name"), args.Bool("reference")
	if err := nameArg("name", name); err != nil {
		return err
	}
	if err := layerFree(d, "name", name, -1); err != nil {
		return err
	}
	at := len(d.Layers)
	if ref {
		at = 0
	}
	at, err := layerPlace(d, args, at)
	if err != nil {
		return err
	}
	l := doc.NewLayer(name)
	if l.Reference, l.Locked = ref, ref; ref {
		l.Opacity = referenceOpacity
	}
	if args.Has("opacity") {
		if l.Opacity, err = opacityArg("opacity", args.Int("opacity")); err != nil {
			return err
		}
	}

	all := args.Bool("frames")
	im, notes, err := readPicture(args, all)
	if err != nil {
		return err
	}
	if all && len(im.Frames) == 1 {
		return errs.New(errs.Usage, "the image has one frame").
			WithHint("leave out --frames; a --reference shows in every frame anyway").WithArg("frames")
	}
	if im.W > d.W || im.H > d.H {
		return errs.New(errs.TooLarge, "the image is %dx%d, and the canvas is %dx%d", im.W, im.H, d.W, d.H).
			WithHint("%s", shrinkHint(im.Image, d)).WithArg("image")
	}
	if im.Skipped > 0 {
		notes = append(notes, fmt.Sprintf("only the first of %d frames is imported; --frames imports them all", im.Skipped+1))
	}
	pix, more, err := layerPixels(d, im.Image, args.String("palette"))
	if err != nil {
		return err
	}
	notes = append(notes, more...)

	if err := ctx.restack(insertAt(d, at, l, -1)); err != nil {
		return err
	}
	first := ctx.Frame
	if all {
		first = 0
		more, err := ctx.fitFrames(im.Image)
		if err != nil {
			return err
		}
		notes = append(notes, more...)
	}
	to := args.Point("at")
	drawn, lost := make([]bool, len(pix)), 0
	for n, pix := range pix {
		for i, v := range pix {
			x, y := to.X+i%im.W, to.Y+i/im.W
			switch {
			case v == doc.Transparent:
			case !ctx.In(x, y):
				lost++
			default:
				ctx.SetAt(at, first+n, x, y, v)
				drawn[n] = true
			}
		}
	}
	switch {
	case ref:
		// The frames it has no picture for show it from the start again.
		for f := range d.Frames {
			if n := mod(f-first, len(pix)); f != first+n && drawn[n] {
				ctx.SetLink(at, f, first+n)
			}
		}
	case all && len(d.Frames) > len(pix):
		notes = append(notes, fmt.Sprintf("the image has %d frames and the document %d, so the layer is empty from frame %d on", len(pix), len(d.Frames), len(pix)))
	}
	switch {
	case lost > 0:
		notes = append(notes, plural(lost, "pixel")+" fell off the canvas")
	case !slices.Contains(drawn, true):
		notes = append(notes, "the image is fully transparent, so the layer is empty")
	}
	for _, n := range notes {
		ctx.Warn("%s", n)
	}
	return nil
}

// fitFrames adds the frames that the document lacks for the ones of im: at the
// end, empty but for the references, with the timing of im. It returns what to
// say about the frames that were there, which keep theirs.
func (c *Ctx) fitFrames(im *importer.Image) ([]string, error) {
	d := c.Doc
	had := len(d.Frames)
	fr := frameRestack{fall: -1}
	for i, f := range d.Frames {
		fr.frames, fr.src, fr.keep = append(fr.frames, f), append(fr.src, i), append(fr.keep, i)
	}
	var differ []int
	for i, p := range im.Frames {
		if i >= had {
			fr.frames, fr.src = append(fr.frames, doc.Frame{DurationMS: p.MS}), append(fr.src, -1)
		} else if d.Frames[i].DurationMS != p.MS {
			differ = append(differ, i)
		}
	}
	var notes []string
	if len(differ) > 0 {
		notes = append(notes, fmt.Sprintf("the image has another timing for %s, which the document had already; frame duration %d %d sets that of the first",
			frameList(differ), differ[0], im.Frames[differ[0]].MS))
	}
	if len(fr.frames) == had {
		return notes, nil
	}
	if err := c.restackFrames(fr); err != nil {
		return nil, err
	}
	for f := had; f < len(d.Frames); f++ {
		c.showReferences(f, f-1)
	}
	return append(notes, fmt.Sprintf("the image has %d frames, so %s added at the end", len(im.Frames), wereAdded(len(d.Frames)-had))), nil
}

// shrinkHint says how to make im fit the canvas of d.
func shrinkHint(im *importer.Image, d *doc.Doc) string {
	if n := im.FindScale(); n > 1 && im.W/n <= d.W && im.H/n <= d.H {
		return fmt.Sprintf("it looks like pixel art enlarged %d times; --detect-scale imports it at %dx%d", n, im.W/n, im.H/n)
	}
	return fmt.Sprintf("shrink it with --pixelate %dx%d, or make the canvas larger with resize", d.W, d.H)
}

func wereAdded(n int) string {
	if n == 1 {
		return "1 frame was"
	}
	return fmt.Sprintf("%d frames were", n)
}

// layerPixels gives the pixels of im's frames entries of d's palette, adding the
// colors that the palette of the import asks for and d doesn't have.
func layerPixels(d *doc.Doc, im *importer.Image, text string) ([][]doc.Index, []string, error) {
	n, quantize, err := quantizeTo(text)
	if err != nil {
		return nil, nil, err
	}
	if text == paletteDoc {
		if d.Palette.Len() == 1 {
			return nil, nil, errs.New(errs.Usage, "the document's palette is empty, so there is no color to match").
				WithHint("use --palette keep or --palette quantize:16, or load a palette first").WithArg("palette")
		}
		notes := harden(im, d.Palette.Entries)
		return newMatcher(d.Palette.Entries).all(im), notes, nil
	}
	var notes []string
	names := map[doc.RGBA]string{}
	switch {
	case quantize:
		notes = harden(im, nil)
		im.Quantize(n)
	case text != paletteKeep:
		src, err := importSource(text, "keep, doc or quantize:16")
		if err != nil {
			return nil, nil, err
		}
		pal, err := doc.New(1, 1)
		if err != nil {
			return nil, nil, err
		}
		if err := src.newPalette(pal); err != nil {
			return nil, nil, withArg(err, "palette")
		}
		entries := pal.Palette.Entries
		notes = harden(im, entries)
		m := newMatcher(entries)
		im.Map(func(c doc.RGBA) doc.RGBA { return entries[m.closest(c)].Color })
		for _, e := range entries {
			names[e.Color] = e.Name
		}
	}
	taken := takenNames(d)
	var fresh []doc.RGBA
	for _, c := range im.Colors() {
		if _, ok := d.Palette.ByColor(c); !ok {
			fresh = append(fresh, c)
		}
	}
	if room := doc.MaxKeys(d.KeyWidth) - (d.Palette.Len() - 1); len(fresh) > room {
		e := errs.New(errs.PaletteFull, "the image brings %s, and there are keys for %d more", plural(len(fresh), "new color"), room).
			WithHint("reduce them with --palette quantize:16, or use the document's colors with --palette doc").WithArg("palette")
		return nil, nil, e
	}
	keys := freeKeys(d, len(fresh))
	for i, c := range fresh {
		name := names[c]
		if name == "" {
			name = color.Name(c)
		}
		d.Palette.Entries = append(d.Palette.Entries, doc.Entry{Key: keys[i], Name: freeName(name, taken), Color: c})
	}
	return newMatcher(d.Palette.Entries).all(im), notes, nil
}

// freeKeys returns the first n keys that no entry of d has.
func freeKeys(d *doc.Doc, n int) []string {
	used := map[string]bool{}
	for _, e := range d.Palette.Entries {
		used[e.Key] = true
	}
	var out []string
	for k := range doc.AutoKeys(d.KeyWidth) {
		if len(out) == n {
			break
		}
		if !used[k] {
			out = append(out, k)
		}
	}
	return out
}

// ---- ramps

// autoRamps makes ramps of the colors that are in none, for --ramps auto. A
// ramp is called after the hue of its middle color, in the plural, which no
// generated color name is.
func autoRamps(d *doc.Doc) {
	in := map[doc.Index]bool{}
	for _, r := range d.Ramps {
		for _, s := range r.Steps {
			in[s] = true
		}
	}
	var (
		list []doc.RGBA
		at   []doc.Index
	)
	for i, e := range d.Palette.Entries {
		if i > 0 && !in[doc.Index(i)] {
			list, at = append(list, e.Color), append(at, doc.Index(i))
		}
	}
	limit := d.Lint.LowContrastDE
	if limit == 0 {
		limit = lint.DefaultLowContrastDE
	}
	taken := takenNames(d)
	for _, chain := range color.Chains(list, limit) {
		steps := make([]doc.Index, len(chain))
		for i, c := range chain {
			steps[i] = at[c]
		}
		base := doc.DefaultBase(len(steps))
		word := color.Hue(d.Palette.Entries[steps[base]].Color) + "s"
		d.Ramps[freeName(word, taken)] = doc.Ramp{Steps: steps, Base: base}
	}
}
