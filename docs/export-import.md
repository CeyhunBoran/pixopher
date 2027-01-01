# Export and import

## Export

```
pxo export <out> [options]
```

The format comes from the output extension, or from `--format` **[done]**
(`png`, `gif`, `svg`, `json`, `jpg`, `webp`, `ico`; `jpeg` is `jpg` too). The output path may contain placeholders
**[done]**: `{name}` (the document's file name without `.pxo`), `{frame}`
(the frame's index in a file of one frame; `all` in a file that holds
several), `{tag}` (the tag exported, `all` without `--tag`), `{layer}` (the
layer exported, `composite` otherwise), `{variant}` (the variant exported,
`default` for the document's own palette) and `{scale}`. For example, `out/{name}-{frame}@{scale}x.png`. Any
other lowercase word in braces is `usage`. A timelapse fills them in too:
`{frame}` is the index given with `--frame`, or `all`. When an export makes several
files, the path must tell them apart (`{frame}` for one file per frame,
`{layer}` for `--each-layer`, `{variant}` for several variants), or it is
`usage` and nothing is written. So are paths that differ only in capital letters, such as a sheet
`s.png` with the atlas `S.png`: on macOS and Windows they are one file.

### Common options

| Option | Meaning |
| --- | --- |
| `--scale n` | integer nearest-neighbor upscale (1–64) **[done]**. An image side over 8192 px is `too_large`. It is `usage` for json, which has one color per pixel of the drawing, and for ico. |
| `--frame n` / `--tag name` / `--all-frames` | which frames **[done]**. A single image (png, svg, jpg, webp, ico) is the active frame unless told otherwise, and one file per frame with `--tag` or `--all-frames`; gif, json and sheets default to every frame. `--frame` also takes `tag:name`. At most one of the three. |
| `--layer L` / `--composite` (default) / `--each-layer` | which layers **[done]**; hidden layers are skipped unless `--include-hidden`. `--layer` exports the named layer even when hidden. `--each-layer` writes one file per layer and needs `{layer}`. |
| `--variant v` / `--variants all` | recolor [variants](#variants-done) **[done]** |
| `--bg color` | fill what is transparent with a [solid color](#background-done) **[done]** |

### Variants [done]

Without either flag, the document's own palette is used. `--variant night`
exports in that [variant](palettes.md#variants-done)'s colors. `--variants
all` exports once per variant the document has, **not** counting its own
palette; `--variants default,night` lists them, `default` being that
palette. Only one of the two flags may be given, in every format.

```sh
pxo export 'out/{name}-{variant}.png' --variants all
```

A name that isn't a variant is `unknown_variant`, one listed twice is
`usage`, and so is `--variants all` on a document without variants, which
also stops an export of several documents.

### Background [done]

`--bg` draws the picture over a solid color, in every format, so nothing in
the file is transparent. It takes any [color](palettes.md) of the document or
a hex value; a palette name follows the variant that is exported. On a sheet
it fills the empty cells too. A color that is not fully opaque is `usage`. A
JPEG can't be transparent, so there `--bg` is white unless given. A timelapse
doesn't take it.

### Formats

| Format | Milestone | Notes |
| --- | --- | --- |
| **PNG** | M1 **[done]** | Lossless and the default. Writes indexed PNG (palette chunk + tRNS) when ≤256 colors, which gives small files, and RGBA otherwise. `--rgba` forces truecolor (RGB when every pixel is opaque). The palette follows the document's palette order. |
| **SVG** | M4 **[done]** | One `<rect>` per merged run. A greedy rectangle merge per color minimizes elements. `shape-rendering="crispEdges"`, `viewBox` in art pixels, and `width`/`height` from `--scale`. `--css-vars` emits palette colors as CSS custom properties, so the web can recolor at runtime. |
| **GIF** | M4 **[done]** | Animated from frames/tags, using per-frame durations (GIF uses 10 ms units, so durations get rounded and a warning is printed). Transparency uses one reserved index. `--loop n` (0 = forever, at most 65536). A frame shows for 655.35 s at most; a longer duration is cut, with a warning. `--timelapse` writes the history instead ([live-view.md](live-view.md#replay-and-timelapse-done)). |
| **Spritesheet** | M4 **[done]** | `--sheet grid --cols 8` (or `row`, `col`) as PNG or lossless WebP, plus `--atlas out.json` with frame rects, durations, tags, and anchors per frame. `--sheet packed` is for pictures of different sizes, see [packed sheets](#packed-sheets-done). The atlas format is pixopher's own simple JSON. `--atlas-format aseprite` writes an Aseprite-compatible JSON array/hash for engines that already read it. |
| **JPEG** | M9 **[done]** | Lossy. It **always flattens** onto `--bg` (default white) and **always gives a warning**, once per export: "JPEG blurs pixel art; prefer PNG/WebP". `--quality` is 1 to 100, by default 95. Color is stored at full resolution (4:4:4), so it doesn't smear over the edges of the pixels. It is mostly useful for previews and social posts at a large `--scale`. |
| **WebP** | M9 **[done]** | **Lossless only** (pure Go encoder), see-through colors included. With 256 colors or fewer it has a palette, which is smaller and many times faster to write. The largest images with noise in them can take over ten seconds; drawings with flat areas are fast. Use JPEG for lossy previews. It is never animated. |
| **ICO** | M9 **[done]** | Multi-size favicon/app icon, see [icons](#icons-done). |
| **JSON** | M4 **[done]** | `export doc.json`: a resolved, flattened RGBA dump (`{version,size,durations_ms,frames:[[["#rrggbbaa",...]]]}`) for tooling. |

Every export prints the written paths (or JSON `{"written":[...]}`). A warning
that several of its files share comes once.

The M4 formats in detail: a GIF has a global
palette with index 0 transparent, at most 255 colors (`too_large` with more),
no partial transparency (alpha below 128 becomes clear, the rest opaque, and
a warning counts them), delays rounded to 10 ms (also a warning), and
`--tag` plays the tag in its direction. `--sheet grid|row|col` lays the
frames out without padding. The
atlas is written next to the sheet with `--atlas`; its `anchors` are in
pixels from the frame's own corner, scaled, and its tags use positions in its
`frames` list. SVG is one `<g>` per color of `<rect>`s. `export x.json` is
`{"version", "size": [w, h], "durations_ms", "frames": [frame][row][column]}`, with colors as `#rrggbb` or
`#rrggbbaa` strings, transparent as `#00000000`. `version` is that of the pixopher that
wrote it, as `pxo version --json` gives it, so the file changes with an upgrade.

### Packed sheets [done]

`--sheet packed` puts many pictures of different sizes on one image, close
together, for a program that loads one file and finds each picture by name:

```sh
pxo export art/*.pxo --out town.png --sheet packed --atlas town.json
pxo export art/*.pxo --out 'town-{variant}.png' --sheet packed --variants all --atlas town.json
```

- `--pack` says what goes on it, from every document given:
  - `frames` (default): each frame, as a whole.
  - `regions`: each [region](drawing.md#regions-and-anchors-done) of each frame, for many
    drawings on one canvas.
  - `parts`: each saved [part](drawing.md#parts-stamps-done). Parts have no frames or
    layers, so `--frame`, `--tag`, `--layer` and the like are `usage`.
- **Several documents share one sheet**, unless the path holds `{name}`, which
  makes a sheet for each. The other layouts hold one document.
- **Clear edges are cut off.** The atlas says where the rest was. A picture with nothing in
  it has an empty rect, with a warning.
- `--padding` is the clear pixels around each picture, also at the edge of the
  sheet: 0 to 64, by default 1. It is scaled with `--scale`.
- Nothing is turned. The same pictures always give the same layout.
- **Every variant has the same layout**, and one atlas fits all. So `--atlas` takes no
  `{variant}` when there are several, and the documents must have the same variants (`usage`).
- `--frame`, `--tag`, `--layer`, `--include-hidden`, `--bg` and `--scale` work as on other sheets.
  `--each-layer` and `--cols` are `usage`.

The atlas:

```json
{
  "image": "town.png",
  "size": [64, 32],
  "scale": 1,
  "sprites": {
    "lamp": {"rect": [1, 1, 6, 14], "offset": [5, 2], "source_size": [16, 16], "anchors": {"flame": [8, 4]}, "data": {"solid": true}, "anchor_data": {"flame": {"radius": 24}}},
    "slime/0": {"rect": [8, 1, 12, 9], "offset": [2, 7], "source_size": [16, 16], "duration_ms": 120, "anchors": {}},
    "slime/1": {"rect": [21, 1, 14, 8], "offset": [1, 8], "source_size": [16, 16], "duration_ms": 120, "anchors": {}}
  },
  "tags": {
    "slime": [{"name": "idle", "from": 0, "to": 1, "direction": "forward"}]
  }
}
```

- With several variants there is `"images": {"default": "town-default.png", "night": "town-night.png"}` in place of `image`.
- A sprite has the name of its document, region or part. Two with one name are
  `usage`. When several frames of a document are exported, `/` and the
  frame's index follow, and it has `duration_ms`.
- `rect` is `[x, y, w, h]` on the image. `offset` is where its corner was in the whole picture, whose
  size is `source_size`. To draw the picture at a point, draw the rect at that point plus `offset`.
- `anchors` are in pixels from the corner of the **whole** picture; subtract `offset` for a place in the rect.
  A region has the anchors that lie in it, and a part its [own](drawing.md#parts-stamps-done), which may lie outside the picture.
- `data` and `anchor_data` are [what was set](drawing.md#data-for-the-game-done) with `data set`, and
  are there only when something was. A frame has the data of its document.
- `tags` are there for documents whose frames are all on the sheet, by the
  document's name. `from` and `to` are the numbers after the `/`.
- All sizes and places are scaled with `--scale`.

`--atlas-format aseprite` and `aseprite-array` write the trimmed frames of those
formats, with the same names. They have no anchors, data or tags, and name only the
first image.

`mcp` exports one document at a time, so there a packed sheet holds the frames,
regions or parts of one.

### Icons [done]

`export app.ico --sizes 16,32,48,256` writes one file with an image per size,
in that order.

- `--sizes` is required, each 1 to 256 and given once. Without it, the error's
  hint names sizes that fit the canvas. `--scale` is `usage`, and `{scale}` in
  the path is 1.
- A size must be a multiple of the canvas, so that every pixel becomes a square
  of the same size: a 16x16 drawing makes 16, 32, 48 and 256, a 32x32 one only
  32 and 256. Any other size is `usage`.
- `--resample nearest` allows the other sizes, with a warning that names them.
  Each pixel takes the one under its center. A larger size gets pixels of uneven
  width; a smaller one leaves out rows and columns, so a thin line can
  disappear, even at exactly half the size. For a good small icon, draw it small.
- The canvas must be square, else `usage`.
- The images are 32-bit PNGs inside the ICO, which Windows asks for.
- All sizes come from one drawing. Several drawings in one ICO, such as a
  simpler one for 16, is an idea for [after 1.0](roadmap.md#post-10-ideas).
- Each file holds one frame, as for png.

### Build pipelines

`pxo export` is designed to run in a project's build step:

```sh
pxo export sprites/*.pxo --out 'assets/{name}.png' --scale 4
pxo export icons/app.pxo app.ico --sizes 16,32,48,256
```

Multiple inputs are allowed with `--out` templates **[done]**: every `.pxo` given
is exported with the same options, and a template without `{name}` that makes
two files with one path is `usage`. Several documents always need `--out`. An
error about one of them starts with its path. Exports are
deterministic (byte-identical across runs and platforms), so generated assets
don't cause noisy diffs.

With `-` as the output the file goes to stdout, for a tool that reads a pipe **[done]**:

```sh
pxo export hero.pxo - --format png --scale 4 | magick - -rotate 45 hero.webp
```

Stdout takes one file, so an atlas or a file for each frame needs a path. The
[command reference](cli.md#import-and-export-m1-m4-m9) lists what doesn't go with it.

## Import [done]

```
pxo import <image|-> <new.pxo> [options]          a new document from an image
pxo layer import <image|-> <name> [options]        an image as a new layer; works in run scripts
```

An image is a PNG, GIF, JPEG or WebP file. The first bytes tell the format,
not the extension. A photo that its camera marked as turned is turned back.
Color profiles are ignored, so a wide-gamut photo comes in a little dull:
convert it to sRGB first.

`-` reads the image from stdin: `curl -s https://example.com/hero.png | pxo import - hero.pxo`.
That works for the two commands on their own, not for `layer import` in a script or
over MCP, where stdin is taken. `./-` is a file of that name.

`import` says what it made, in the text and as fields of its JSON: `size`,
`colors` (in the palette) and, with `--detect-scale`, `scale` (1 when the image
was not enlarged).

| Option | For | Meaning |
| --- | --- | --- |
| `--palette keep` | both, default of `import` | every color of the image becomes a palette entry |
| `--palette quantize:16` | both | reduce the image to that many colors, 2 to 256 |
| `--palette <file\|built-in\|list>` | both | give every pixel the closest color of a palette, as in [`palette load`](palettes.md#load-done) |
| `--palette doc` | `layer import`, default there | the closest color of the document's palette; no color is added |
| `--pixelate 32x32` | both | shrink a large image to fit this size |
| `--detect-scale` | both | find out how many times pixel art was enlarged, and import it at its real size |
| `--frames` | both | every frame of an animated GIF, with its timing |
| `--sheet 8x1` | `import` | cut a sprite sheet of 8 columns and 1 row into frames |
| `--ramps auto` | `import` | group the colors into [ramps](palettes.md#automatic-ramps-done) |
| `--at x,y` | `layer import` | where the image's top-left corner goes, `0,0` by default |
| `--reference` | `layer import` | a [reference](#reference-layers-done) to draw over |
| `--opacity`, `--below`, `--above` | `layer import` | the new layer's opacity and place |

### Colors

- **Closest color** is by OKLab with lightness counting half, so that a blue
  goes to a lighter blue and not to a gray that is as dark. Alpha counts too.
  A color that is in the palette is always kept.
- **`quantize`** splits the colors where they differ most and then moves each
  group to its center (k-means), all in OKLab. A color counts by the square
  root of its pixels, so a small bright detail isn't lost to large plain areas. A group takes the color of the
  image nearest to its center, so no new color is made up. An image with no
  more colors than asked for stays as it is.
- **Half see-through pixels** become solid from alpha 128 on, and clear below
  it, with a warning. `keep` keeps them, and so does a palette that has that
  very color.
- New colors get [generated names](palettes.md#generated-names-done) and, in a
  new document, go from dark to light. A given palette comes in whole and in
  its own order into a new document; `layer import` adds only the colors the
  image uses.
- More colors than there are keys is `palette_full`; more than 64 kept in a
  new document is a warning, because that is hard to edit as pixel art. A JPEG
  of pixel art has many near-equal colors, so give it `quantize`. `import` starts at key
  width 2 when it needs to, `layer import` never changes the width.

### Size

- **`--pixelate`** keeps the image's proportions, so 32x32 makes a 3:2 photo
  32x21. It never enlarges. Each new pixel is the median of its block, by
  channel, or rather the pixel of the block nearest to that: edges stay crisp
  and no color is made up. A block that is more than half clear is clear. Lines and
  details thinner than about half a block disappear, or leave specks to clean up
  by hand: favoring them would also keep the noise of photos.
- **`--detect-scale`** finds the largest square block the whole image is made
  of, from its left and top edge. In a PNG, GIF or lossless WebP the blocks may
  also start further in or end before the other side, as in a screenshot with a margin; a warning then says
  where. A strip at a side that is less than a block wide is cut off when it has
  one color, and becomes a row or column of pixels otherwise. A wider margin
  stays, as clear or plain pixels. It also works on a JPEG or a lossy WebP, where the blocks
  are blurred a little; the scale is a guess then, and a warning names it and
  the size. An image that isn't enlarged is imported as it is, with
  a warning. So is one enlarged by a fraction, such as 2.5 times: use
  `--pixelate` with its real size. An enlarged one imported without the flag gets a warning that
  names it. The two flags together are `usage`.
- An image larger than 1024 pixels a side, or than the canvas for `layer
  import`, is `too_large`, and so is one of over 67 million pixels, all its
  frames together. What `--at` puts off the canvas is cut, with a warning.

### Frames

- `--frames` puts the frames of a GIF together the way a browser does. A delay
  of 10 ms or less becomes 100 ms, which is what browsers play. Without it, the
  first frame is imported, with a warning. Frames that are equal are not
  linked, because drawing on one linked frame changes them all.
- **`layer import --frames`** puts the first frame of the GIF into frame 0 and so
  on. Frames that the document lacks are added at the end, with the GIF's timing;
  they are empty except for the references. Frames that were there keep their
  timing, and a warning names those where the GIF's is another. When the
  document has more frames than the GIF, a `--reference` starts again from the
  GIF's first frame, so that a cycle goes on, and a normal layer stays empty
  there, with a warning. A frame that `frame add` makes later repeats the
  reference's picture of the frame before it and doesn't go on with the GIF.
  An image with one frame is `usage`.
- `--sheet` needs columns and rows that divide the image's size. Clear cells at
  the end are left out. The frames take the default duration. It warns when the
  frames come out smaller than 8 pixels and the numbers would do as the size of a
  frame, and names the columns and rows for that: `--sheet 16x16` on a 48x16
  sheet should be `--sheet 3x1`.
- An animated WebP is `unsupported_format`.

### Reference layers [done]

`layer import sketch.png sketch --reference` adds a picture to draw over.
It goes below every other layer (unless `--above` or `--below` says where),
shows in every frame (also in those that `frame add` makes later), is locked,
and has opacity 128 unless `--opacity` says otherwise. `layer reference <layer>` makes
any layer one and locks it, and `layer reference <layer> off` makes it a normal,
unlocked layer again.

A reference is seen by whoever draws, and is no part of the drawing:

- `watch`, the web viewer, `show --ansi` and `look` show it, except in `look`'s silhouette.
- `export` (each layer and timelapse too), `lint`, `--composite` of `show`,
  `get`, `stats` and `diff`, and `fill --sample composite` leave it out.
  `--layer` with its name still reads or exports it.
- `recolor` and `layer flatten` leave it as it is, and `layer merge` with one
  is `usage`. What changes the whole canvas (`resize`, `crop`, `flip --all`)
  moves it along, though it is locked; `crop auto` doesn't look at it.
- Its colors count as used, so `palette tidy --unused` keeps them.

### Files

The command reads the image, and a server or script gets its bytes: the log
line has only its name, not its folder, because people share the log with the
document. Undo, redo and `restore` work from the
pixels, so the file can go. Over 32 MB is `too_large`, a broken file
`parse_error`, another kind of file `unsupported_format`.
