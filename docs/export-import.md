# Export and import

## Export

```
pxo export <out> [options]
```

The format comes from the output extension, or from `--format` **[done]**
(`png`, `gif`, `svg`, `json`). The output path may contain placeholders
**[done]**: `{name}` (the document's file name without `.pxo`), `{frame}`
(the frame's index in a file of one frame; `all` in a file that holds
several), `{tag}` (the tag exported, `all` without `--tag`), `{layer}` (the
layer exported, `composite` otherwise), `{variant}` (the variant exported,
`default` for the document's own palette) and `{scale}`. For example, `out/{name}-{frame}@{scale}x.png`. Any
other lowercase word in braces is `usage`. A timelapse fills them in too:
`{frame}` is the index given with `--frame`, or `all`. When an export makes several
files, the path must tell them apart (`{frame}` for one file per frame,
`{layer}` for `--each-layer`, `{variant}` for several variants), or it is
`usage` and nothing is written.

### Common options

| Option | Meaning |
| --- | --- |
| `--scale n` | integer nearest-neighbor upscale (1–64) **[done]**. An image side over 8192 px is `too_large`. Also `--size 128x128` if it is an exact integer multiple. |
| `--frame n` / `--tag name` / `--all-frames` | which frames **[done]**. A single image (png, svg) is the active frame unless told otherwise, and one file per frame with `--tag` or `--all-frames`; gif, json and sheets default to every frame. `--frame` also takes `tag:name`. At most one of the three. |
| `--layer L` / `--composite` (default) / `--each-layer` | which layers **[done]**; hidden layers are skipped unless `--include-hidden`. `--layer` exports the named layer even when hidden. `--each-layer` writes one file per layer and needs `{layer}`. |
| `--variant v` / `--variants all` | recolor [variants](#variants-done) **[done]** |
| `--bg color` | flatten onto a background [not built] |
| `--crop auto` | trim transparent borders [not built] |
| `--padding n` | transparent margin (in art pixels, before scaling) [not built] |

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

### Formats

| Format | Milestone | Notes |
| --- | --- | --- |
| **PNG** | M1 **[done]** | Lossless and the default. Writes indexed PNG (palette chunk + tRNS) when ≤256 colors, which gives small files, and RGBA otherwise. `--rgba` forces truecolor (RGB when every pixel is opaque). The palette follows the document's palette order. |
| **SVG** | M4 **[done]** | One `<rect>` per merged run. A greedy rectangle merge per color minimizes elements. `shape-rendering="crispEdges"`, `viewBox` in art pixels, and `width`/`height` from `--scale`. `--css-vars` emits palette colors as CSS custom properties, so the web can recolor at runtime. |
| **GIF** | M4 **[done]** | Animated from frames/tags, using per-frame durations (GIF uses 10 ms units, so durations get rounded and a warning is printed). Transparency uses one reserved index. `--loop n` (0 = forever). `--timelapse` writes the history instead ([live-view.md](live-view.md#replay-and-timelapse-m7)). |
| **Spritesheet** | M4 **[done]** | `--sheet grid --cols 8` (or `row`, `col`; `packed` is not built) PNG, plus `--atlas out.json` with frame rects, durations, tags, and anchors per frame. The atlas format is pixopher's own simple JSON. `--atlas-format aseprite` writes an Aseprite-compatible JSON array/hash for engines that already read it. |
| **JPEG** | M9 | Lossy. It **always flattens** onto `--bg` (default white) and **always prints a warning**: "JPEG blurs pixel art; prefer PNG/WebP". `--quality` defaults to 95, and chroma subsampling is disabled when the encoder allows. It is mostly useful for previews and social posts at a large `--scale`. |
| **WebP** | M9 | **Lossless only** (pure Go encoder). Use JPEG for lossy previews. Animated WebP is **[idea]**. |
| **ICO** | M9 | Multi-size favicon/app icon. `--sizes 16,32,48,256` renders each size by integer scale from the source when it divides evenly. Otherwise the export fails with a hint, or uses `--resample nearest` (with a warning). The images are stored PNG-compressed inside the ICO. |
| **JSON** | M4 **[done]** | `export doc.json`: a resolved, flattened RGBA dump (`{w,h,frames:[[["#rrggbbaa",...]]]}`) for tooling. |

Every export prints the written paths (or JSON `{"written":[...]}`).

The M4 formats in detail: a GIF has a global
palette with index 0 transparent, at most 255 colors (`too_large` with more),
no partial transparency (alpha below 128 becomes clear, the rest opaque, and
a warning counts them), delays rounded to 10 ms (also a warning), and
`--tag` plays the tag in its direction. `--sheet grid|row|col` lays the
frames out without padding; `packed` and `--padding` are not built. The
atlas is written next to the sheet with `--atlas`; its `anchors` are in
pixels from the frame's own corner, scaled, and its tags use positions in its
`frames` list. SVG is one `<g>` per color of `<rect>`s. `export x.json` is
`{"w", "h", "durations_ms", "frames": [frame][row][column]}` of `#rrggbb` or
`#rrggbbaa` strings, transparent as `#00000000`. Not built yet: `--bg`,
`--crop`, `--padding`, `--size`, `packed` sheets.

### Build pipelines

`pxo export` is designed to run in a project's build step:

```sh
pxo export sprites/*.pxo --out 'assets/{name}.png' --scale 4
pxo export icons/app.pxo app.ico --sizes 16,32,48,256
```

Multiple inputs are allowed with `--out` templates **[done]**: every `.pxo` given
is exported with the same options, and a template without `{name}` that makes
two files with one path is `usage`. Exports are
deterministic (byte-identical across runs and platforms), so generated assets
don't cause noisy diffs.

## Import [M9]

```
pxo import <in.(png|gif|jpg|webp)> [new.pxo] [options]
```

| Option | Meaning |
| --- | --- |
| `--palette keep` | every distinct color becomes a palette entry (fails if > limit) |
| `--palette quantize:16` | reduce to N colors (median cut in OKLab, then k-means refinement) |
| `--palette doc` / `--palette <name|file>` | map every pixel to the nearest color of an existing palette |
| `--pixelate 32x32` | downscale a large image to pixel art size first (mode/median per block, not averaging, so edges stay crisp) |
| `--detect-scale` | detect an upscaled pixel art image (e.g. 4x) and import it at 1x |
| `--as-layer <name>` | import into an existing doc as a new layer |
| `--locked --opacity 64` | typical for a **reference layer** to trace over; reference layers are excluded from export by default |
| `--frames` | import GIF frames or a spritesheet (`--sheet 8x1`) into frames |
| `--ramps auto` | guess ramps by clustering palette colors by hue and sorting by lightness |

Palette file import (`.hex .gpl .pal .ase`) lives under `palette load`.

`[idea]` Import `.aseprite` files (layers, frames, tags, palette) for people
coming from that editor. Export to `.aseprite` is lower priority.
