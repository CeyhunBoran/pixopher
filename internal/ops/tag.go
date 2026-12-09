package ops

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// Tags name a range of frames (docs/cli.md#layers-and-frames-m4, D105).

func init() {
	for _, op := range []Op{tagAddOp{}, tagRmOp{}, tagListOp{}} {
		Default.Register(op)
	}
}

type tagAddOp struct{}

func (tagAddOp) Spec() Spec {
	return Spec{
		Name: "tag add", Group: "tags", Mutates: true,
		Summary: "Name a range of frames, for animations and exports",
		Args: []ArgSpec{
			{Name: "name", Kind: KindString, Required: true, Help: "tag name"},
			{Name: "range", Kind: KindString, Required: true, Help: "<from>-<to>, or one frame number"},
			{Name: "dir", Kind: KindEnum, Flag: true, Enum: []string{doc.DirForward, doc.DirReverse, doc.DirPingpong}, Default: doc.DirForward, Help: "playback direction"},
		},
		Examples: []string{"tag add idle 0-3", "tag add walk 4-9 --dir pingpong"},
	}
}

// parseRange reads "<from>-<to>" or "<n>".
func parseRange(v string) (from, to int, ok bool) {
	lo, hi, two := strings.Cut(v, "-")
	if !two {
		hi = lo
	}
	if !isIndex(lo) || !isIndex(hi) {
		return 0, 0, false
	}
	from, _ = strconv.Atoi(lo)
	to, _ = strconv.Atoi(hi)
	return from, to, true
}

func (tagAddOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	name := a.String("name")
	if err := nameArg("name", name); err != nil {
		return err
	}
	for _, t := range d.Tags {
		if t.Name == name {
			return errs.New(errs.AlreadyExists, "tag %q already exists", name).
				WithHint("pick another name, or remove the tag first").WithArg("name")
		}
	}
	from, to, ok := parseRange(a.String("range"))
	if !ok || from > to {
		return errs.New(errs.Usage, "range %q is not <from>-<to> with from at most to", a.String("range")).
			WithHint("for example 0-3, or 2 for one frame").WithArg("range")
	}
	if to >= len(d.Frames) {
		return errs.New(errs.UnknownFrame, "there is no frame %d", to).
			WithHint("frames are 0..%d", len(d.Frames)-1).WithArg("range")
	}
	dir := doc.DirForward
	if a.Has("dir") {
		dir = a.String("dir")
	}
	d.Tags = append(d.Tags, doc.Tag{Name: name, From: from, To: to, Direction: dir})
	return nil
}

type tagRmOp struct{}

func (tagRmOp) Spec() Spec {
	return Spec{
		Name: "tag rm", Group: "tags", Mutates: true,
		Summary:  "Remove a tag; its frames stay",
		Args:     []ArgSpec{{Name: "name", Kind: KindString, Required: true, Help: "tag name"}},
		Examples: []string{"tag rm idle"},
	}
}

func (tagRmOp) Apply(ctx *Ctx, a Args) error {
	d := ctx.Doc
	name := a.String("name")
	for i, t := range d.Tags {
		if t.Name == name {
			d.Tags = append(d.Tags[:i:i], d.Tags[i+1:]...)
			return nil
		}
	}
	return unknownTag(d, "name", name)
}

type tagListOp struct{}

func (tagListOp) Spec() Spec {
	return Spec{
		Name: "tag list", Group: "tags", Summary: "List the tags with their frame ranges",
		Examples: []string{"tag list", "tag list --json"},
	}
}

// TagListReport is the result of tag list; its JSON form is the --json
// output of `pxo tag list`.
type TagListReport struct {
	Tags []TagInfo `json:"tags"` // in the order they were added
}

// TagInfo is one tag of a TagListReport.
type TagInfo struct {
	Name      string `json:"name"`
	From      int    `json:"from"`
	To        int    `json:"to"`
	Direction string `json:"direction"`
}

func (tagListOp) Observe(d *doc.Doc, _ Args) (Report, error) {
	r := TagListReport{Tags: []TagInfo{}}
	for _, t := range d.Tags {
		r.Tags = append(r.Tags, TagInfo{Name: t.Name, From: t.From, To: t.To, Direction: t.Direction})
	}
	return &r, nil
}

// Text is one line per tag: name, range and direction.
//
//	idle  0-3 forward
//	walk  4-9 pingpong
func (r *TagListReport) Text() string {
	if len(r.Tags) == 0 {
		return "no tags\n"
	}
	width := 0
	for _, t := range r.Tags {
		width = max(width, len(t.Name))
	}
	var b strings.Builder
	for _, t := range r.Tags {
		fmt.Fprintf(&b, "%-*s  %d-%d %s\n", width, t.Name, t.From, t.To, t.Direction)
	}
	return b.String()
}
