// Package mcp is the Model Context Protocol server of `pxo mcp`: a small
// set of tools over the op registry and the commands outside it
// (docs/agent-workflow.md#mcp-server-done).
package mcp

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/CeyhunBoran/pixopher/internal/command"
	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/guide"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/palettes"
)

// DefaultAuthor is who changes are by when the client and the environment
// name nobody. It differs from the command line's, so undo in one doesn't
// take back what was done in the other.
const DefaultAuthor = "mcp"

//go:embed text
var texts embed.FS

func text(name string) string {
	data, err := texts.ReadFile("text/" + name)
	if err != nil {
		panic(err) // the files are embedded, so only a wrong name can fail
	}
	return string(data)
}

// Config is what the server works with.
type Config struct {
	Ops     *ops.Registry
	Backend engine.Backend // forwards to `serve` when one runs
	Author  string         // DefaultAuthor when empty
	Version string         // of pixopher, told to clients
	Now     func() time.Time
	// Root is the directory that all files must be in. It must be the
	// working directory: paths, and the state look keeps, are relative.
	Root string
}

// Server answers the tool calls of one client.
type Server struct {
	cfg     Config
	root    root
	catalog *guide.Catalog
	manual  *guide.Catalog // catalog as the guide shows it
	mcp     *sdk.Server
	// mu makes calls run one at a time. Clients may send several at once,
	// and the record of the last look has no lock of its own.
	mu sync.Mutex
}

// New returns a server for cfg. It fails when the root can't be used.
func New(cfg Config) (*Server, error) {
	r, err := openRoot(cfg.Root)
	if err != nil {
		return nil, err
	}
	if cfg.Author == "" {
		cfg.Author = DefaultAuthor
	}
	s := &Server{cfg: cfg, root: r, catalog: command.Catalog(cfg.Ops)}
	s.manual = s.catalog.ForTools(s.manualTools(), changeFields)
	s.mcp = sdk.NewServer(&sdk.Implementation{Name: "pixopher", Title: "pixopher", Version: cfg.Version}, &sdk.ServerOptions{
		Instructions: strings.TrimSpace(text("instructions.md")),
		// The tools and resources never change while it runs.
		Capabilities: &sdk.ServerCapabilities{Tools: &sdk.ToolCapabilities{}, Resources: &sdk.ResourceCapabilities{}},
	})
	for _, t := range s.tools() {
		s.addTool(t)
	}
	if err := s.addResources(); err != nil {
		return nil, err
	}
	return s, nil
}

// Run answers the client on in and out until in ends or ctx is done. Nothing
// else may write to out.
func (s *Server) Run(ctx context.Context, in io.Reader, out io.Writer) error {
	rc, ok := in.(io.ReadCloser)
	if !ok {
		rc = io.NopCloser(in)
	}
	done := make(chan error, 1)
	go func() { done <- s.mcp.Run(ctx, &sdk.IOTransport{Reader: rc, Writer: nopCloser{out}}) }()
	var err error
	select {
	case err = <-done:
	case <-ctx.Done():
		// The session ends only once in does, which can be never. Let a
		// call that is running finish, and leave.
		s.mu.Lock()
		defer s.mu.Unlock()
		return nil
	}
	if err != nil && ctx.Err() == nil && !errors.Is(err, io.EOF) {
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	return nil
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }

func (s *Server) addTool(t tool) {
	no := false
	destructive := t.destructive
	specs := t.fields
	if !t.noFile {
		specs = append([]ops.ArgSpec{fileField}, specs...)
	}
	s.mcp.AddTool(&sdk.Tool{
		Name: "pixopher_" + t.name, Title: t.title, Description: t.desc, InputSchema: newSchema(specs),
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: t.readOnly, DestructiveHint: &destructive, OpenWorldHint: &no},
	}, func(_ context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		content, err := s.call(t, specs, req.Params.Arguments)
		if err != nil {
			return failure(err, specs, string(req.Params.Arguments)), nil
		}
		return &sdk.CallToolResult{Content: content}, nil
	})
}

func (s *Server) call(t tool, specs []ops.ArgSpec, raw json.RawMessage) ([]sdk.Content, error) {
	in, err := readInput(raw, specs)
	if err != nil {
		return nil, err
	}
	// Checks what the schema says before anything is opened.
	if _, err := in.args(specs); err != nil {
		return nil, err
	}
	file := ""
	if !t.noFile {
		if file, err = s.root.document(in["file"], "file"); err != nil {
			return nil, err
		}
	}
	return t.run(file, in)
}

// commandText is a command without arguments as hints quote it.
var commandText = regexp.MustCompile("`pxo ([a-z ]+)`")

// failure is the result of a call that failed: the line that the command
// line prints with --json, with the names of fields for those of flags.
func failure(err error, specs []ops.ArgSpec, given string) *sdk.CallToolResult {
	e := &errs.Error{Code: errs.IO, Message: err.Error()}
	if known, ok := errors.AsType[*errs.Error](err); ok {
		copied := *known
		e = &copied
	}
	// An error in a script is about the ops in it, which have flags.
	if e.Code != errs.ScriptError {
		e.Message, e.Hint = flagsToFields(e.Message, specs, given), flagsToFields(e.Hint, specs, given)
		if slices.ContainsFunc(specs, func(a ops.ArgSpec) bool { return a.Name == e.Arg }) {
			e.Arg = fieldName(e.Arg)
		}
	}
	// Where the command line has a command to run next, name the tool.
	switch {
	case e.Code == errs.ScriptError && e.Cause == errs.Usage:
		if m := commandText.FindStringSubmatch(e.Hint); m != nil && outsideHint[m[1]] != "" {
			e.Hint = outsideHint[m[1]]
			break
		}
		e.Hint = commandText.ReplaceAllStringFunc(e.Hint, func(c string) string {
			name := commandText.FindStringSubmatch(c)[1]
			if name == "new" || name == "import" || slices.Contains(ownTool, name) {
				return "pixopher_" + name
			}
			if tool, ok := outsideTool[name]; ok {
				return tool
			}
			return "pixopher_read with `" + name + "`"
		})
	case e.Code == errs.NoFile && e.Arg == "":
		e.Hint = "create it with pixopher_new"
	case e.Hint == "" && (e.Code == errs.UnknownColor || e.Cause == errs.UnknownColor):
		e.Hint = "pixopher_read with the command `palette list` gives the colors, or use a #hex color"
	}
	content, err := jsonLine(struct {
		OK    bool        `json:"ok"`
		Error *errs.Error `json:"error"`
	}{false, e})
	if err != nil {
		content = []sdk.Content{&sdk.TextContent{Text: err.Error()}}
	}
	return &sdk.CallToolResult{Content: content, IsError: true}
}

// jsonLine is v as the one line of JSON that --json prints.
func jsonLine(v any) ([]sdk.Content, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	return textContent(b.String()), nil
}

func textContent(s string) []sdk.Content {
	return []sdk.Content{&sdk.TextContent{Text: strings.TrimSuffix(s, "\n")}}
}

// guideText is the agent manual with how its commands map to tools.
func (s *Server) guideText() string { return strings.TrimSpace(text("guide.md") + s.manual.Guide()) }

func (s *Server) addResources() error {
	schema, err := jsonLine(s.catalog.Schema(s.catalog.Entries))
	if err != nil {
		return err
	}
	pals, err := libraryJSON()
	if err != nil {
		return err
	}
	for _, r := range []struct{ name, title, mime, desc, text string }{
		{"guide", "Agent guide", "text/markdown", "How to draw with pixopher: the loop, script syntax, every command and pixel art rules. The pixopher_guide tool returns the same text.", s.guideText()},
		{"schema", "Command schema", "application/json", "Every command with its arguments, types and defaults, as `pxo schema --json` prints it. It is large; the pixopher_guide tool explains one command.", schema[0].(*sdk.TextContent).Text},
		{"palettes", "Built-in palettes", "application/json", "The palettes that pixopher_new can start a document with: what each is good for, its colors and its ramps.", pals},
	} {
		uri := "pixopher://" + r.name
		s.mcp.AddResource(&sdk.Resource{URI: uri, Name: r.name, Title: r.title, Description: r.desc, MIMEType: r.mime},
			func(context.Context, *sdk.ReadResourceRequest) (*sdk.ReadResourceResult, error) {
				return &sdk.ReadResourceResult{Contents: []*sdk.ResourceContents{{URI: uri, MIMEType: r.mime, Text: r.text}}}, nil
			})
	}
	return nil
}

// libraryJSON lists the built-in palettes, each as `palette library <name>` shows it.
func libraryJSON() (string, error) {
	list := struct {
		Palettes []*command.LibraryPalette `json:"palettes"`
	}{}
	for _, name := range palettes.Names() {
		p, err := command.LibraryEntry(name)
		if err != nil {
			return "", err
		}
		list.Palettes = append(list.Palettes, p)
	}
	line, err := jsonLine(list)
	if err != nil {
		return "", err
	}
	return line[0].(*sdk.TextContent).Text, nil
}
