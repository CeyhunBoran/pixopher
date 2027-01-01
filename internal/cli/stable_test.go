package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/fx"
	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/guide"
	"github.com/CeyhunBoran/pixopher/internal/lint"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/server"
	"github.com/CeyhunBoran/pixopher/palettes"
)

// TestStableCommands holds the command line to docs/stability.md: no command,
// argument, flag, default, listed value or error code goes away or changes.
//
// Two changes look like a break here and aren't: an argument that is no longer
// required, and a default written down for a flag that had none. Edit the
// baseline by hand for those.
func TestStableCommands(t *testing.T) {
	c := builtins().catalog()
	facts := schemaFacts(t, c)
	var visit func(cmd *cobra.Command)
	visit = func(cmd *cobra.Command) {
		for _, sub := range cmd.Commands() {
			visit(sub)
		}
		name := strings.TrimPrefix(cmd.CommandPath(), "pixopher")
		name = strings.TrimSpace(name)
		if name == "" || cmd.HasSubCommands() && !cmd.Runnable() {
			return
		}
		facts = append(facts, "command "+name)
		if _, ok := c.Lookup(name); ok {
			return // its arguments are in the schema
		}
		facts = append(facts, "command "+name+": usage "+cmd.Use)
		cmd.LocalFlags().VisitAll(func(f *pflag.Flag) {
			if f.Name == "help" {
				return
			}
			facts = append(facts, fmt.Sprintf("command %s --%s short=%q type=%s default=%q", name, f.Name, f.Shorthand, f.Value.Type(), f.DefValue))
		})
	}
	visit(newRoot(BuildInfo{}, builtins()))
	for _, code := range errs.All() {
		facts = append(facts, fmt.Sprintf("error %s exit %d", code, errs.ExitCode(code)))
	}
	golden.Stable(t, filepath.Join("testdata", "stable", "commands.txt"), facts)
}

// TestStableLibrary holds the rest of what scripts and games refer to: the ids
// of lint rules, the colors and ramps of the built-in palettes, and which tile of an
// autotile sheet is where.
func TestStableLibrary(t *testing.T) {
	var facts []string
	for _, r := range lint.Rules() {
		facts = append(facts, "lint rule "+r.ID)
	}
	for _, name := range palettes.Names() {
		d, ok := palettes.Load(name)
		if !ok {
			t.Fatalf("no palette %s", name)
		}
		for _, e := range d.Palette.Entries {
			facts = append(facts, fmt.Sprintf("palette %s entry %s %s %v", name, e.Key, e.Name, e.Color))
		}
		for ramp, r := range d.Ramps {
			keys := []string{}
			for _, i := range r.Steps {
				keys = append(keys, d.Palette.Entries[i].Key)
			}
			facts = append(facts, fmt.Sprintf("palette %s ramp %s %s base %d", name, ramp, strings.Join(keys, " "), r.Base))
		}
	}
	for _, template := range fx.AutotileTemplates {
		// Five tiles of 2x2, side by side.
		_, tiles := fx.AutotileSheet(fx.Grid{W: 10, H: 2, Pix: make([]doc.Index, 20)}, template)
		if len(tiles) < 16 {
			t.Fatalf("%s has %d tiles", template, len(tiles))
		}
		for i, tile := range tiles {
			if len(tile.Neighbors) == 0 {
				tile.Neighbors = []string{"alone"}
			}
			facts = append(facts, fmt.Sprintf("tileset %s tile %d at column %d row %d: %s", template, i, tile.Rect.X/2, tile.Rect.Y/2, strings.Join(tile.Neighbors, " ")))
		}
	}
	golden.Stable(t, filepath.Join("testdata", "stable", "library.txt"), facts)
}

type schemaArg struct {
	Name, Type, Short, Default string
	Flag, Required, Repeat     bool
	Min                        int
	Enum, Words                []string
}

// facts describes the argument; where says what it belongs to.
func (a schemaArg) facts(where string) []string {
	out := []string{fmt.Sprintf("%s type=%s short=%q default=%q repeat=%v min=%d", where, a.Type, a.Short, a.Default, a.Repeat, a.Min)}
	for _, v := range append(a.Enum, a.Words...) {
		out = append(out, where+" takes "+v)
	}
	return out
}

func schemaFacts(t *testing.T, c *guide.Catalog) []string {
	t.Helper()
	data, err := json.Marshal(c.Schema(c.Entries))
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Types    map[string]string
		Common   map[string][]schemaArg
		Commands []struct {
			Name, Common string
			Script       bool
			Args         []schemaArg
		}
	}
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	var facts []string
	for name := range schema.Types {
		facts = append(facts, "value type "+name)
	}
	for set, args := range schema.Common {
		for _, a := range args {
			facts = append(facts, a.facts(fmt.Sprintf("common %s --%s", set, a.Name))...)
		}
	}
	for _, cmd := range schema.Commands {
		name := "command " + cmd.Name
		facts = append(facts, name+": common flags of "+cmd.Common)
		if cmd.Script {
			facts = append(facts, name+": works in scripts")
		}
		var required []string
		pos := 0
		for _, a := range cmd.Args {
			where := name + " --" + a.Name
			if !a.Flag {
				pos++
				where = fmt.Sprintf("%s argument %d %s", name, pos, a.Name)
			}
			if a.Required {
				required = append(required, a.Name)
			}
			facts = append(facts, a.facts(where)...)
		}
		if len(required) == 0 {
			required = []string{"nothing"}
		}
		facts = append(facts, name+": requires "+strings.Join(required, " "))
	}
	return facts
}

// TestStableJSON holds the --json output to docs/stability.md: no key goes away
// or changes its type. The samples are the outputs in the transcripts of the
// other tests, so a key counts once any of them shows it, and a transcript line
// that is taken out can make one look gone. Results of commands that change a
// document share the name "change", and errors the name "error".
func TestStableJSON(t *testing.T) {
	// Objects whose keys are names from the document or ids of rules.
	maps := []string{".regions", ".anchors", ".legend", ".ramps", ".omitted", ".details.omitted", ".variants", ".variants.*.ramps", ".variants.*.set"}
	var facts []string
	add := func(name string, line []byte) {
		got, err := golden.Shape(name, line, maps...)
		if err != nil {
			t.Fatalf("%s: %v\n%s", name, err, line)
		}
		facts = append(facts, got...)
	}
	c := builtins().catalog()
	read := func(path string, transcript []byte) {
		name := ""
		for line := range bytes.Lines(transcript) {
			if rest, ok := bytes.CutPrefix(line, []byte("$ pxo ")); ok {
				name = transcriptCommand(c, strings.Fields(string(rest)))
				continue
			}
			if name == "" || !bytes.HasPrefix(line, []byte(`{"ok":`)) {
				continue
			}
			var e struct {
				Error struct {
					Code    string
					Details json.RawMessage
				}
			}
			if err := json.Unmarshal(line, &e); err != nil {
				t.Fatalf("%s: %v", path, err)
			}
			switch {
			case e.Error.Code != "":
				if len(e.Error.Details) > 0 {
					add("json error details of "+e.Error.Code, e.Error.Details)
				}
				got, err := golden.Shape("json error", line)
				if err != nil {
					t.Fatal(err)
				}
				for _, f := range got {
					if !strings.HasPrefix(f, "json error .error.details") {
						facts = append(facts, f)
					}
				}
			case changes(name):
				add("json change", line)
			default:
				add("json "+name, line)
			}
		}
	}
	err := filepath.WalkDir("testdata", func(path string, _ fs.DirEntry, err error) error {
		if err != nil || filepath.Ext(path) != ".golden" {
			return err
		}
		data, err := os.ReadFile(path)
		read(path, data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	baseline, err := filepath.Abs(filepath.Join("testdata", "stable", "json.txt"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{"PIXOPHER_JSON": "1"}, ops: ops.Default}
	for line := range strings.Lines(optionalKeys) {
		s.sh(strings.TrimSpace(line))
	}
	read("optionalKeys", []byte(s.out.String()))
	var out bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&out)
	st := &state{cfg: testConfig(map[string]string{"PIXOPHER_JSON": "1"})}
	if err := st.printServing(cmd, []server.Address{{File: "a.pxo", Network: "unix", Address: "a.sock"}}, "http://events", "http://viewer"); err != nil {
		t.Fatal(err)
	}
	add("json serve", out.Bytes())
	golden.Stable(t, baseline, facts)
}

// optionalKeys are commands whose output has the keys that the transcripts
// don't show.
const optionalKeys = `new a.pxo --size 24x24
rect 2,2 6,6 blue
region set head 2,2 4,4
region set jaw 2,6 4,2
anchor set hand 3,3
frame add --dup
anchor set hand 4,4 --frame 1
frame use 0
shade --light left --region-light %head=right
variant add night --ramp blue=#102030,#203040,#304050,#405060 --set ink=#000000
variant list
anchor list
region list
data set anchor:hand radius=24
data list
part save dot 2,2 2,2
anchor set foot 0,2 --part dot
anchor list
part import a.pxo:dot --name twin
part list
lint config set near_duplicate_delta_e 4
lint config set low_contrast_delta_e 9
lint config set jaggy_tolerance 2
lint config set frame_jitter_px 3
lint config disable banding
info
frame use 1
rect 0,0 24,24 blue
px 1,1 red 6,2 red 12,1 red 19,3 red 3,7 red 9,8 red 16,7 red 21,10 red 1,13 red 7,14 red 13,13 red 18,16 red 4,20 red
lint
lint --fail-on info
look --critique
checkpoint one -m named
undo
log
schema`

// transcriptCommand is the command that args start with, or "" for one that only a
// test has.
func transcriptCommand(c *guide.Catalog, args []string) string {
	for n := min(2, len(args)); n > 0; n-- {
		name := strings.Join(args[:n], " ")
		if _, ok := c.Lookup(name); ok {
			return name
		}
	}
	if len(args) > 0 {
		for _, name := range nonOpCommands {
			if name == args[0] {
				return name
			}
		}
	}
	return ""
}

// changes reports whether the command's result has the keys of a change.
func changes(name string) bool {
	switch name {
	case "undo", "redo", "run", "checkpoint", "restore":
		return true
	}
	op, ok := ops.Default.Lookup(name)
	return ok && op.Spec().Mutates
}
