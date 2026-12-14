package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
	"github.com/CeyhunBoran/pixopher/internal/server"
	"github.com/CeyhunBoran/pixopher/palettes"
)

// Budget is the most a single command may take on a 64x64 document
// (docs/architecture.md, M1 in docs/roadmap.md).
const Budget = 15 * time.Millisecond

// Budget1024 fails a small edit on a 1024x1024 document. The budget is about
// 100 ms on a current laptop (D79); the rest is room for slower CI runners
// (D135).
const Budget1024 = 200 * time.Millisecond

// budgetHistory is how many transactions the budget document's log holds
// before timing starts, so undo reads an honest log. A large document gets
// fewer, so that building it stays quick.
const (
	budgetHistory     = 300
	budgetHistory1024 = 20
)

// budgetCommands are the commands of the M1 done-when flow and the M2
// shapes, as timed by TestBudget64. Drawing alternates between two colors so every run changes
// pixels; undo and redo take back and bring back the last fill.
var budgetCommands = []struct {
	name string
	args func(i int) string
}{
	{"px", func(i int) string { return "px 5,5 " + budgetColor(i) + " 40,9 " + budgetColor(i+1) }},
	{"line", func(i int) string { return "line 0,0 63,40 " + budgetColor(i) + " --width 2" }},
	{"rect", func(i int) string { return "rect 4,4 30,30 " + budgetColor(i) }},
	{"fill", func(i int) string { return "fill 0,63 " + budgetColor(i) + " --contiguous=false" }},
	// M2 shapes, each at about the canvas size.
	{"ellipse", func(i int) string { return "ellipse 32,32 30,20 " + budgetColor(i) }},
	{"poly", func(i int) string { return "poly 0,0 64,10 50,64 3.5,40.5 30,30 " + budgetColor(i) }},
	{"polyline", func(i int) string { return "polyline 0,0 63,10 50,63 3,40 30,30 " + budgetColor(i) + " --closed" }},
	{"gradient", func(i int) string {
		return "gradient 0,0 64,64 " + [...]string{"warm", "blue"}[i%2] + " --dither bayer4"
	}},
	{"dither", func(i int) string { return "dither 0,0 64,64 ink " + budgetColor(i+1) + " --level 0.25" }},
	{"undo", func(int) string { return "undo" }},
	{"redo", func(int) string { return "redo" }},
	{"show", func(int) string { return "show --grid --rulers --legend" }},
	{"stats", func(int) string { return "stats" }},
	{"export", func(int) string { return "export budget.png --scale 8" }},
}

func budgetColor(i int) string { return [...]string{"ink", "red"}[i%2] }

// budgetCommands1024 are what the 1024x1024 benchmark gates on: edits of a
// few pixels, whose time is the load, the save and the log (D135), and their
// undo. wholeCanvas1024 are timed too, but their time follows the number of
// pixels they change, and they are over the budget.
var (
	budgetCommands1024 = []string{"px", "line", "rect", "undo", "redo"}
	wholeCanvas1024    = []struct{ name, line string }{
		{"clear", "clear"}, {"undo", "undo"}, {"fill", "fill 0,0 red --contiguous=false"},
	}
)

// budgetDoc writes a size x size document with the default palette and every
// pixel set, in a pattern that defeats run-length encoding, plus history
// transactions of history. It returns its path.
func budgetDoc(tb testing.TB, size, history int) string {
	tb.Helper()
	d, err := doc.New(size, size)
	if err != nil {
		tb.Fatal(err)
	}
	pal, _ := palettes.Load(palettes.Default)
	d.Palette, d.Ramps = pal.Palette, pal.Ramps
	n := d.Palette.Len() - 1
	for y := range size {
		for x := range size {
			d.SetPixel(0, 0, x, y, doc.Index(1+(x*7+y*13+x*y)%n))
		}
	}
	if err := d.Validate(); err != nil {
		tb.Fatal(err)
	}
	data, err := pxofile.Serialize(d)
	if err != nil {
		tb.Fatal(err)
	}
	path := filepath.Join(tb.TempDir(), "budget.pxo")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		tb.Fatal(err)
	}
	for i := range history {
		budgetRun(tb, path, fmt.Sprintf("px %d,%d %s", i%64, i/64, budgetColor(i)))
	}
	return path
}

// budgetRun runs one command in-process on path, as the binary would: the
// command tree is built, the file is locked, loaded, changed, written and
// logged, after the look for a server. Only process start is left out.
func budgetRun(tb testing.TB, path, line string) {
	tb.Helper()
	budgetRunOn(tb, nil, path, line) // nil: the backend pxo itself uses
}

func budgetRunOn(tb testing.TB, backend engine.Backend, path, line string) {
	tb.Helper()
	cfg := config{
		ops: ops.Default, backend: backend,
		getenv: func(string) string { return "" },
		now:    time.Now,
	}
	args := append(strings.Fields(line), "-f", path)
	if code := execute(BuildInfo{}, cfg, args, io.Discard, io.Discard); code != 0 {
		tb.Fatalf("pxo %s: exit %d", line, code)
	}
}

// TestBudget64 checks that each command of the M1 flow and each M2 shape
// takes under Budget on a 64x64 document (D61). Timing depends on the machine, so it runs only
// with PIXOPHER_BUDGET=1 and without the race detector; CI runs it in a
// step of its own on Linux.
func TestBudget64(t *testing.T) {
	if os.Getenv("PIXOPHER_BUDGET") != "1" || raceEnabled {
		t.Skip("set PIXOPHER_BUDGET=1 and run without -race")
	}
	path := budgetDoc(t, 64, budgetHistory)
	t.Chdir(filepath.Dir(path))
	const runs = 21
	times := make([][]time.Duration, len(budgetCommands))
	for i := range runs {
		for j, c := range budgetCommands {
			start := time.Now()
			budgetRun(t, path, c.args(i))
			times[j] = append(times[j], time.Since(start))
		}
	}
	for j, c := range budgetCommands {
		slices.Sort(times[j])
		med := times[j][runs/2]
		t.Logf("%-7s median %v  max %v", c.name, med.Round(10*time.Microsecond), times[j][runs-1].Round(10*time.Microsecond))
		if med > Budget {
			t.Errorf("%s: median %v is over the %v budget", c.name, med, Budget)
		}
	}
}

// BenchmarkCommand64 times each command of the M1 flow on a 64x64
// document: go test -bench Command64 -run '^$' ./internal/cli
func BenchmarkCommand64(b *testing.B) {
	path := budgetDoc(b, 64, budgetHistory)
	b.Chdir(filepath.Dir(path))
	for _, c := range budgetCommands {
		name := c.name
		switch name {
		case "redo":
			continue // timed with undo
		case "undo":
			name = "undo-redo" // alternating, so each has something to do
		}
		b.Run(name, func(b *testing.B) {
			i := 0
			for b.Loop() {
				line := c.args(i)
				if c.name == "undo" && i%2 == 1 {
					line = "redo"
				}
				budgetRun(b, path, line)
				i++
			}
		})
	}
}

func budgetLine(name string, i int) string {
	for _, c := range budgetCommands {
		if c.name == name {
			return c.args(i)
		}
	}
	panic("no budget command " + name)
}

// TestBudget1024 checks D79: a small edit of a full 1024x1024 document in
// direct mode, gated like TestBudget64.
func TestBudget1024(t *testing.T) {
	if os.Getenv("PIXOPHER_BUDGET") != "1" || raceEnabled {
		t.Skip("set PIXOPHER_BUDGET=1 and run without -race")
	}
	path := budgetDoc(t, 1024, budgetHistory1024)
	t.Chdir(filepath.Dir(path))
	const runs = 11
	times := make([][]time.Duration, len(budgetCommands1024))
	for i := range runs {
		for j, name := range budgetCommands1024 {
			line := budgetLine(name, i)
			start := time.Now()
			budgetRun(t, path, line)
			times[j] = append(times[j], time.Since(start))
		}
	}
	for j, name := range budgetCommands1024 {
		slices.Sort(times[j])
		med := times[j][runs/2]
		t.Logf("%-5s median %v  max %v", name, med.Round(time.Millisecond), times[j][runs-1].Round(time.Millisecond))
		if med > Budget1024 {
			t.Errorf("%s: median %v is over the %v budget", name, med, Budget1024)
		}
	}
	for _, c := range wholeCanvas1024 {
		start := time.Now()
		budgetRun(t, path, c.line)
		t.Logf("%-5s whole canvas, not gated: %v", c.name, time.Since(start).Round(time.Millisecond))
	}
}

// BenchmarkCommand1024 compares a small edit of a full 1024x1024 document in
// direct mode with one forwarded to a server: go test -bench Command1024
// -run '^$' ./internal/cli. The server parses for the next command after it
// answers, so its case pauses between commands, as an agent does.
func BenchmarkCommand1024(b *testing.B) {
	path := budgetDoc(b, 1024, budgetHistory1024)
	b.Chdir(filepath.Dir(path))
	b.Run("direct", func(b *testing.B) {
		for i := 0; b.Loop(); i++ {
			budgetRun(b, path, budgetLine("px", i))
		}
	})
	b.Run("served", func(b *testing.B) {
		rt, err := os.MkdirTemp("", "px")
		if err != nil {
			b.Fatal(err)
		}
		defer func() { _ = os.RemoveAll(rt) }()
		getenv := func(k string) string { return map[string]string{"XDG_RUNTIME_DIR": rt}[k] }
		s, err := server.Listen(server.Config{Files: []string{path}, Getenv: getenv, Registry: ops.Default})
		if err != nil {
			b.Fatal(err)
		}
		defer func() { _ = s.Close() }()
		client := &server.Client{Getenv: getenv}
		for i := 0; b.Loop(); i++ {
			b.StopTimer()
			time.Sleep(200 * time.Millisecond)
			b.StartTimer()
			budgetRunOn(b, client, path, budgetLine("px", i))
		}
	})
}
