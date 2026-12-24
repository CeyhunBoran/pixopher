package ops

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
)

type infoOp struct{}

func (infoOp) Spec() Spec {
	return Spec{
		Name: "info", Group: "document",
		Summary:  "Show the document's size, rev, palette size, symmetry, light, tile mode, layers, frames, regions, anchors and lint settings",
		Examples: []string{"info", "info hero.pxo --json"},
	}
}

// InfoReport is the result of info. Its JSON form is the --json output of
// `pxo info` (docs/cli.md#document).
type InfoReport struct {
	Rev      int               `json:"rev"`
	Size     [2]int            `json:"size"`      // [w, h]
	KeyWidth int               `json:"key_width"` // characters per pixel in grids
	Palette  int               `json:"palette"`   // entries other than transparent
	Symmetry InfoSymmetry      `json:"symmetry"`
	Layers   []InfoLayer       `json:"layers"` // bottom first
	Frames   []InfoFrame       `json:"frames"`
	Tags     []TagInfo         `json:"tags"`
	Regions  map[string][4]int `json:"regions"`         // name to [x, y, w, h]
	Anchors  map[string][2]int `json:"anchors"`         // name to [x, y], default positions
	Light    string            `json:"light,omitempty"` // the side the document is lit from

	Tile string `json:"tile,omitempty"` // x, y or xy when the canvas repeats

	// Only when set: the regions lit from another side, the first of them
	// winning where they overlap, and the document's lint settings.
	RegionLights []InfoRegionLight `json:"region_lights,omitempty"`
	Lint         *InfoLint         `json:"lint,omitempty"`
}

// InfoRegionLight is the light of one region in an InfoReport.
type InfoRegionLight struct {
	Region string `json:"region"`
	Light  string `json:"light"`
}

// InfoLint is the lint settings of an InfoReport that are not at their
// default, by their names in the file.
type InfoLint struct {
	MaxColors       int      `json:"max_colors,omitempty"`
	NearDuplicateDE float64  `json:"near_duplicate_delta_e,omitempty"`
	LowContrastDE   float64  `json:"low_contrast_delta_e,omitempty"`
	JaggyTolerance  int      `json:"jaggy_tolerance,omitempty"`
	FrameJitterPx   int      `json:"frame_jitter_px,omitempty"`
	Disable         []string `json:"disable,omitempty"`
	AllowAlpha      []string `json:"allow_alpha,omitempty"` // entry names
}

func infoLint(d *doc.Doc) *InfoLint {
	l := d.Lint
	r := InfoLint{
		MaxColors: l.MaxColors, NearDuplicateDE: l.NearDuplicateDE, LowContrastDE: l.LowContrastDE,
		JaggyTolerance: l.JaggyTolerance, FrameJitterPx: l.FrameJitterPx, Disable: l.Disable,
	}
	for _, k := range l.AllowAlpha {
		r.AllowAlpha = append(r.AllowAlpha, d.Palette.Entries[k].Name)
	}
	if reflect.DeepEqual(r, InfoLint{}) {
		return nil
	}
	return &r
}

// text is the lint line of info: "max_colors 12, disable banding,jaggy-line".
func (l *InfoLint) text() string {
	var out []string
	add := func(key string, set bool, v any) {
		if set {
			out = append(out, fmt.Sprintf("%s %v", key, v))
		}
	}
	add("max_colors", l.MaxColors > 0, l.MaxColors)
	add("near_duplicate_delta_e", l.NearDuplicateDE > 0, l.NearDuplicateDE)
	add("low_contrast_delta_e", l.LowContrastDE > 0, l.LowContrastDE)
	add("jaggy_tolerance", l.JaggyTolerance > 0, l.JaggyTolerance)
	add("frame_jitter_px", l.FrameJitterPx > 0, l.FrameJitterPx)
	add("disable", len(l.Disable) > 0, strings.Join(l.Disable, ","))
	add("allow_alpha", len(l.AllowAlpha) > 0, strings.Join(l.AllowAlpha, ","))
	return strings.Join(out, ", ")
}

// InfoSymmetry is the document's symmetry in an InfoReport. The axes are
// kept when the mode is off.
type InfoSymmetry struct {
	Mode  string  `json:"mode"`   // off, x, y or xy
	AxisX float64 `json:"axis_x"` // vertical axis, a multiple of 0.5
	AxisY float64 `json:"axis_y"` // horizontal axis
}

// InfoLayer is one layer of an InfoReport.
type InfoLayer struct {
	Name    string `json:"name"`
	Visible bool   `json:"visible"`
	Locked  bool   `json:"locked"`
	Opacity int    `json:"opacity"`
	Blend   string `json:"blend"`
	Active  bool   `json:"active"` // the layer commands draw on

	Reference bool `json:"reference,omitempty"` // to draw over; not exported
}

// InfoFrame is one frame of an InfoReport.
type InfoFrame struct {
	DurationMS int  `json:"duration_ms"`
	Active     bool `json:"active"` // the frame commands act on
}

// Observe reports the document's structure. It never reads pixels.
func (infoOp) Observe(d *doc.Doc, _ Args) (Report, error) {
	r := InfoReport{
		Rev: d.Rev, Size: [2]int{d.W, d.H}, KeyWidth: d.KeyWidth, Palette: d.Palette.Len() - 1,
		Symmetry: InfoSymmetry{Mode: d.Symmetry.Mode, AxisX: d.Symmetry.AxisX, AxisY: d.Symmetry.AxisY},
		Layers:   make([]InfoLayer, len(d.Layers)),
		Frames:   make([]InfoFrame, len(d.Frames)),
		Tags:     []TagInfo{},
		Regions:  make(map[string][4]int, len(d.Regions)),
		Anchors:  make(map[string][2]int, len(d.Anchors)),
		Light:    d.Meta.Light,
		Tile:     d.Meta.Tile,
		Lint:     infoLint(d),
	}
	for _, l := range d.Meta.RegionLights {
		r.RegionLights = append(r.RegionLights, InfoRegionLight{Region: l.Region, Light: l.Light})
	}
	for i, l := range d.Layers {
		r.Layers[i] = InfoLayer{Name: l.Name, Visible: l.Visible, Locked: l.Locked, Opacity: int(l.Opacity), Blend: l.Blend, Active: i == d.ActiveLayer(), Reference: l.Reference}
	}
	for i, f := range d.Frames {
		r.Frames[i] = InfoFrame{DurationMS: f.DurationMS, Active: i == d.ActiveFrame()}
	}
	for _, t := range d.Tags {
		r.Tags = append(r.Tags, TagInfo{Name: t.Name, From: t.From, To: t.To, Direction: t.Direction})
	}
	for name, v := range d.Regions {
		r.Regions[name] = [4]int{v.X, v.Y, v.W, v.H}
	}
	for name, p := range d.Anchors {
		r.Anchors[name] = [2]int{p.X, p.Y}
	}
	return &r, nil
}

// Text is the human form, one labelled line per item:
//
//	size     16x16
//	rev      12
//	palette  6 colors, key width 1
//	symmetry x, axis x 8
//	layers   body (active), shine (hidden)
//	frames   1 (120 ms)
//	tags     idle 0-3, walk 4-9 pingpong
//	regions  flask 3,4 10,11; neck 6,1 4,3
//	anchors  cork 8,1
//
// A tile line comes before the layers in a document that repeats. A light
// line follows symmetry once the document has a light, with the
// regions lit from another side ("top-left, face right"), and a lint line
// comes last when lint has settings.
func (r *InfoReport) Text() string {
	var b strings.Builder
	line := func(label, value string) { fmt.Fprintf(&b, "%-8s %s\n", label, value) }
	line("size", fmt.Sprintf("%dx%d", r.Size[0], r.Size[1]))
	line("rev", fmt.Sprint(r.Rev))
	colors := "colors"
	if r.Palette == 1 {
		colors = "color"
	}
	line("palette", fmt.Sprintf("%d %s, key width %d", r.Palette, colors, r.KeyWidth))
	line("symmetry", r.Symmetry.text())
	var lights []string
	if r.Light != "" {
		lights = append(lights, r.Light)
	}
	for _, l := range r.RegionLights {
		lights = append(lights, l.Region+" "+l.Light)
	}
	if len(lights) > 0 {
		line("light", strings.Join(lights, ", "))
	}

	if r.Tile != "" {
		line("tile", r.Tile)
	}

	layers := make([]string, len(r.Layers))
	for i, l := range r.Layers {
		var notes []string
		if l.Active && len(r.Layers) > 1 { // with one layer there is nothing to tell apart
			notes = append(notes, "active")
		}
		if !l.Visible {
			notes = append(notes, "hidden")
		}
		if l.Reference {
			notes = append(notes, "reference")
		}
		if l.Locked {
			notes = append(notes, "locked")
		}
		if l.Opacity != doc.DefaultOpacity {
			notes = append(notes, fmt.Sprintf("opacity %d", l.Opacity))
		}
		if l.Blend != doc.DefaultBlend {
			notes = append(notes, l.Blend)
		}
		layers[i] = l.Name
		if len(notes) > 0 {
			layers[i] += " (" + strings.Join(notes, ", ") + ")"
		}
	}
	line("layers", strings.Join(layers, ", "))

	durations := make([]string, len(r.Frames))
	for i, f := range r.Frames {
		durations[i] = fmt.Sprint(f.DurationMS)
	}
	frames := fmt.Sprintf("%d (%s ms)", len(r.Frames), strings.Join(durations, ", "))
	if i := slices.IndexFunc(r.Frames, func(f InfoFrame) bool { return f.Active }); i >= 0 && len(r.Frames) > 1 {
		frames += fmt.Sprintf(", active %d", i)
	}
	line("frames", frames)
	if len(r.Tags) > 0 {
		tags := make([]string, len(r.Tags))
		for i, t := range r.Tags {
			tags[i] = fmt.Sprintf("%s %d-%d", t.Name, t.From, t.To)
			if t.Direction != doc.DefaultDirection {
				tags[i] += " " + t.Direction
			}
		}
		line("tags", strings.Join(tags, ", "))
	}

	regions := make([]string, 0, len(r.Regions))
	for _, name := range doc.SortedKeys(r.Regions) {
		v := r.Regions[name]
		regions = append(regions, fmt.Sprintf("%s %d,%d %d,%d", name, v[0], v[1], v[2], v[3]))
	}
	line("regions", orNone(strings.Join(regions, "; ")))
	anchors := make([]string, 0, len(r.Anchors))
	for _, name := range doc.SortedKeys(r.Anchors) {
		p := r.Anchors[name]
		anchors = append(anchors, fmt.Sprintf("%s %d,%d", name, p[0], p[1]))
	}
	line("anchors", orNone(strings.Join(anchors, "; ")))
	if r.Lint != nil {
		line("lint", r.Lint.text())
	}
	return b.String()
}

// text is the symmetry line of info: "off", "x, axis x 8" or
// "xy, axis x 8.5, axis y 8".
func (s InfoSymmetry) text() string {
	axis := func(a float64) string { return strconv.FormatFloat(a, 'f', -1, 64) }
	switch s.Mode {
	case doc.SymX:
		return "x, axis x " + axis(s.AxisX)
	case doc.SymY:
		return "y, axis y " + axis(s.AxisY)
	case doc.SymXY:
		return "xy, axis x " + axis(s.AxisX) + ", axis y " + axis(s.AxisY)
	}
	return s.Mode
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}
