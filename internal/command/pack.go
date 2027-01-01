package command

import (
	"bytes"
	"fmt"
	"image"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/export"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/render"
)

// What export --sheet packed packs, the values of --pack.
const (
	packFrames  = "frames"
	packRegions = "regions"
	packParts   = "parts"
)

const (
	defaultPadding = 1
	maxPadding     = 64
)

// packed is one picture to pack: the same drawing in every variant.
type packed struct {
	export.PackedSprite
	from   string         // the document it is from, for messages
	images []*image.NRGBA // one for each variant
	box    image.Rectangle
}

// anchorData keeps the data of an anchor, if it has any.
func (p *packed) anchorData(name string, data map[string]any) {
	if len(data) == 0 {
		return
	}
	if p.AnchorData == nil {
		p.AnchorData = map[string]map[string]any{}
	}
	p.AnchorData[name] = data
}

// packSource is a document to pack.
type packSource struct {
	path, name string
	doc        *doc.Doc
	variants   []variantView
}

// exportPacked is export --sheet packed: the pictures of every document on
// one sheet, or on one sheet for each document when the path holds {name}.
func exportPacked(b engine.Backend, paths []string, args ops.Args) (files []File, warnings []string, err error) {
	format, err := exportFormat(args)
	if err != nil {
		return nil, nil, err
	}
	if err := checkExportFlags(args, format); err != nil {
		return nil, nil, err
	}
	sources := make([]packSource, len(paths))
	for i, path := range paths {
		named := func(err error) error {
			if len(paths) > 1 {
				return inDocument(path, err)
			}
			return err
		}
		d, err := b.Load(path)
		if err != nil {
			return nil, nil, named(err)
		}
		s := packSource{path: path, name: docName(path), doc: d}
		if s.variants, err = exportVariants(d, s.name, args); err != nil {
			return nil, nil, named(err)
		}
		sources[i] = s
	}
	sheets := [][]packSource{sources}
	if strings.Contains(args.String("out"), "{name}") {
		sheets = nil
		for _, s := range sources {
			sheets = append(sheets, []packSource{s})
		}
	}
	warnings = []string{}
	seen := map[string]string{}
	for _, sheet := range sheets {
		fs, ws, err := packSheet(sheet, args, format, seen)
		if err != nil {
			return nil, nil, err
		}
		files, warnings = append(files, fs...), append(warnings, ws...)
	}
	return files, warnings, nil
}

// packSheet makes one layout from the pictures of sources, an image of it for
// every variant, and the atlas that fits all of them.
func packSheet(sources []packSource, args ops.Args, format string, seen map[string]string) ([]File, []string, error) {
	variants := sources[0].variants
	for _, s := range sources[1:] {
		if !slices.EqualFunc(s.variants, variants, func(a, b variantView) bool { return a.label == b.label }) {
			return nil, nil, errs.New(errs.Usage, "%s has other variants than %s, so they can't share sheets", s.path, sources[0].path).
				WithHint("give every document the same variants, or list those that all have, such as --variants default,night").WithArg("variants")
		}
	}
	var pics []packed
	var warnings []string
	var tags []export.PackedTags
	for _, s := range sources {
		ps, ts, err := pictures(s, args)
		if err != nil {
			if len(sources) > 1 {
				err = inDocument(s.path, err)
			}
			return nil, nil, err
		}
		if len(ps) == 0 {
			warnings = append(warnings, fmt.Sprintf("%s has no %s, so nothing of it is on the sheet", s.path, args.String("pack")))
		}
		pics = append(pics, ps...)
		if len(ts) > 0 {
			tags = append(tags, export.PackedTags{Doc: s.name, Tags: ts})
		}
	}
	if len(pics) == 0 {
		what := args.String("pack")
		e := errs.New(errs.Usage, "there are no %s to pack", what).WithArg("pack")
		if what == packParts {
			return nil, nil, e.WithHint("add one with part add or part save, or leave out --pack to pack the whole drawing")
		}
		return nil, nil, e.WithHint("name one with region set, or leave out --pack to pack the whole drawing")
	}
	names := map[string]string{}
	for _, p := range pics {
		if from, ok := names[p.Name]; ok {
			return nil, nil, errs.New(errs.Usage, "two pictures are called %q, from %s and %s", p.Name, from, p.from).
				WithHint("an atlas finds a picture by its name: rename one, or write a sheet for each document with {name} in the path").WithArg("pack")
		}
		names[p.Name] = p.from
	}

	scale := args.Int("scale")
	padding := defaultPadding
	if args.Has("padding") {
		padding = args.Int("padding")
	}
	sizes := make([]image.Point, len(pics))
	var empty []string
	for i := range pics {
		pics[i].box = content(pics[i].images)
		if sizes[i] = pics[i].box.Size(); pics[i].box.Empty() {
			empty = append(empty, pics[i].Name)
		}
	}
	if len(empty) > 0 {
		what := strings.Join(empty, ", ")
		if len(empty) > 5 {
			what = fmt.Sprintf("%s and %d more", strings.Join(empty[:5], ", "), len(empty)-5)
		}
		warnings = append(warnings, "nothing is drawn in "+what+", so its rect in the atlas is empty")
	}
	size, at := export.Pack(sizes, padding, export.MaxSide/scale)
	if side := max(size.X, size.Y); side*scale > export.MaxSide {
		e := errs.New(errs.TooLarge, "the packed sheet is %dx%d at --scale %d", size.X*scale, size.Y*scale, scale)
		if side <= export.MaxSide {
			return nil, nil, e.WithHint("exports are at most %d px a side; the largest scale here is %d", export.MaxSide, export.MaxSide/side).WithArg("scale")
		}
		return nil, nil, e.WithHint("exports are at most %d px a side; split the pictures over several sheets", export.MaxSide).WithArg("out")
	}
	sprites := make([]export.PackedSprite, len(pics))
	for i := range pics {
		p := &pics[i]
		p.Rect = image.Rectangle{Min: at[i], Max: at[i].Add(sizes[i])}
		p.Offset = p.box.Min
		sprites[i] = scaled(p.PackedSprite, scale)
	}

	vals := map[string]string{
		"frame": "all", "tag": "all", "layer": "composite", "scale": strconv.Itoa(scale), "variant": variants[0].label,
	}
	if len(sources) == 1 {
		vals["name"] = sources[0].name
	} else if strings.Contains(args.String("atlas"), "{name}") {
		return nil, nil, errs.New(errs.Usage, "the sheet holds several documents, so the path of its atlas has no {name}").
			WithHint("leave {name} out of --atlas, or put it in the image's path too for a sheet of each document").WithArg("atlas")
	}
	if args.Has("tag") {
		vals["tag"] = args.String("tag")
	}
	if args.Has("layer") {
		vals["layer"] = args.String("layer")
	}
	path := func(arg string) (string, error) {
		p, err := expand(args.String(arg), arg, vals)
		if err == nil {
			err = claim(seen, p, arg)
		}
		return p, err
	}
	var files []File
	var images []export.VariantImage
	for v, variant := range variants {
		vals["variant"] = variant.label
		out, err := path("out")
		if err != nil {
			return nil, nil, err
		}
		sheet := image.NewNRGBA(image.Rectangle{Max: size})
		for i, p := range pics {
			// By the row: image/draw rounds see-through colors.
			from := p.images[v]
			for y := range sizes[i].Y {
				src := from.Pix[(p.box.Min.Y+y)*from.Stride+p.box.Min.X*4:]
				copy(sheet.Pix[sheet.PixOffset(at[i].X, at[i].Y+y):], src[:sizes[i].X*4])
			}
		}
		bg, err := background(variant.doc, args, format)
		if err != nil {
			return nil, nil, err
		}
		if bg != nil {
			sheet = export.Flatten(sheet, *bg)
		}
		var prefer []doc.RGBA
		for _, e := range variant.doc.Palette.Entries {
			prefer = append(prefer, e.Color)
		}
		var buf bytes.Buffer
		if format == "webp" {
			err = export.WebP(&buf, sheet, scale, prefer)
		} else {
			err = export.PNG(&buf, sheet, export.PNGOptions{Scale: scale, RGBA: args.Bool("rgba"), Palette: prefer})
		}
		if err != nil {
			return nil, nil, &errs.Error{Code: errs.IO, Message: err.Error()}
		}
		files = append(files, File{out, buf.Bytes(), "out"})
		images = append(images, export.VariantImage{Variant: variant.label, Image: filepath.Base(out)})
	}
	if !args.Has("atlas") {
		return files, warnings, nil
	}
	if len(variants) > 1 {
		if strings.Contains(args.String("atlas"), "{variant}") {
			return nil, nil, errs.New(errs.Usage, "one atlas fits every variant, so its path has no {variant}").
				WithHint("leave {variant} out of --atlas; the file lists the image of each").WithArg("atlas")
		}
	}
	out, err := path("atlas")
	if err != nil {
		return nil, nil, err
	}
	layout := export.AtlasPixopher
	if args.Has("atlas-format") {
		layout = args.String("atlas-format")
	}
	data := export.PackedAtlas(layout, images, size.Mul(scale), scale, sprites, tags)
	return append(files, File{out, data, "atlas"}), warnings, nil
}

// pictures returns what --pack takes from a document, in every variant, and
// the tags whose frames are all among them.
func pictures(s packSource, args ops.Args) ([]packed, []doc.Tag, error) {
	d := s.doc
	if args.String("pack") == packParts {
		var out []packed
		for _, name := range doc.SortedKeys(d.Parts) {
			part := d.Parts[name]
			p := packed{from: s.path}
			p.Name, p.Source = name, image.Pt(part.W, part.H)
			p.Data = d.Data[doc.DataOn(doc.DataPart, name)]
			p.Anchors = part.Anchors
			for a := range part.Anchors {
				p.anchorData(a, d.Data[doc.DataOnPartAnchor(name, a)])
			}
			p.DurationMS = d.Frames[0].DurationMS // only an Aseprite atlas wants one
			for _, v := range s.variants {
				img := image.NewNRGBA(image.Rect(0, 0, part.W, part.H))
				for i, at := range part.Pix {
					c := v.doc.Palette.Entries[at].Color
					copy(img.Pix[i*4:], []uint8{c.R, c.G, c.B, c.A})
				}
				p.images = append(p.images, img)
			}
			out = append(out, p)
		}
		return out, nil, nil
	}
	frames, err := exportFrames(d, args, "png", true)
	if err != nil {
		return nil, nil, err
	}
	views, err := exportViews(d, args)
	if err != nil {
		return nil, nil, err
	}
	// The pictures of each frame, whole or by region.
	type area struct {
		name string
		rect image.Rectangle
		data map[string]any
	}
	areas := []area{{s.name, image.Rect(0, 0, d.W, d.H), d.Data[doc.DataDoc]}}
	if args.String("pack") == packRegions {
		areas = nil
		for _, name := range doc.SortedKeys(d.Regions) {
			r := d.Regions[name]
			areas = append(areas, area{name, image.Rect(r.X, r.Y, r.X+r.W, r.Y+r.H), d.Data[doc.DataOn(doc.DataRegion, name)]})
		}
	}
	whole := make([][]*image.NRGBA, len(frames.list)) // by frame, then variant
	for i, f := range frames.list {
		for _, v := range s.variants {
			whole[i] = append(whole[i], render.CompositeWith(v.doc, f, views[0].opt))
		}
	}
	var out []packed
	for _, a := range areas {
		for i, f := range frames.list {
			p := packed{from: s.path}
			p.Name, p.Source, p.Data = a.name, a.rect.Size(), a.data
			p.DurationMS, p.Animated = d.Frames[f].DurationMS, len(frames.list) > 1
			if p.Animated {
				p.Name += "/" + strconv.Itoa(f)
			}
			p.Anchors = map[string]doc.Point{}
			for name, at := range d.Anchors {
				if own, ok := d.Frames[f].Anchors[name]; ok {
					at = own
				}
				if !image.Pt(at.X, at.Y).In(a.rect) {
					continue
				}
				p.Anchors[name] = doc.Point{X: at.X - a.rect.Min.X, Y: at.Y - a.rect.Min.Y}
				p.anchorData(name, d.Data[doc.DataOn(doc.DataAnchor, name)])
			}
			for _, img := range whole[i] {
				p.images = append(p.images, img.SubImage(a.rect).(*image.NRGBA))
			}
			out = append(out, p)
		}
	}
	var tags []doc.Tag
	if len(frames.list) > 1 && len(out) > 0 {
		for _, t := range d.Tags {
			if slices.Contains(frames.list, t.From) && slices.Contains(frames.list, t.To) {
				tags = append(tags, t)
			}
		}
	}
	return out, tags, nil
}

// content is the smallest rect, from the pictures' own corner, that holds
// what any of them shows. They have one size.
func content(imgs []*image.NRGBA) image.Rectangle {
	var box image.Rectangle
	for _, img := range imgs {
		w, h := img.Rect.Dx(), img.Rect.Dy()
		for y := range h {
			row := img.Pix[y*img.Stride:]
			for x := range w {
				if row[x*4+3] != 0 {
					box = box.Union(image.Rect(x, y, x+1, y+1))
				}
			}
		}
	}
	return box
}

func scaled(s export.PackedSprite, n int) export.PackedSprite {
	s.Rect = image.Rectangle{Min: s.Rect.Min.Mul(n), Max: s.Rect.Max.Mul(n)}
	s.Offset, s.Source = s.Offset.Mul(n), s.Source.Mul(n)
	anchors := make(map[string]doc.Point, len(s.Anchors))
	for name, p := range s.Anchors {
		anchors[name] = doc.Point{X: p.X * n, Y: p.Y * n}
	}
	s.Anchors = anchors
	return s
}
