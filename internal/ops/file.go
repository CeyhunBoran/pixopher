package ops

import (
	"path/filepath"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/importer"
)

// File is the value of a KindFile argument: a file outside the document. An op
// never opens it, because it may run in a server with another working
// directory, or behind the root of mcp. Whoever parses the command reads it
// (Inline) and hands the content over. It is too large for the command's
// line, so the line only has the file's name, and the content travels beside it
// (Payload).
type File struct {
	Path string
	Data []byte // nil until it is read
}

// File returns the file argument called name, whose content must have been
// read.
func (a Args) File(name string) (*File, error) {
	f, _ := a[name].(*File)
	if f == nil || f.Data == nil {
		path := ""
		if f != nil {
			path = f.Path
		}
		return nil, errs.New(errs.IO, "the file %q was not read", path).WithArg(name)
	}
	return f, nil
}

// fileOf is the value and name of c's file argument, if it has one. An op has
// at most one.
func fileOf(c Call) (f *File, arg string) {
	if c.Op == nil {
		return nil, ""
	}
	for _, a := range c.Op.Spec().Args {
		if f, ok := c.Args[a.Name].(*File); ok && (a.Kind == KindFile || a.Source == SourcePart) {
			return f, a.Name
		}
	}
	return nil, ""
}

// Payload is the content of the file that c names, or nil. It goes with c's
// line to a server, which gives it to the call it parses (SetPayload).
func Payload(c Call) []byte {
	f, _ := fileOf(c)
	if f == nil {
		return nil
	}
	return f.Data
}

// SetPayload gives c the content of its file.
func SetPayload(c Call, data []byte) {
	if c.Op != nil && data != nil {
		// A line has house.pxo:door as plain text.
		for _, a := range c.Op.Spec().Args {
			if text, ok := c.Args[a.Name].(string); ok && a.Source == SourcePart {
				if _, _, other := cutSource(text); other {
					c.Args[a.Name] = &File{Path: text}
				}
			}
		}
	}
	if f, _ := fileOf(c); f != nil {
		f.Data = append([]byte{}, data...) // not nil, even for an empty file
	}
}

// ReadFile reads the file at path that the argument arg names. Each front end
// has its own: mcp checks the path against its root.
type ReadFile func(path, arg string) ([]byte, error)

// paletteFileArg is an op with an argument that may name a palette file.
type paletteFileArg interface{ paletteArg() string }

// Inliner reads the files that calls name (see Inline), each one once, so that
// all lines of a script see the same content.
type Inliner struct {
	file ReadFile
	data map[string][]byte
	docs map[string]*doc.Doc // parsed; not to be changed
}

// NewInliner returns an Inliner that reads with read.
func NewInliner(read ReadFile) *Inliner {
	return &Inliner{file: read, data: map[string][]byte{}, docs: map[string]*doc.Doc{}}
}

func (in *Inliner) read(path, arg string) ([]byte, error) {
	if data, ok := in.data[path]; ok {
		return data, nil
	}
	data, err := in.file(path, arg)
	if err == nil {
		in.data[path] = data
	}
	return data, err
}

// Inline is the Inline of one call alone.
func Inline(c *Call, read ReadFile) error { return NewInliner(read).Inline(c) }

// Inline reads the files that c names, so that the call has everything it
// needs. A palette file becomes the list of its colors in the call's own line:
// then the history log doesn't depend on a file that may change. Of another
// document only what the op needs goes along. Whoever parses a command calls
// it. Other calls are left alone.
func (in *Inliner) Inline(c *Call) error {
	if done, err := in.source(c); done || err != nil {
		return err
	}
	if f, arg := fileOf(*c); f != nil {
		data, err := in.read(f.Path, arg)
		if err != nil {
			return err
		}
		if data == nil {
			data = []byte{} // nil means not read
		}
		f.Data = data
	}
	p, ok := c.Op.(paletteFileArg)
	if !ok || !c.Args.Has(p.paletteArg()) {
		return nil
	}
	arg := p.paletteArg()
	path := c.Args.String(arg)
	if !importer.IsPaletteFile(path) {
		return nil
	}
	data, err := in.read(path, arg)
	if err != nil {
		return err
	}
	list, err := importer.ReadPalette(path, data)
	if err != nil {
		return withArg(err, arg)
	}
	if _, ok := p.(paletteLoadOp); ok {
		// The line only has the colors. The folder is left out, because people
		// share the log with the document.
		c.Caption = filepath.Base(path)
	}
	c.Args[arg] = swatchText(list)
	c.Line = Format(c.Op.Spec(), c.Args)
	return nil
}
