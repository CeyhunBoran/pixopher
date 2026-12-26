package cli

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

var shotName = regexp.MustCompile(`^(\w+)\.rev(\d+)\.png$`)

var undoCount = regexp.MustCompile(`only (\d+) transactions?`)

// TestFilesOfEveryRelease opens documents that each release drew and saved
// itself (testdata/releases/make.sh). This build must rewrite them byte for
// byte, show the pictures the release showed, also of earlier revs, and undo
// everything back to the empty canvas. This is what docs/stability.md promises
// about files, so a failure here is a bug, and the files stay as they are.
func TestFilesOfEveryRelease(t *testing.T) {
	root, err := filepath.Abs("../../testdata/releases")
	if err != nil {
		t.Fatal(err)
	}
	shots, err := filepath.Glob(filepath.Join(root, "v*", "*.rev*.png"))
	if err != nil {
		t.Fatal(err)
	}
	docs := map[string][]string{} // document: its pictures
	for _, p := range shots {
		m := shotName.FindStringSubmatch(filepath.Base(p))
		file := filepath.Join(filepath.Dir(p), m[1]+".pxo")
		docs[file] = append(docs[file], p)
	}
	if len(docs) < 21 {
		t.Fatalf("%d documents in %s, want three for each of seven releases", len(docs), root)
	}
	for file, pictures := range docs {
		t.Run(filepath.Base(filepath.Dir(file))+"/"+filepath.Base(file), func(t *testing.T) {
			t.Parallel() // so no t.Chdir: every command names its files
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			d, err := pxofile.Parse(data)
			if err != nil {
				t.Fatal(err)
			}
			if got, err := pxofile.Serialize(d); err != nil || !bytes.Equal(got, data) {
				t.Errorf("rewriting it changes it (%v)", err)
			}
			log, err := os.ReadFile(file + ".log")
			if err != nil {
				t.Fatal(err)
			}
			// open copies the document and returns a way to run commands on it.
			open := func(t *testing.T) (dir string, do func(args ...string) (string, bool)) {
				dir = t.TempDir()
				path := filepath.Join(dir, "a.pxo")
				for name, b := range map[string][]byte{path: data, path + ".log": log} {
					if err := os.WriteFile(name, b, 0o644); err != nil {
						t.Fatal(err)
					}
				}
				s := &session{t: t, env: map[string]string{}, ops: ops.Default}
				return dir, func(args ...string) (string, bool) {
					s.out.Reset()
					code := s.run(strings.Join(args, " "), append(args, "-f", path)...)
					return s.out.String(), code == 0
				}
			}
			for _, picture := range pictures {
				rev := shotName.FindStringSubmatch(filepath.Base(picture))[2]
				t.Run("rev "+rev, func(t *testing.T) {
					dir, do := open(t)
					if rev != strconv.Itoa(d.Rev) {
						if out, ok := do("restore", rev); !ok {
							t.Fatal(out)
						}
					}
					got := filepath.Join(dir, "a.png")
					if out, ok := do("export", got, "--frame", "0"); !ok {
						t.Fatal(out)
					}
					samePicture(t, got, picture)
				})
			}
			t.Run("undo all", func(t *testing.T) {
				_, do := open(t)
				out, _ := do("undo", "9999", "--any") // refused, and says how many there are
				m := undoCount.FindStringSubmatch(out)
				if m == nil {
					t.Fatal(out)
				}
				if out, ok := do("undo", m[1], "--any"); !ok {
					t.Fatal(out)
				}
				if out, ok := do("stats", "--composite"); !ok || !strings.Contains(out, "filled   0 of") {
					t.Errorf("not empty after %s undos:\n%s", m[1], out)
				}
			})
		})
	}
}

// samePicture compares two PNG files by their pixels.
func samePicture(t *testing.T, got, want string) {
	t.Helper()
	read := func(path string) (image.Rectangle, []uint32) {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		img, err := png.Decode(f)
		if err != nil {
			t.Fatal(err)
		}
		var px []uint32
		for y := range img.Bounds().Dy() {
			for x := range img.Bounds().Dx() {
				r, g, b, a := img.At(x, y).RGBA()
				px = append(px, r, g, b, a)
			}
		}
		return img.Bounds(), px
	}
	gb, g := read(got)
	wb, w := read(want)
	if gb != wb || !slices.Equal(g, w) {
		t.Errorf("the picture differs from %s (%v, want %v)", filepath.Base(want), gb, wb)
	}
}
