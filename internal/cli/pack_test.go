package cli

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/golden"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// TestPackedTranscript packs documents, regions and parts, with data on all
// of them, and compares the sheets and atlases with golden files.
func TestPackedTranscript(t *testing.T) {
	testdata, err := filepath.Abs(filepath.Join("testdata", "packed"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}
	for _, l := range append(idleScript,
		"data set anchor:hand holds=sword",
		"new lamp.pxo --size 10x12",
		"rect 4,5 2,6 #566c86 -f lamp.pxo", "rect 3,2 4,3 #ffcd75 -f lamp.pxo", "px 2,3 #ffcd7580 7,3 #ffcd7580 -f lamp.pxo",
		"anchor set flame 4,3 -f lamp.pxo", "data set anchor:flame radius=24 flicker=true -f lamp.pxo", "data set doc solid=true -f lamp.pxo",
		"region set head 2,2 6,3 -f lamp.pxo", "region set post 4,5 2,6 -f lamp.pxo", "data set region:head z=2 -f lamp.pxo",
		"region set none_here 0,0 2,2 -f lamp.pxo",
		"part save top 2,1 6,5 -f lamp.pxo", "part save foot 4,9 2,2 -f lamp.pxo", "data set part:top kind=light -f lamp.pxo",
		"anchor set flame 2,2 --part top -f lamp.pxo", "anchor set ground 3,10 --part top -f lamp.pxo", "data set part:top/flame radius=24 -f lamp.pxo",
		"variant add night --tint #2a3f7a --darken 0.25 -f lamp.pxo", "variant add night --tint #2a3f7a --darken 0.25 -f idle.pxo",
	) {
		if !strings.HasPrefix(l, "new ") && !strings.HasSuffix(l, ".pxo") {
			l += " -f idle.pxo"
		}
		if code := s.sh(l); code != 0 {
			t.Fatalf("%s exited %d:\n%s", l, code, s.out.String())
		}
	}
	s.out.Reset()

	s.sh("export idle.pxo lamp.pxo --out out/all.png --sheet packed --atlas out/all.json --json")
	s.sh("export idle.pxo lamp.pxo --out out/all-{variant}.png --sheet packed --variants default,night --atlas out/variants.json --scale 2 --padding 0")
	s.sh("export lamp.pxo out/regions.png --sheet packed --pack regions --atlas out/regions.json")
	s.sh("export idle.pxo lamp.pxo --out out/parts.webp --sheet packed --pack parts --atlas out/parts.json --padding 2")
	s.sh("export lamp.pxo out/night.png --sheet packed --variant night --atlas out/night.json --bg #000000")
	s.sh("export idle.pxo lamp.pxo --out out/one-{name}.png --sheet packed --atlas out/one-{name}.json")
	s.sh("export idle.pxo lamp.pxo --out out/ase.png --sheet packed --atlas out/ase.json --atlas-format aseprite")
	s.sh("export idle.pxo out/array.png --sheet packed --frame 2 --layer arm --atlas out/array.json --atlas-format aseprite-array")

	for _, l := range []string{
		"export idle.pxo lamp.pxo --out none/s.png --sheet grid --json",
		"export idle.pxo none/s.png --sheet row --pack parts --json",
		"export idle.pxo none/s.png --sheet row --padding 2 --json",
		"export idle.pxo none/s.png --sheet packed --padding 65 --json",
		"export idle.pxo none/s.png --sheet packed --cols 2 --json",
		"export idle.pxo none/s.png --sheet packed --pack parts --json",
		"export idle.pxo none/s.png --sheet packed --pack regions --json",
		"export lamp.pxo none/s.png --sheet packed --pack parts --frame 0 --json",
		"export lamp.pxo none/{layer}.png --sheet packed --each-layer --json",
		"export lamp.pxo lamp.pxo --out none/s.png --sheet packed --json",
		"export lamp.pxo none/s.png --sheet packed --variants default,night --json",
		"export lamp.pxo none/{variant}.png --sheet packed --variants default,night --atlas none/{variant}.json --json",
		"export idle.pxo lamp.pxo --out none/s.png --sheet packed --atlas none/{name}.json --json",
		"export idle.pxo lamp.pxo --out none/s.png --sheet packed --tag idle --json",
		"export lamp.pxo none/s.gif --sheet packed --json",
		"export lamp.pxo none/s.png --sheet packed --atlas none/s.png --json",
	} {
		if s.sh(l) == 0 {
			t.Errorf("%s worked", l)
		}
	}
	s.sh("variant rm night -f idle.pxo")
	s.sh("export idle.pxo lamp.pxo --out none/{variant}.png --sheet packed --variants all --json")
	if _, err := os.Stat("none"); err == nil {
		t.Error("a refused export wrote a file")
	}
	golden.Check(t, filepath.Join(testdata, "transcript.golden"), []byte(s.out.String()))
	files, err := filepath.Glob("out/*")
	if err != nil || len(files) != 19 {
		t.Fatalf("%d files: %v", len(files), files)
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if filepath.Ext(f) == ".json" && !json.Valid(data) {
			t.Errorf("%s is not JSON", f)
		}
		golden.Check(t, filepath.Join(testdata, filepath.Base(f)), data)
	}
	comparePacked(t, "lamp", "lamp.pxo", s)
}

// comparePacked puts a picture of out/all.png back together as its atlas says
// and compares it with a plain export of the document.
func comparePacked(t *testing.T, name, file string, s *session) {
	t.Helper()
	s.sh("export " + file + " plain.png")
	open := func(p string) image.Image {
		f, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		img, err := png.Decode(f)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	var atlas struct {
		Sprites map[string]struct {
			Rect       [4]int
			Offset     [2]int
			SourceSize [2]int `json:"source_size"`
		}
	}
	data, err := os.ReadFile("out/all.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &atlas); err != nil {
		t.Fatal(err)
	}
	plain, sheet, at := open("plain.png"), open("out/all.png"), atlas.Sprites[name]
	if plain.Bounds().Dx() != at.SourceSize[0] || plain.Bounds().Dy() != at.SourceSize[1] {
		t.Fatalf("source_size is %v for %v", at.SourceSize, plain.Bounds())
	}
	for y := range at.SourceSize[1] {
		for x := range at.SourceSize[0] {
			got := "0 0 0 0"
			if in := image.Pt(x-at.Offset[0], y-at.Offset[1]); in.In(image.Rect(0, 0, at.Rect[2], at.Rect[3])) {
				got = fmt.Sprint(sheet.At(at.Rect[0]+in.X, at.Rect[1]+in.Y).RGBA())
			}
			if want := fmt.Sprint(plain.At(x, y).RGBA()); got != want {
				t.Errorf("pixel %d,%d is %s on the sheet and %s in the drawing", x, y, got, want)
			}
		}
	}
}

// TestPackFiftyIntoOne: many documents of different sizes make one image and
// one atlas for each variant set, in one command.
func TestPackFiftyIntoOne(t *testing.T) {
	t.Chdir(t.TempDir())
	s := &session{t: t, env: map[string]string{}, ops: ops.Default}
	line := "export"
	for i := range 50 {
		name := fmt.Sprintf("p%02d.pxo", i)
		w, h := 3+i*7%29, 3+i*11%31
		s.sh(fmt.Sprintf("new %s --size %dx%d", name, w, h))
		s.sh(fmt.Sprintf("rect 1,1 %d,%d blue -f %s", w-2, h-2, name))
		s.sh("variant add night --darken 0.5 -f " + name)
		line += " " + name
	}
	s.out.Reset()
	if code := s.sh(line + " --out {variant}.png --sheet packed --variants default,night --atlas all.json"); code != 0 {
		t.Fatal(s.out.String())
	}
	var atlas struct{ Sprites map[string]any }
	data, err := os.ReadFile("all.json")
	if err != nil || json.Unmarshal(data, &atlas) != nil || len(atlas.Sprites) != 50 {
		t.Errorf("%v, %d pictures", err, len(atlas.Sprites))
	}
}
