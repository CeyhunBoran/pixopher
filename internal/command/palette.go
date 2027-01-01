package command

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/importer"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// PaletteSaveSpec is palette save. Like export it changes no document and
// writes a file outside it, so it is a plain command and not an op.
var PaletteSaveSpec = ops.Spec{
	Name:    "palette save",
	Group:   "palette",
	Summary: "Write the palette to a file that other programs read",
	Args: []ops.ArgSpec{
		{Name: "out", Kind: ops.KindString, Required: true, Help: "output file; the format comes from its extension (" + importer.PaletteFormats + "); replaces the file that is there"},
	},
	Examples: []string{"palette save hero.gpl", "palette save out/hero.hex --json"},
}

// PaletteSave makes the palette file of the document at path. The caller
// writes it.
func PaletteSave(b engine.Backend, path string, args ops.Args) ([]File, []string, error) {
	warnings := []string{}
	d, err := b.Load(path)
	if err != nil {
		return nil, nil, err
	}
	var list []importer.Swatch
	out := args.String("out")
	seeThrough, invisible := 0, 0
	for _, e := range d.Palette.Entries[1:] {
		if e.Color.A == 0 && importer.KeepsAlpha(out) {
			invisible++ // in an image that is no color
			continue
		}
		if e.Color.A < 255 {
			seeThrough++
		}
		list = append(list, importer.Swatch{Color: e.Color, Name: e.Name})
	}
	if len(list) == 0 {
		return nil, nil, errs.New(errs.Usage, "the palette has no color to save").
			WithHint("add colors with palette add or palette load")
	}
	data, err := importer.WritePalette(out, docName(path), list)
	if err != nil {
		if e, ok := errors.AsType[*errs.Error](err); ok {
			e.Arg = "out"
		}
		return nil, nil, err
	}
	if seeThrough > 0 && !importer.KeepsAlpha(out) {
		what := "1 see-through color was"
		if seeThrough > 1 {
			what = fmt.Sprintf("%d see-through colors were", seeThrough)
		}
		warnings = append(warnings, fmt.Sprintf("%s saved as solid: %s files hold no alpha", what, strings.ToLower(filepath.Ext(out))))
	}
	if invisible > 0 {
		warnings = append(warnings, fmt.Sprintf("%d fully clear colors were left out: in a .png palette a clear pixel is no color", invisible))
	}
	return []File{{Path: out, Data: data, Arg: "out"}}, warnings, nil
}

// Stdin is the image of import and layer import that comes from stdin.
// ./- is a file of that name.
const Stdin = "-"

// ReadFile reads a file that an argument of an op names (see ops.Inline).
// It has no stdin: a script or an MCP client may be on it.
func ReadFile(path, arg string) ([]byte, error) {
	if path == Stdin {
		return nil, errs.New(errs.Usage, "%s can't be read from stdin here", arg).
			WithHint("name an image file; only import and layer import read stdin, and only as commands of their own, not in a script").WithArg(arg)
	}
	fail := func(err error) error {
		msg := err.Error()
		if errors.Is(err, fs.ErrNotExist) {
			msg = path + " does not exist"
		}
		return (&errs.Error{Code: errs.IO, Message: msg}).WithArg(arg)
	}
	if strings.HasSuffix(path, ops.Ext) {
		// A document: another process may be writing it.
		data, err := pxofile.ReadFile(path)
		if err != nil {
			return nil, fail(err)
		}
		return data, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fail(err)
	}
	defer func() { _ = f.Close() }()
	return readAll(f, path, arg)
}

// ReadStdin reads the file that the argument arg gives as - from stdin.
func ReadStdin(stdin io.Reader, arg string) ([]byte, error) {
	data, err := readAll(stdin, "stdin", arg)
	if err == nil && len(data) == 0 {
		return nil, errs.New(errs.Usage, "stdin is empty").WithHint("pipe an image into the command").WithArg(arg)
	}
	return data, err
}

// readAll reads r, which messages call name, up to the largest file allowed.
func readAll(r io.Reader, name, arg string) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, importer.MaxFile+1))
	if err != nil {
		return nil, (&errs.Error{Code: errs.IO, Message: err.Error()}).WithArg(arg)
	}
	if len(data) > importer.MaxFile {
		return nil, errs.New(errs.TooLarge, "%s is larger than %d MB", name, importer.MaxFile>>20).WithArg(arg)
	}
	return data, nil
}
