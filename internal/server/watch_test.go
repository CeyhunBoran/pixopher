package server

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/CeyhunBoran/pixopher/internal/engine"
)

// copyOf writes the fixture's document to path as well.
func (f *fixture) copyOf(path string) string {
	f.t.Helper()
	if err := os.WriteFile(path, []byte(f.read()), 0o644); err != nil {
		f.t.Fatal(err)
	}
	return path
}

// edit changes the rev of the document at path, as an editor would.
func edit(t *testing.T, path, from, to string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(data), "rev = "+from, "rev = "+to, 1)
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestDocumentsShareAWatcher: a user can have few file watchers, so a server
// takes one for all of its documents, and still tells their edits apart.
func TestDocumentsShareAWatcher(t *testing.T) {
	watchers := func() (n int) {
		fds, _ := filepath.Glob("/proc/self/fd/*")
		for _, fd := range fds {
			if to, _ := os.Readlink(fd); strings.Contains(to, "inotify") {
				n++
			}
		}
		return n
	}
	f := newFixture(t)
	cfg := f.config()
	other := t.TempDir()
	cfg.Files = append(cfg.Files, f.copyOf(filepath.Join(filepath.Dir(f.path), "b.pxo")),
		f.copyOf(filepath.Join(other, "c.pxo")), f.copyOf(filepath.Join(other, "d.pxo")))
	before := watchers()
	s := f.serve(cfg)
	if got := watchers() - before; runtime.GOOS == "linux" && got != 1 {
		t.Errorf("%d watchers for %d documents", got, len(cfg.Files))
	}
	v := view(t, s, "")
	for range cfg.Files {
		v.next()
	}
	for _, path := range cfg.Files {
		edit(t, path, "0", "7")
		g := *f
		g.path = path
		v.expect(g.reload("7"))
	}
}

// TestPacedRunHidesNoOtherEdit: a paced run holds its document while it waits,
// and an edit of that document must not keep the news of another one back.
func TestPacedRunHidesNoOtherEdit(t *testing.T) {
	f := newFixture(t)
	cfg := f.config()
	other := f.copyOf(filepath.Join(filepath.Dir(f.path), "b.pxo"))
	cfg.Files = append(cfg.Files, other)
	s := f.serve(cfg)
	v := view(t, s, "")
	v.next()
	v.next()
	done := make(chan error, 1)
	go func() {
		_, err := f.run(f.client(), "px 1,1 ink\npx 2,1 ink\n", engine.Options{Pace: 700 * time.Millisecond})
		done <- err
	}()
	v.next() // the first stroke: the run is waiting now
	edit(t, f.path, "0", "5")
	time.Sleep(50 * time.Millisecond) // the server has heard of it, and waits for the run
	start := time.Now()
	edit(t, other, "0", "7")
	g := *f
	g.path = other
	v.expect(g.reload("7"))
	if took := time.Since(start); took > time.Second {
		t.Errorf("the edit of the other document showed after %s", took)
	}
	if err := <-done; err == nil {
		t.Error("the run overwrote the edit")
	}
}

// TestOneDirectoryByTwoNames: the system names a directory one way in its
// events, whichever of its names it is watched by.
func TestOneDirectoryByTwoNames(t *testing.T) {
	for _, linkFirst := range []bool{false, true} {
		f := newFixture(t)
		dir := filepath.Dir(f.path)
		link := filepath.Join(t.TempDir(), "link")
		if err := os.Symlink(dir, link); err != nil {
			t.Skip("no symbolic links here:", err)
		}
		f.copyOf(filepath.Join(dir, "b.pxo"))
		cfg := f.config()
		cfg.Files = []string{f.path, filepath.Join(link, "b.pxo")}
		if linkFirst {
			cfg.Files[0], cfg.Files[1] = cfg.Files[1], cfg.Files[0]
		}
		s := f.serve(cfg)
		v := view(t, s, "")
		v.next()
		v.next()
		for _, path := range cfg.Files {
			edit(t, path, "0", "7")
			g := *f
			g.path = path
			v.expect(g.reload("7"))
		}
	}
}
