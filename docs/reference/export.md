# export

Write the document as an image, an animation, a sprite sheet, an icon, SVG or JSON.

```
pxo export [doc.pxo] <out> [flags]
```

## Arguments

- `<out>`: text; output file; the format comes from its extension (.png .gif .svg .json .jpg .jpeg .webp .ico); may hold {name} {frame} {tag} {layer} {variant} {scale}; - writes one file to stdout and needs --format

## Flags

- `--format <enum>`: one of png, gif, svg, json, jpg, jpeg, webp, ico; the format, when the extension doesn't say
- `--scale <int>`: integer nearest-neighbor upscale, 1 to 64; not for json and ico (default `1`)
- `--bg <color>`: fill what is transparent with this solid color (default: white for jpg, nothing for the others)
- `--rgba`: png: write truecolor even with 256 colors or fewer
- `--frame <string>`: export this frame (index or `tag:<name>`)
- `--tag <string>`: export the frames of this tag
- `--all-frames`: export every frame
- `--layer <string>`: export only this layer (name or index), even when hidden
- `--composite`: export the composite of the visible layers (the default)
- `--each-layer`: export every layer on its own; needs {layer} in the path
- `--include-hidden`: draw hidden layers too
- `--variant <string>`: export in the colors of this variant (default: the document's palette)
- `--variants <string>`: all exports every variant but not the document's own palette, which is called default; or list them, such as default,night; several need {variant} in the path
- `--sheet <enum>`: one of grid, row, col, packed; png, webp: put the frames on one sprite sheet; packed cuts off clear edges, takes several documents and has the same layout in every variant
- `--pack <enum>`: one of frames, regions, parts; with --sheet packed: what to put on it, whole frames, the regions of each frame, or the saved parts (default frames)
- `--padding <int>`: with --sheet packed: clear pixels around each picture, before --scale, 0 to 64 (default 1)
- `--cols <int>`: with --sheet grid: columns (default: the frames, at most 8)
- `--atlas <string>`: with --sheet: also write the rects, durations, tags and anchors to this JSON file, and with packed the data
- `--atlas-format <enum>`: one of pixopher, aseprite, aseprite-array; with --atlas: the JSON layout (default pixopher)
- `--loop <int>`: gif: how many times it plays, 0 forever (default 0)
- `--css-vars`: svg: write palette colors as CSS custom properties
- `--quality <int>`: jpg: 1 to 100, higher is sharper and larger (default 95)
- `--sizes <string>`: ico: the sizes in the icon, such as 16,32,48, each 1 to 256; needed for an ico, and in place of --scale
- `--resample <enum>`: one of nearest; ico: allow sizes that aren't a multiple of the canvas; pixels come out uneven or get lost
- `--timelapse`: gif: the drawing as it happened, from the history log, one frame per step
- `--fps <int>`: with --timelapse: frames per second, 1 to 50 (default 12)
- `--from <int>`: with --timelapse: the first rev (default: the oldest the log reaches)
- `--to <int>`: with --timelapse: the last rev (default: the document's)
- `--per-tx`: with --timelapse: one frame per transaction (a whole run) instead of per step
- `--per-pixel`: with --timelapse: draw each step in up to 32 frames, a few pixels at a time
- `--captions`: with --timelapse: write what each step did under the art
- `--duration <string>`: with --timelapse: the longest it runs before the hold, such as 30s, sped up to fit; 0 for no limit (default 20s)
- `--hold-last <string>`: with --timelapse: how much longer the last frame shows (default 2s)
- `--out <string>`: output path for every document given, in place of the positional path; use {name} to tell them apart

## Common flags

- `-f, --file <string>`: document to act on (default: $PIXOPHER_FILE, the file set by use, or the only `*.pxo` here)
- `--json`: machine-readable output, one line of JSON

## Values

- `color`: a palette key (o), a palette name (ink), a ramp's base step (green), a step counted from dark (green:0) or from light (green:-1), a step next to the base (green+1 is lighter), #rgb, #rrggbb or #rrggbbaa (quote it in a shell), or . for transparent

## Output

Text for reading. With `--json`, one line of JSON that starts with `"ok":true`.

## Examples

```sh
pxo export hero.png --scale 8
pxo export hero.pxo out/hero@4x.png --scale 4 --json
pxo export idle.gif --tag idle --scale 4
pxo export sheet.png --sheet row --atlas sheet.json
pxo export lamp.pxo tree.pxo --out town.png --sheet packed --atlas town.json
pxo export 'town-{variant}.png' --sheet packed --pack regions --variants all --atlas town.json
pxo export 'out/{name}-{frame}.svg' --all-frames
pxo export 'out/potion-{variant}.png' --variants all
pxo export hero.jpg --scale 8 --bg '#1a1c2c'
pxo export favicon.ico --sizes 16,32,48,256
pxo export a.pxo b.pxo --out 'assets/{name}.png' --scale 4
pxo export --timelapse drawing.gif --scale 8 --captions
pxo export hero.pxo - --format png > hero.png
```

Related: `look`, `tileset autotile`

<!-- generated by pixopher, do not edit -->
