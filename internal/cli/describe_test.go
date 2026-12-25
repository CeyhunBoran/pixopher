package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/guide"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/script"
)

// builtins is the state of the real commands.
func builtins() *state {
	cfg := testConfig(nil)
	cfg.ops = ops.Default
	return &state{cfg: cfg}
}

// TestSchema is the golden test of the whole schema. A changed default,
// type or flag shows up here: all of them are public API.
func TestSchema(t *testing.T) {
	c := builtins().catalog()
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(c.Schema(c.Entries)); err != nil {
		t.Fatal(err)
	}
	golden.Check(t, filepath.Join("testdata", "schema.golden"), b.Bytes())
}

// TestCatalogIsComplete checks that every command outside the registry is
// either in the catalogue or named here as having no spec.
func TestCatalogIsComplete(t *testing.T) {
	bare := []string{"completion bash", "completion fish", "completion powershell", "completion zsh", "docs", "guide", "mcp", "schema", "serve", "use", "version", "watch"}
	c := builtins().catalog()
	for _, name := range nonOpCommands {
		if _, ok := c.Lookup(name); ok == slices.Contains(bare, name) {
			t.Errorf("%s: in the catalogue is %v; list it in catalog or in this test", name, ok)
		}
	}
}

// TestDescribe runs schema, guide, docs and help where there is no
// document, and where there are too many to pick one.
func TestDescribe(t *testing.T) {
	testdata, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}
	s.sh("schema rect --json")
	s.sh("schema get layer hide --json")
	s.sh("schema crop")
	writeDoc(t, "a.pxo")
	writeDoc(t, "b.pxo")
	s.run(`schema "tag list" --json`, "schema", "tag list", "--json")
	s.sh("schema rectt --json")
	s.sh("schema layer ad")
	s.sh("schema rect zzz")
	s.sh("help rect")
	s.sh("help layer add")
	s.sh("help tag")
	s.sh("help undo")
	s.sh("help replay")
	s.sh("help nosuch")
	s.sh("help rectt")
	s.sh("guide fonts")
	s.sh("guide fonts --json")
	s.sh("guide shading --install .")
	s.sh("guide shading extra")
	s.sh("guide --install missing")
	s.sh("guide --install .")
	s.sh("guide --install . --json")
	s.sh("docs")
	s.sh("docs --markdown ref")
	s.sh("docs --markdown ref --json")
	if err := os.WriteFile("ref/rect.md", []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.sh("docs --markdown ref --json")
	if got, _ := os.ReadFile("ref/rect.md"); string(got) != "mine\n" {
		t.Error("docs replaced a file it did not write")
	}
	// Only these paths have a separator; the rest keeps its backslashes,
	// which escape quotes in the JSON.
	got := strings.NewReplacer(`ref\\rect.md`, "ref/rect.md", `missing\pixopher.md`, "missing/pixopher.md").Replace(s.out.String())
	golden.Check(t, filepath.Join(testdata, "describe.golden"), []byte(got))
}

// TestHelpOfPlainCommands checks that help still covers the commands
// without a reference page.
func TestHelpOfPlainCommands(t *testing.T) {
	for _, args := range [][]string{{"help"}, {"help", "watch"}, {"help", "help"}, {"help", "completion", "bash"}} {
		code, out, errOut := run(t, BuildInfo{}, args...)
		if code != 0 || errOut != "" || !strings.Contains(out, "Usage:") {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
	}
}

// TestReference compares docs/reference with what `pxo docs --markdown`
// writes: the same files with the same bytes, and no others.
func TestReference(t *testing.T) {
	dir := filepath.Join("..", "..", "docs", "reference")
	want := map[string]bool{}
	for _, f := range builtins().catalog().Reference() {
		if want[f.Name] {
			t.Errorf("two pages are called %s", f.Name)
		}
		want[f.Name] = true
		for _, bad := range []string{"{{", "{%"} {
			if strings.Contains(f.Text, bad) {
				t.Errorf("%s holds %q, which the published site would read as a template", f.Name, bad)
			}
		}
		golden.Check(t, filepath.Join(dir, f.Name), []byte(f.Text))
	}
	have, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range have {
		if want[e.Name()] {
			continue
		}
		if *golden.Update {
			if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
				t.Fatal(err)
			}
			continue
		}
		t.Errorf("docs/reference/%s belongs to no command (run go test -update to remove it)", e.Name())
	}
}

// maxGuide keeps the guide near 4k tokens, cheap enough to read in full.
const maxGuide = 16 << 10

func TestGuideIsShort(t *testing.T) {
	c := builtins().catalog()
	if n := len(c.Guide()); n > maxGuide {
		t.Errorf("the guide is %d bytes, over %d", n, maxGuide)
	}
	for _, name := range guide.Topics() {
		if text, _ := guide.Topic(name); len(text) > maxGuide/2 {
			t.Errorf("topic %s is %d bytes, over %d", name, len(text), maxGuide/2)
		}
	}
}

// TestGuideCommandsRun runs every sh block of the guide and its topics, so
// the hand-written notes can't show a command that fails.
func TestGuideCommandsRun(t *testing.T) {
	texts := map[string]string{"guide": builtins().catalog().Guide()}
	for _, name := range guide.Topics() {
		texts[name], _ = guide.Topic(name)
	}
	for name, text := range texts {
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			// The pictures that the notes import.
			for name, from := range map[string]string{"photo.jpg": "ball.jpg", "knight@4x.png": "gem4x.png", "sketch.png": "ball.png"} {
				if err := os.WriteFile(name, readFile(t, filepath.Join(imagesDir, from)), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			// Each text makes one document, so its later blocks find it.
			s := &session{t: t, env: map[string]string{}, ops: ops.Default}
			ran := 0
			for _, block := range strings.Split(text, "```sh\n")[1:] {
				block, _, _ = strings.Cut(block, "```")
				ran += runBlock(t, s, block)
			}
			if ran == 0 {
				t.Error("no commands to run")
			}
		})
	}
}

// runBlock runs a block of `pxo` lines, with heredocs, and returns how many
// there were.
func runBlock(t *testing.T, s *session, block string) int {
	t.Helper()
	lines, ran := strings.Split(strings.TrimSpace(block), "\n"), 0
	for i := 0; i < len(lines); i++ {
		line, doc := strings.CutSuffix(lines[i], " <<'EOF'")
		if doc {
			n := slices.Index(lines[i:], "EOF")
			if n < 0 {
				t.Fatalf("%q has no EOF", lines[i])
			}
			s.in = strings.Join(lines[i+1:i+n], "\n") + "\n"
			i += n
		}
		args, err := script.Tokens(line)
		if err != nil || len(args) < 2 || args[0] != "pxo" {
			t.Fatalf("%q is not a pxo command (%v)", line, err)
		}
		before := s.out.Len()
		if code := s.run(strings.TrimPrefix(line, "pxo "), args[1:]...); code != 0 {
			t.Errorf("exit %d:\n%s", code, s.out.String()[before:])
		}
		ran++
	}
	return ran
}
