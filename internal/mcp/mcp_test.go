package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/script"
)

// client is an MCP client connected to a server whose root is the working
// directory of the test.
type client struct {
	t   *testing.T
	ses *sdk.ClientSession
	log strings.Builder // the transcript, for golden files
}

// connect starts a server in a new directory, which has an outside next to
// it, and connects to it.
func connect(t *testing.T) *client {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "root")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	srv, err := New(Config{
		Ops: ops.Default, Backend: engine.Direct{}, Version: "test", Root: dir,
		Now: func() time.Time { return time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatal(err)
	}
	a, b := sdk.NewInMemoryTransports()
	if _, err := srv.mcp.Connect(t.Context(), a, nil); err != nil {
		t.Fatal(err)
	}
	ses, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil).Connect(t.Context(), b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ses.Close() })
	return &client{t: t, ses: ses}
}

// call calls a tool with a JSON object and returns its text and image.
func (c *client) call(tool, args string) (text string, img []byte, isErr bool) {
	c.t.Helper()
	res, err := c.ses.CallTool(c.t.Context(), &sdk.CallToolParams{Name: "pixopher_" + tool, Arguments: json.RawMessage(args)})
	if err != nil {
		c.t.Fatalf("%s %s: %v", tool, args, err)
	}
	for _, x := range res.Content {
		switch x := x.(type) {
		case *sdk.TextContent:
			text += x.Text
		case *sdk.ImageContent:
			if x.MIMEType != "image/png" {
				c.t.Errorf("%s returned a %s", tool, x.MIMEType)
			}
			img = x.Data
		}
	}
	c.log.WriteString("> " + tool + " " + args + "\n")
	if img != nil {
		c.log.WriteString("(image)\n")
	}
	c.log.WriteString(text + "\n\n")
	return text, img, res.IsError
}

func (c *client) ok(tool, args string) string {
	c.t.Helper()
	text, _, isErr := c.call(tool, args)
	if isErr {
		c.t.Fatalf("%s %s failed: %s", tool, args, text)
	}
	return text
}

// fails calls a tool that must fail with code.
func (c *client) fails(tool, args, code string) {
	c.t.Helper()
	text, _, isErr := c.call(tool, args)
	var e struct {
		OK    bool `json:"ok"`
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(text), &e); err != nil || !isErr || e.OK || e.Error.Code != code {
		c.t.Errorf("%s %s: got %q (error %v), want code %s", tool, args, text, isErr, code)
	}
}

// TestOutsideTool: every command that can't run in a script has a tool, or a word
// on what to do instead.
func TestOutsideTool(t *testing.T) {
	for _, name := range script.Outside {
		if outsideTool[name] == "" && outsideHint[name] == "" {
			t.Errorf("no tool for %s", name)
		}
	}
	if n := len(outsideTool) + len(outsideHint); n != len(script.Outside) {
		t.Errorf("%d tools and hints for %d commands", n, len(script.Outside))
	}
}

// TestSession draws, looks, lints and exports a sprite with nothing but the
// tools, and compares every answer with the golden transcript.
func TestSession(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	c := connect(t)
	c.ok("new", `{"file": "art/potion.pxo", "size": "16x16"}`)
	c.ok("read", `{"file": "art/potion.pxo", "command": "palette list"}`)
	c.ok("run", `{"file": "art/potion.pxo", "message": "block in", "script": "ellipse 8,10 6,5 green\nrect 6,2 4,4 green\n--- light it\noutline --selective\npx 5,8 white\ngrid 7,9 <<\nw.w\n>>"}`)
	text, img, _ := c.call("look", `{"file": "art/potion.pxo", "zoom": 4, "critique": true}`)
	if !strings.Contains(text, `"findings"`) || strings.Contains(text, `"path"`) {
		t.Errorf("look says %s", text)
	}
	if _, err := png.Decode(bytes.NewReader(img)); err != nil {
		t.Errorf("look's image: %v", err)
	}
	if _, err := os.Stat(".pixopher/look.png"); err == nil {
		t.Error("look wrote a file that nobody asked for")
	}
	c.ok("run", `{"file": "art/potion.pxo", "script": "px 0,0 red", "expect_rev": 2}`)
	if text, _, _ := c.call("look", `{"file": "art/potion.pxo", "zoom": "4", "variants": false, "out": "look.png"}`); !strings.Contains(text, `"since":2,"changed":1`) || !strings.Contains(text, `"path":"look.png"`) {
		t.Errorf("the second look says %s", text)
	}
	c.ok("show", `{"file": "art/potion.pxo", "region": [4, 7, 8, 4]}`)
	c.ok("read", `{"file": "art/potion.pxo", "command": "pxo diff --grid --json"}`)
	c.ok("lint", `{"file": "art/potion.pxo", "rule": "orphan-pixel"}`)
	c.ok("info", `{"file": "art/potion.pxo"}`)
	c.ok("history", `{"file": "art/potion.pxo", "action": "checkpoint", "name": "dot"}`)
	c.ok("history", `{"file": "art/potion.pxo", "action": "undo"}`)
	// A client that fills in every default.
	c.ok("history", `{"file": "art/potion.pxo", "action": "redo", "n": 1, "step": false, "limit": 20, "name": "", "to": null}`)
	c.ok("history", `{"file": "art/potion.pxo", "action": "undo", "message": "no dot"}`)
	c.ok("history", `{"file": "art/potion.pxo", "action": "restore", "to": "dot", "dry_run": true}`)
	c.ok("history", `{"file": "art/potion.pxo", "action": "log", "limit": 3}`)
	c.ok("export", `{"file": "art/potion.pxo", "out": "out/potion.png", "scale": 8}`)
	c.ok("export", `{"file": "art/potion.pxo", "out": "out/{name}.gif", "timelapse": true}`)
	c.ok("export", `{"file": "art/potion.pxo", "out": "out/potion.jpg", "scale": 8, "bg": "#1a1c2c", "quality": 90}`)
	c.ok("export", `{"file": "art/potion.pxo", "out": "out/potion.webp", "scale": 8, "resample": "", "sizes": ""}`)
	c.ok("export", `{"file": "art/potion.pxo", "out": "out/potion.ico", "sizes": "16,48", "resample": "nearest"}`)
	c.ok("import", `{"image": "out/potion.png", "file": "art/copy.pxo", "detect_scale": true, "ramps": "auto"}`)
	c.ok("run", `{"file": "art/potion.pxo", "script": "layer import out/potion.png ref --reference --detect-scale"}`)
	c.ok("export", `{"file": "art/potion.pxo", "out": "out/potion.gpl", "scale": 1, "rgba": false}`)
	c.ok("new", `{"file": "art/path.pxo", "size": "40x8"}`)
	c.ok("run", `{"file": "art/path.pxo", "script": "rect 2,2 4,4 red\nrect 10,0 4,8 red\nrect 16,2 8,4 red\nrect 24,0 16,8 red"}`)
	c.fails("autotile", `{"file": "art/path.pxo", "layer": "main"}`, "usage")
	c.fails("autotile", `{"file": "art/path.pxo", "layer": "main", "out": "../sheet.pxo"}`, "outside_root")
	c.ok("autotile", `{"file": "art/path.pxo", "layer": "main", "out": "art/sheet.pxo", "template": "wang16", "dry_run": true}`)
	if _, err := os.Stat("art/sheet.pxo"); err == nil {
		t.Error("a dry run made the sheet")
	}
	c.ok("autotile", `{"file": "art/path.pxo", "layer": "main", "out": "sheets/path.pxo", "template": "", "frame": ""}`)
	c.fails("autotile", `{"file": "art/path.pxo", "layer": "main", "out": "sheets/path.pxo"}`, "file_exists")
	c.fails("autotile", `{"file": "art/path.pxo", "layer": "main", "out": "sheets/map.pxo", "preview": "../map.png"}`, "outside_root")
	c.fails("autotile", `{"file": "art/path.pxo", "layer": "main", "out": "sheets/map.pxo", "preview": "map.pxo"}`, "unsupported_format")
	if _, img, isErr := c.call("autotile", `{"file": "art/path.pxo", "layer": "main", "out": "sheets/map.pxo", "preview": "maps/path.png"}`); isErr || img == nil {
		t.Error("autotile returned no map")
	}
	c.ok("look", `{"file": "sheets/path.pxo"}`)
	c.ok("list", `{}`)
	c.fails("import", `{"image": "out/potion.png", "file": "art/copy.pxo"}`, "file_exists")
	c.fails("import", `{"image": "out/nope.png", "file": "art/x.pxo"}`, "io")
	for _, f := range []string{"out/potion.png", "out/potion.gif", "out/potion.gpl", "look.png", "maps/path.png"} {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("%s was not written", f)
		}
	}
	golden.Check(t, filepath.Join(testdata, "session.golden"), []byte(c.log.String()))
}

// TestErrors checks what an agent gets for a mistake.
func TestErrors(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	c := connect(t)
	c.fails("run", `{"file": "a.pxo", "script": "px 1,1 ink"}`, "no_file")
	c.ok("new", `{"file": "a.pxo", "size": "8x8"}`)
	c.fails("new", `{"file": "a.pxo"}`, "file_exists")
	c.fails("new", `{"file": "a.png"}`, "usage")
	c.fails("new", `{"file": "dir/a.png"}`, "usage")
	if _, err := os.Stat("dir"); err == nil {
		t.Error("a refused new made its directory")
	}
	c.fails("new", `{}`, "usage")
	c.fails("run", `{"file": "a.pxo"}`, "usage")
	c.fails("run", `{"file": "a.pxo", "script": "px 1,1 ink\npx 1,1 inc"}`, "script_error")
	c.fails("run", `{"file": "a.pxo", "script": "show"}`, "script_error")
	// Stdin and stdout carry the protocol, so - is neither an image nor an output.
	c.fails("run", `{"file": "a.pxo", "script": "layer import - x"}`, "script_error")
	c.fails("import", `{"file": "b.pxo", "image": "-"}`, "usage")
	c.fails("export", `{"file": "a.pxo", "out": "-", "format": "png"}`, "usage")
	c.fails("run", `{"file": "a.pxo", "script": "px 1,1 ink", "expect_rev": 7}`, "rev_conflict")
	c.fails("run", `{"file": "a.pxo", "script": "px 1,1 ink", "msg": "x"}`, "usage")
	c.fails("run", `{"file": "a.pxo", "script": "px 1,1 ink", "pace": "1h"}`, "usage")
	c.fails("look", `{"file": "a.pxo", "zoom": 0}`, "usage")
	c.fails("look", `{"file": "a.pxo", "zoom": {"x": 1}}`, "usage")
	c.fails("look", `{"file": "a.pxo", "out": "a.pxo"}`, "unsupported_format")
	c.fails("lint", `{"file": "a.pxo", "all_frames": true, "frame": 0}`, "usage")
	c.fails("read", `{"file": "a.pxo", "command": "rect 1,1 2,2 ink"}`, "usage")
	c.fails("read", `{"file": "a.pxo", "command": "undo"}`, "usage")
	c.fails("read", `{"file": "a.pxo", "command": "look"}`, "usage")
	c.fails("read", `{"file": "a.pxo", "command": "pxo"}`, "usage")
	c.fails("history", `{"file": "a.pxo", "action": "rewind"}`, "usage")
	c.fails("history", `{"file": "a.pxo", "action": "restore"}`, "usage")
	c.fails("history", `{"file": "a.pxo", "action": "log", "name": "x"}`, "usage")
	c.fails("export", `{"file": "a.pxo", "out": "a.bmp"}`, "unsupported_format")
	c.fails("export", `{"file": "a.pxo", "out": "a.gpl", "scale": 2}`, "usage")
	c.fails("export", `{"file": "a.pxo", "out": "{name}.gpl"}`, "usage")
	c.fails("export", `{"file": "a.pxo", "out": "a.gpl", "format": "png"}`, "usage")
	c.fails("export", `{"file": "a.pxo", "out": "a.gpl", "format": "gif", "timelapse": true}`, "usage")
	c.fails("export", `{"file": "a.pxo", "out": "a.json", "scale": 2}`, "usage")
	c.fails("read", `{"file": "a.pxo", "command": "palette save a.gpl"}`, "usage")
	c.fails("list", `{"dir": "nope"}`, "io")
	c.fails("list", `{"dir": "a.pxo"}`, "usage")
	c.fails("guide", `{"topic": "rectt"}`, "usage")
	c.fails("info", `{"file": "b.pxo"}`, "no_file")
	c.fails("look", `{"file": "a.pxo --critique"}`, "no_file")
	c.fails("history", `{"file": "a.pxo", "action": "restore", "name": "x"}`, "usage")
	c.fails("history", `{"file": "a.pxo", "action": "undo"}`, "no_history")
	c.fails("run", `{"file": "a.pxo", "script": "rect 1,1 2,2 chartreuse"}`, "script_error")
	c.fails("run", `{"file": "a.pxo", "script": "pxo rect 1,1 2,2 ink"}`, "script_error")
	c.fails("run", `{"file": "a.pxo", "script": "look"}`, "script_error")
	c.fails("run", `{"file": "a.pxo", "script": "tileset autotile grass -o b.pxo"}`, "script_error")
	c.fails("run", `{"file": "a.pxo", "script": "undo"}`, "script_error")
	c.fails("run", `{"file": "a.pxo", "script": "palette library db16"}`, "script_error")
	c.fails("run", `{"file": "a.pxo", "script": "palette list"}`, "script_error")
	c.ok("run", `{"file": "a.pxo", "script": "rect 1,1 6,6 ink\npx 4,4 red"}`)
	c.fails("read", `{"file": "a.pxo", "command": "lint --rule orphan-pixel --fail-on warn"}`, "lint_failed")
	before, _ := os.ReadFile("a.pxo")
	c.fails("export", `{"file": "a.pxo", "out": "a.pxo", "format": "png"}`, "unsupported_format")
	c.fails("export", `{"file": "a.pxo", "out": "a.pxo", "format": "gif", "timelapse": true}`, "unsupported_format")
	c.fails("export", `{"file": "a.pxo", "out": "s.png", "sheet": "row", "atlas": "a.PXO"}`, "unsupported_format")
	c.fails("export", `{"file": "a.pxo", "out": "a.pxo.log", "format": "png"}`, "unsupported_format")
	if after, _ := os.ReadFile("a.pxo"); !bytes.Equal(before, after) {
		t.Error("an export replaced the document")
	}
	if _, err := os.Stat("s.png"); err == nil {
		t.Error("the sheet was written although its atlas was refused")
	}
	golden.Check(t, filepath.Join(testdata, "errors.golden"), []byte(c.log.String()))
}

// TestTools is the golden test of what clients are told: the tools with
// their fields are public API.
func TestTools(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	c := connect(t)
	res, err := c.ses.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(struct {
		Instructions string      `json:"instructions"`
		Tools        []*sdk.Tool `json:"tools"`
	}{c.ses.InitializeResult().Instructions, res.Tools}); err != nil {
		t.Fatal(err)
	}
	golden.Check(t, filepath.Join(testdata, "tools.golden"), b.Bytes())

	// What docs/stability.md promises of them: names, types, the fields a call
	// needs, listed values and defaults. The texts are free to change.
	var list struct {
		Tools []struct {
			Name        string
			InputSchema struct {
				Required   []string
				Properties map[string]struct {
					Type    any
					Enum    []any
					Default any
				}
			}
		}
	}
	if err := json.Unmarshal(b.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	var facts []string
	for _, tool := range list.Tools {
		slices.Sort(tool.InputSchema.Required)
		facts = append(facts, "tool "+tool.Name, fmt.Sprintf("tool %s requires %v", tool.Name, tool.InputSchema.Required))
		for name, f := range tool.InputSchema.Properties {
			field := "tool " + tool.Name + " field " + name
			facts = append(facts, fmt.Sprintf("%s type=%v default=%v", field, f.Type, f.Default))
			for _, v := range f.Enum {
				facts = append(facts, fmt.Sprintf("%s takes %v", field, v))
			}
		}
	}
	golden.Stable(t, filepath.Join(testdata, "stable.txt"), facts)
}

// The pages of the manual show no flag that a tool has no field for.
func TestManualIsForTools(t *testing.T) {
	c := connect(t)
	for _, topic := range []string{"rect", "new", "export", "undo", "palette list", "look", "tileset autotile"} {
		text := c.ok("guide", `{"topic": "`+topic+`"}`)
		for _, flag := range []string{"--json", "--no-server", "--file"} {
			if strings.Contains(strings.Split(text, "## Examples")[0], flag) {
				t.Errorf("the page of %s names %s:\n%s", topic, flag, text)
			}
		}
		if topic == "export" && strings.Contains(text, "`--out <") {
			t.Error("the page of export has out twice")
		}
	}
	// A command that is a tool is described with the tool's own fields.
	for topic, want := range map[string]struct{ has, not string }{
		"run":             {"`script`: text; required; one op per line", "stdin"},
		"look":            {"also write the sheet", ".pixopher/look.png"},
		"undo":            {"default mcp", "PIXOPHER_AUTHOR"},
		"rect":            {"default mcp", "PIXOPHER_AUTHOR"},
		"export":          {".gpl", "<out>"},
		"lint":            {"pixopher_lint", "fail"},
		"show":            {"The grid as text", "`ansi`"},
		"import":          {`"scale":4`, "--json"},
		"palette save":    {"pixopher_export", "--json"},
		"palette list":    {"pixopher_read", "--json"},
		"palette library": {"pixopher://palettes", "terminal"},
	} {
		text := c.ok("guide", `{"topic": "`+topic+`"}`)
		if !strings.Contains(text, want.has) || strings.Contains(text, want.not) {
			t.Errorf("the page of %s should have %q and not %q:\n%s", topic, want.has, want.not, text)
		}
	}
	if text := c.ok("guide", `{"topic": "rect"}`); !strings.Contains(text, "`message`") || !strings.Contains(text, "pixopher_run") {
		t.Errorf("the page of rect: %s", text)
	}
}

func TestList(t *testing.T) {
	c := connect(t)
	if got := c.ok("list", `{}`); got != `{"ok":true,"documents":[],"warnings":[]}` {
		t.Errorf("an empty root lists %s", got)
	}
	for _, f := range []string{"b.pxo", "a.pxo", "art/hero.pxo", ".hidden/x.pxo"} {
		c.ok("new", `{"file": "`+f+`", "size": "2x2"}`)
	}
	if err := os.MkdirAll("dir.pxo", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("notes.txt", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" { // links need a privilege there
		out := filepath.Join("..", "secret.pxo")
		if err := os.WriteFile(out, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		for link, to := range map[string]string{"away.pxo": out, "gone.pxo": "nowhere.pxo", "up": ".."} {
			if err := os.Symlink(to, link); err != nil {
				t.Fatal(err)
			}
		}
		c.fails("list", `{"dir": "up"}`, "outside_root")
		abs, err := filepath.Abs("art")
		if err != nil {
			t.Fatal(err)
		}
		for link, to := range map[string]string{"near": "art", "far": abs} {
			if err := os.Symlink(to, link); err != nil {
				t.Fatal(err)
			}
			if got := c.ok("list", `{"dir": "`+link+`"}`); got != `{"ok":true,"documents":["art/hero.pxo"],"warnings":[]}` {
				t.Errorf("list of the link %s: %s", link, got)
			}
			if err := os.Remove(link); err != nil {
				t.Fatal(err)
			}
		}
		if os.Geteuid() != 0 { // root reads everything
			if err := os.Mkdir("shut", 0o000); err != nil {
				t.Fatal(err)
			}
			c.fails("list", `{"dir": "shut"}`, "io")
			if got := c.ok("list", `{}`); !strings.Contains(got, "can't be read") || !strings.Contains(got, "art/hero.pxo") {
				t.Errorf("list with a closed directory: %s", got)
			}
			if err := os.Remove("shut"); err != nil {
				t.Fatal(err)
			}
		}
	}
	if got := c.ok("list", `{}`); got != `{"ok":true,"documents":["a.pxo","art/hero.pxo","b.pxo"],"warnings":[]}` {
		t.Errorf("list: %s", got)
	}
	if got := c.ok("list", `{"dir": "art"}`); got != `{"ok":true,"documents":["art/hero.pxo"],"warnings":[]}` {
		t.Errorf("list of art: %s", got)
	}
	c.fails("list", `{"dir": ".."}`, "outside_root")

	root, err := openRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{root: root}
	if got := s.list(".", 1, 100); len(got.Documents) != 1 || len(got.Warnings) != 1 || !strings.Contains(got.Warnings[0], "first 1 documents") {
		t.Errorf("at most one: %+v", got)
	}
	if got := s.list(".", 10, 2); len(got.Documents) != 0 || len(got.Warnings) != 1 || !strings.Contains(got.Warnings[0], "more than 2 files") {
		t.Errorf("after two files: %+v", got)
	}
}

func TestGuideAndResources(t *testing.T) {
	c := connect(t)
	guide := c.ok("guide", `{}`)
	for _, topic := range []string{"shading", "rect", "pxo rect", "layer add", "layer", "undo"} {
		if text := c.ok("guide", `{"topic": "`+topic+`"}`); !strings.HasPrefix(text, "# ") || text == guide {
			t.Errorf("topic %s gives %.60q", topic, text)
		}
	}
	res, err := c.ses.ListResources(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, r := range res.Resources {
		read, err := c.ses.ReadResource(t.Context(), &sdk.ReadResourceParams{URI: r.URI})
		if err != nil {
			t.Fatal(err)
		}
		got[r.URI] = read.Contents[0].Text
		if r.MIMEType == "application/json" && !json.Valid([]byte(got[r.URI])) {
			t.Errorf("%s is not JSON", r.URI)
		}
	}
	if len(got) != 3 || got["pixopher://guide"] != guide || !strings.Contains(got["pixopher://schema"], `"layer add"`) ||
		!strings.HasPrefix(got["pixopher://palettes"], `{"palettes":[{"name":"default",`) || !strings.Contains(got["pixopher://palettes"], `"license":"CC0-1.0"`) {
		t.Errorf("resources are %d: %.80q", len(got), got)
	}
}

// TestRoot checks that no tool opens or writes a file outside the root,
// however the path is spelled.
func TestRoot(t *testing.T) {
	c := connect(t)
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(filepath.Dir(root), "outside")
	if err := os.Mkdir(out, 0o755); err != nil {
		t.Fatal(err)
	}
	quote := func(p string) string {
		b, _ := json.Marshal(p)
		return string(b)
	}
	c.ok("new", `{"file": "a.pxo", "size": "8x8"}`)
	c.ok("new", `{"file": `+quote(filepath.Join(root, "abs.pxo"))+`}`)
	c.ok("new", `{"file": "../root/up.pxo"}`)
	data, err := os.ReadFile("a.pxo")
	if err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(out, "secret.pxo")
	if err := os.WriteFile(secret, data, 0o644); err != nil {
		t.Fatal(err)
	}

	files := []string{"../outside/secret.pxo", "x/../../outside/secret.pxo", secret}
	if runtime.GOOS != "windows" { // links need a privilege there
		for link, to := range map[string]string{
			"dir": out, "file.pxo": secret, "dangling": filepath.Join(out, "later"), "away.png": filepath.Join(out, "away.png"),
			"log.pxo.log": filepath.Join(out, "log"), "lock.pxo.lock": filepath.Join(out, "lock"), "sub": "real",
		} {
			if err := os.Symlink(to, link); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Mkdir("real", 0o755); err != nil {
			t.Fatal(err)
		}
		c.ok("new", `{"file": "sub/in.pxo"}`)
		files = append(files, "dir/secret.pxo", "file.pxo", "dir/../dir/secret.pxo", "dangling/x.pxo", "log.pxo", "lock.pxo")
		c.fails("export", `{"file": "a.pxo", "out": "dir/a.png"}`, "outside_root")
		c.fails("export", `{"file": "a.pxo", "out": "dir/new/deep/a.png"}`, "outside_root")
		c.fails("export", `{"file": "a.pxo", "out": "away.png"}`, "outside_root")
		c.fails("look", `{"file": "a.pxo", "out": "dir/a.png"}`, "outside_root")
	}
	for _, f := range files {
		q := quote(f)
		c.fails("new", `{"file": `+q+`, "force": true}`, "outside_root")
		c.fails("run", `{"file": `+q+`, "script": "px 1,1 ink"}`, "outside_root")
		c.fails("look", `{"file": `+q+`}`, "outside_root")
		c.fails("show", `{"file": `+q+`}`, "outside_root")
		c.fails("lint", `{"file": `+q+`}`, "outside_root")
		c.fails("info", `{"file": `+q+`}`, "outside_root")
		c.fails("read", `{"file": `+q+`, "command": "stats"}`, "outside_root")
		c.fails("history", `{"file": `+q+`, "action": "undo"}`, "outside_root")
		c.fails("export", `{"file": `+q+`, "out": "a.png"}`, "outside_root")
	}
	// A palette file is read for a new document and for a line of a script.
	for _, dir := range []string{out, "."} {
		if err := os.WriteFile(filepath.Join(dir, "p.hex"), []byte("ff0000\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c.ok("new", `{"file": "pal.pxo", "palette": "p.hex"}`)
	c.ok("run", `{"file": "a.pxo", "script": "palette load p.hex\npx 1,1 red"}`)
	c.fails("new", `{"file": "no.pxo", "palette": "../outside/p.hex"}`, "outside_root")
	// So is an image.
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{out, "."} {
		if err := os.WriteFile(filepath.Join(dir, "p.png"), pic.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c.ok("import", `{"image": "p.png", "file": "pic.pxo", "palette": "p.hex"}`)
	c.fails("import", `{"image": "../outside/p.png", "file": "no.pxo"}`, "outside_root")
	c.fails("import", `{"image": "p.png", "file": "no.pxo", "palette": "../outside/p.hex"}`, "outside_root")
	c.fails("import", `{"image": "p.png", "file": "../outside/no.pxo"}`, "outside_root")
	if text, _, _ := c.call("run", `{"file": "a.pxo", "script": "layer import ../outside/p.png x"}`); !strings.Contains(text, `"cause":"outside_root"`) {
		t.Errorf("an image outside the root in a script: %s", text)
	}
	// So is another document.
	c.ok("new", `{"file": "lib.pxo", "size": "8x8"}`)
	c.ok("run", `{"file": "lib.pxo", "script": "part add dot r"}`)
	lib, err := os.ReadFile("lib.pxo")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "lib.pxo"), lib, 0o644); err != nil {
		t.Fatal(err)
	}
	c.ok("run", `{"file": "a.pxo", "script": "part import lib.pxo:dot\nstamp lib.pxo:dot 1,1\npart sync lib.pxo\npalette sync lib.pxo"}`)
	for _, line := range []string{"stamp ../outside/lib.pxo:dot 1,1", "part import ../outside/lib.pxo:dot", "part sync ../outside/lib.pxo", "palette sync ../outside/lib.pxo"} {
		if text, _, _ := c.call("run", `{"file": "a.pxo", "script": "`+line+`"}`); !strings.Contains(text, `"cause":"outside_root"`) {
			t.Errorf("%s: %s", line, text)
		}
	}
	if err := os.Remove(filepath.Join(out, "lib.pxo")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(out, "p.png")); err != nil {
		t.Fatal(err)
	}
	c.fails("run", `{"file": "a.pxo", "script": "palette load ../outside/p.hex"}`, "script_error")
	if text, _, _ := c.call("run", `{"file": "a.pxo", "script": "palette load ../outside/p.hex"}`); !strings.Contains(text, `"cause":"outside_root"`) {
		t.Errorf("a palette outside the root in a script: %s", text)
	}
	if text := c.ok("run", `{"file": "a.pxo", "continue_on_error": true, "script": "palette load ../outside/p.hex\npx 2,2 red"}`); !strings.Contains(text, "outside the server's root") {
		t.Errorf("a skipped palette outside the root: %s", text)
	}
	if err := os.Remove(filepath.Join(out, "p.hex")); err != nil {
		t.Fatal(err)
	}
	c.fails("read", `{"file": "a.pxo", "command": "diff ../outside/secret.pxo"}`, "outside_root")
	// The name of a checkpoint is no path.
	c.ok("history", `{"file": "a.pxo", "action": "checkpoint", "name": "../before"}`)
	c.ok("read", `{"file": "a.pxo", "command": "diff ../before"}`)
	c.fails("look", `{"file": "a.pxo", "out": "../outside/a.png"}`, "outside_root")
	c.fails("look", `{"file": "a.pxo", "on": "../outside/a.png"}`, "outside_root")
	c.ok("export", `{"file": "a.pxo", "out": "ground.png"}`)
	c.ok("look", `{"file": "a.pxo", "on": "ground.png", "at": "0,0"}`)
	c.fails("export", `{"file": "a.pxo", "out": "../outside/a.png"}`, "outside_root")
	c.fails("export", `{"file": "a.pxo", "out": "../outside/a.gif", "timelapse": true}`, "outside_root")
	c.fails("export", `{"file": "a.pxo", "out": "s.png", "sheet": "row", "atlas": "../outside/s.json"}`, "outside_root")
	if _, err := os.Stat("s.png"); err == nil {
		t.Error("the sheet was written although its atlas was refused")
	}

	// {layer} can't lead out: a document with such a name doesn't load.
	evil := strings.Replace(string(data), `name = "main"`, `name = "../../outside/evil"`, 1)
	if evil == string(data) {
		t.Fatal("the layer's name was not replaced")
	}
	if err := os.WriteFile("evil.pxo", []byte(evil), 0o644); err != nil {
		t.Fatal(err)
	}
	c.fails("export", `{"file": "evil.pxo", "out": "x/{layer}.png", "each_layer": true}`, "parse_error")

	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if !slices.Equal(names, []string{"secret.pxo"}) {
		t.Errorf("outside the root there is now %v", names)
	}
	if got, _ := os.ReadFile(secret); !bytes.Equal(got, data) {
		t.Error("the document outside the root changed")
	}
}

func TestOpenRoot(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("file", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"missing", "file"} {
		if _, err := openRoot(dir); err == nil {
			t.Errorf("openRoot(%s) works", dir)
		}
	}
}

// TestLinksNextToALinkedDocument: the log and lock of a document that is a
// link are next to the file it leads to, and are checked there.
func TestLinksNextToALinkedDocument(t *testing.T) {
	c := connect(t)
	outside := filepath.Join(t.TempDir(), "outside")
	c.ok("new", `{"file": "sub/real.pxo", "size": "4x4"}`)
	c.ok("new", `{"file": "tiles.pxo", "size": "4x4"}`)
	for link, to := range map[string]string{
		"link.pxo": filepath.Join("sub", "real.pxo"), "sub/real.pxo.log": outside, "sheet.pxo.lock": outside,
	} {
		if err := os.Symlink(to, link); err != nil {
			t.Skip("no symbolic links here:", err)
		}
	}
	c.fails("run", `{"file": "link.pxo", "script": "px 1,1 ink"}`, "outside_root")
	c.fails("autotile", `{"file": "tiles.pxo", "layer": "main", "out": "sheet.pxo"}`, "outside_root")
	if text, _, _ := c.call("run", `{"file": "link.pxo", "script": "px 1,1 ink"}`); !strings.Contains(text, `"message":"sub/real.pxo.log `) {
		t.Errorf("the message doesn't name the log relative to the root: %s", text)
	}
	if _, err := os.Lstat(outside); err == nil {
		t.Error("a file was made outside the root")
	}
	if err := os.Remove("sub/real.pxo.log"); err != nil {
		t.Fatal(err)
	}
	c.ok("run", `{"file": "link.pxo", "script": "px 1,1 ink"}`)
}

// TestLintOfAnEmptyLayer must answer, because a crash ends the server.
func TestLintOfAnEmptyLayer(t *testing.T) {
	c := connect(t)
	c.ok("new", `{"file": "a.pxo", "size": "8x8"}`)
	c.ok("lint", `{"file": "a.pxo", "layer": "main"}`)
}
