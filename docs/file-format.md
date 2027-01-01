# The `.pxo` file format

The format is version 1, `pixopher = 1`, and is frozen with 1.0: see
[what stays the same](stability.md#files).

A `.pxo` file is a **TOML document** whose pixel data is stored as **letter
grids** inside multi-line literal strings. It is meant to be readable, editable
by hand, and to produce useful git diffs.

History lives in a sidecar file, `<name>.pxo.log`, so the main file stays
clean (see [History log](#history-log-done)).

## Example

This example is hand-written. It spells out the defaults of the first layer
so every field is visible. The canonical writer omits defaults such as
`visible = true` (see
[Canonical serialization](#canonical-serialization)).

```toml
pixopher = 1                 # format version
size = [16, 16]              # width, height (max 1024 x 1024)
rev = 12                     # bumped on every history step
key_width = 1                # characters per pixel in grids (1 or 2)

[meta]
title = "potion"
created = 2026-11-23T18:00:00Z
active_layer = "shine"       # the layer commands draw on; omitted when it is the bottom layer
active_frame = 1             # the frame they act on; omitted when it is 0
solo_layer = "shine"         # the layer watch shows alone; omitted when none
onion_before = 1             # frames of onion skin before the shown one; omitted when 0
onion_after = 2              # and after it
light = "top-left"            # the side the art is lit from; omitted until an op lights it
region_lights = [["neck", "right"]]  # regions lit from another side, the first wins; omitted when none
tile = "xy"                  # the canvas repeats: x | y | xy; omitted when it doesn't

[palette]                    # key = [color, name]
"." = ["#00000000", "transparent"]  # "." is always transparent, reserved
o   = ["#1a1c2c", "ink"]
g   = ["#38b764", "glass"]
G   = ["#a7f070", "glass_light"]
r   = ["#b13e53", "liquid_dark"]
R   = ["#ef7d57", "liquid"]
w   = ["#f4f4f4", "shine"]

[ramps]                      # ordered dark → light, by palette key
glass  = ["o", "g", "G"]
liquid = ["r", "R", "w"]
skin   = { steps = ["r", "R", "w"], base = "w" }   # only when the base isn't the middle step

[symmetry]
mode = "x"                   # off | x | y | xy
axis_x = 8.0                 # may be .5 for odd/even centering

[[layers]]
name = "body"
visible = true
locked = false
opacity = 255
blend = "normal"
reference = false            # true: a picture to draw over, left out of exports and lint

[[layers]]
name = "shine"

[[frames]]
duration_ms = 120

[[tags]]                     # animation ranges over frames (0-based, inclusive)
name = "idle"
from = 0
to = 0
direction = "forward"        # forward | reverse | pingpong

[regions]                    # named rectangles: [x, y, w, h]
neck = [6, 1, 4, 3]
flask = [3, 4, 10, 11]

[anchors]                    # named points: [x, y]; per-frame overrides allowed
cork = [8, 1]

[parts.bubble]               # reusable stamp, own grid, uses the doc palette
from = "orb.pxo:bubble"      # the part of another document it is a copy of; omitted when none
anchors = { foot = [1, 5] }  # its own points, from its top-left pixel; omitted when none
grid = '''
.w.
w.w
.w.
'''

[data]                       # values for the program that uses the art, by what they are on
"anchor:cork" = { radius = 24, anim = "flicker" }

[[cels]]                     # pixel data for one (layer, frame)
layer = "body"
frame = 0
origin = [0, 0]              # top-left of the stored grid; cels are cropped to content
grid = '''
......oooo......
......oGgo......
......oooo......
.....o....o.....
....o.gGGg.o....
'''
```

## Rules

### Header

- `pixopher` (required): format version. Readers reject unknown major
  versions with `unsupported_version`.
- `size` (required): `[w, h]`, each value from 1 to 1024.
- `rev`: integer, starts at 0.
- `key_width`: 1 by default, or 2 for palettes that need more than 82 keys
  (see below).

### Palette keys

- With `key_width = 1`, a key is one printable ASCII character. These are
  **reserved** and can never be keys:
  - space, `"`, `'`, `\` and `#`: TOML, shell and comment syntax.
  - `@`, `%`, `:`, `+`, `-` and `,`: reference and color syntax (`@anchor`,
    `%region`, `ramp:1`, `ramp+1`, `x,y`).
  - `.`: always transparent.
  - `_`: the erase marker in grid paint. It means "clear to transparent" and
    is never stored in a cel.

  That leaves 82 keys (`A-Z a-z 0-9` plus 20 punctuation characters).
- Bigger palettes use `key_width = 2` (keys like `a1`, `Zz`). An existing
  document never switches on its own: `palette widen` rewrites it,
  doubling every key (`o` → `oo`). A command that creates a document with a
  bigger palette may start at width 2. Then `..` is transparent and `__`
  erases, and keys must not contain reserved characters. This is rare for
  pixel art.
- An entry is `key = [color, name]`, and both are required. Colors are
  `#rrggbb` or `#rrggbbaa`. Names (of palette entries, ramps, layers, tags,
  regions, anchors, parts and variants) are ASCII identifiers,
  `[A-Za-z_][A-Za-z0-9_]*`, at most 64 characters; `transparent`, `none`,
  `key` and `name` are reserved. An entry and a ramp may share a name: color
  syntax picks the entry, and `skin:0` / `skin+1` pick the ramp.
- `.` is always `["#00000000", "transparent"]`. Writers put it first, and
  readers add it if it is missing.
- Drawing with a raw hex color that is not in the palette adds an **auto
  entry**: a generated key with a name like `auto_3f2a1b`. Grids therefore
  only ever contain keys. `lint` warns about auto entries
  (`off-palette`), and `palette tidy` names them.
  When no key is free, the command fails with `palette_full`. Documents are
  never widened automatically.

### Ramps

A ramp is an array of palette keys, dark to light. Its base step (used by the
bare ramp name and by `skin+1`) defaults to the middle step, `(n - 1) / 2`.
A different base is stored with an inline table:
`skin = { steps = ["S", "s", "t"], base = "s" }`.

### Cels and grids

- A new document has one layer named `main` and one frame (index 0) with
  `duration_ms = 100`. A document always has at least one layer and one
  frame.
- One cel per (layer, frame) that has content. A missing cel means empty.
- `origin` + the grid's dimensions define the cel's rectangle. Writers crop
  cels to their content bounding box. Readers accept any rectangle inside the
  canvas.
- A grid is a TOML literal multi-line string (`'''`). Each line is one row,
  every row has the same width, and the first newline after `'''` is ignored.
- `link = { frame = 0 }` instead of `grid` means "same pixels as this layer's
  cel in frame 0". This saves space for static layers across animation frames.
  `cel link` makes them and `cel unlink` takes them away. A link points at
  a cel that has pixels of its own, never at another link. A step that leaves
  that cel empty takes the links to it away, and `undo` brings them back.
- **RLE encoding** for large cels: `encoding = "rle"` and `rows = [...]`,
  where each row is a sequence of `<count><key>` tokens, e.g. `"12. 4o 16."`.
  Writers use RLE automatically when a cel is wider than 128 px or when RLE
  is less than half the size of the raw grid. Readers support both.
  In a token, the key is the last `key_width` characters and the count is
  the rest, so digit keys are unambiguous (`121` is 12 × `1`).
- Readers reject `_` in stored grids, ragged rows and grids outside the
  canvas (`grid_mismatch`).

### Anchors per frame

`[anchors]` holds default positions. Per-frame overrides live on frames:

```toml
[[frames]]
duration_ms = 100
anchors = { cork = [8, 0] }
```

### Variants

Recolor variants are stored as palette overrides, not as copies of the pixels:

```toml
[variants.night]
glass = ["#29366f", "#3b5dc9", "#41a6f6"]   # ramp name → new colors, same length
shine = "#94b0c2"                            # single palette entry by name
```

An entry override wins over a ramp override that holds the same entry.
`export --variant night` or `--variants all` renders them. See
[palettes.md](palettes.md#variants-done).

### Lint config

```toml
[lint]
max_colors = 16
near_duplicate_delta_e = 3.0   # ΔE (OKLab x 100): pairs closer than this are flagged
low_contrast_delta_e = 8.0     # ΔE: neighbor ramp steps closer than this are flagged
jaggy_tolerance = 1            # pixels a line step may differ from its neighbors
frame_jitter_px = 2            # pixels a silhouette may sit away from its two neighbors (frame-jitter)
disable = ["banding"]          # rules that don't run
allow_alpha = ["glass"]        # palette entries, by name, that stray-alpha leaves alone
```

[`lint config`](lint.md#config-done) edits this table.

All keys are optional. A missing key, or 0, means the default, and writers
omit it. The ΔE keys are floats between 0 and 100 (an integer such as
`3` reads fine and is written back as `3.0`); `jaggy_tolerance` is an integer
from 0 to 64 and `frame_jitter_px` one from 0 to 1024. Each name in
`allow_alpha` must be a palette entry other than the transparent one, and
appear once (`parse_error` otherwise). The keys are additive, so
`pixopher = 1` stays. See [lint.md](lint.md#thresholds-done).

### Active layer

`meta.active_layer` names the layer that drawing and reading commands
target when they aren't told otherwise. It is stored by name, so it
survives reordering, and it must name a layer (`parse_error` otherwise).
The bottom layer is the default: writers omit the key then, and a file
that names the bottom layer reads the same as one that doesn't. It is
additive, so `pixopher = 1` stays.

`meta.active_frame` is the index of the active frame, omitted when
it is 0, and must be a frame (`parse_error` otherwise).

`meta.solo_layer` (a layer name), `meta.onion_before` and `meta.onion_after`
(0..8 each) are viewer settings: only `watch` reads them, and they
are omitted at their defaults, no solo layer and 0. Changing only them is a
logged step that undo skips.

`meta.light` is a [light direction](drawing.md#light-done): one of the eight
names or whole degrees `0`..`359` clockwise from the top. `shade`,
`highlight` and `outline --selective` write the light they used.
Writers store degrees on a multiple of 45 as the name; readers accept them.

`meta.region_lights` lists the regions that `shade --region-light` lit from
another side, as pairs of a region's name and a light direction. `shade`,
`highlight` and `outline --selective` use them. The order
matters: where regions overlap, the first one that holds a pixel lights it.
Each region must exist and appear once (`parse_error` otherwise), so
`region rm` takes the region's light with it. It is omitted when
empty, and additive, so `pixopher = 1` stays.

`meta.tile` says in which directions the canvas repeats
([tile mode](drawing.md#tile-mode-done)): `"x"`, `"y"` or `"xy"`. Anything else is a
`parse_error`. It is omitted when the canvas doesn't repeat, and additive, so
`pixopher = 1` stays.

### Unknown keys

Readers reject keys they don't know with `parse_error`, so a rewrite never
silently drops data. A key in another case, such as `[Meta]`, is one of them.
So is an unknown `blend` mode, which would be drawn as something else.

### Data

`[data]` holds free values on `doc`, `part:<name>`, `part:<name>/<anchor>`, `region:<name>` and
`anchor:<name>`: strings, booleans, integers and floats (see
[data for the game](drawing.md#data-for-the-game-done)). Data on something that the document
doesn't have is `parse_error`. Versions up to 0.9 don't know the section, or the
`anchors` and `from` of a part, and refuse a file that has them.

### Copied parts

`from` on a part says which part of which document it was copied from: a file name that ends in `.pxo`, without
folders, a colon and the part's name. Anything else is `parse_error`. Only [`part
sync`](drawing.md#parts-of-another-document-done) uses it, and the document never needs the other file.

### Canonical serialization

Writers always output sections in the order above, with `[variants.*]` and
`[lint]` after `[anchors]`, and `[[cels]]` last. They sort name-keyed tables
(except the palette, whose order is preserved because it is meaningful), omit
defaults and empty sections, use LF line endings, and end the file with a
newline. This keeps diffs minimal and makes golden tests stable. In detail:

- One blank line separates sections. Fixed fields follow the order on this
  page; name-keyed tables (ramps, regions, anchors, variants, parts,
  per-frame anchors) are sorted by key.
- `[data]` comes after the parts, with one line for each thing that has values, sorted, and
  the keys of each sorted. A number without a fraction is written as an integer.
- Some fields are written even at their default: the header (`pixopher`,
  `size`, `rev`, `key_width`), a layer's `name`, a frame's `duration_ms`, a
  tag's `name`, `from` and `to`, and a cel's `layer`, `frame` and `origin`.
- The palette's `.` is always written first, whatever its position in the
  input.
- Colors are lowercase hex, `#rrggbb` when opaque. `meta.created` is a TOML
  offset datetime in UTC; readers reject one without an offset, since its
  meaning would depend on the machine.
- `lint.disable` is sorted, and `lint.allow_alpha` is in the order of the
  palette. `meta.region_lights` keeps its order.
- "Less than half the size" for RLE compares the RLE row text (tokens and
  separating spaces) with `w * h * key_width`.

## History log [done]

`<name>.pxo.log` is **JSON Lines**. There is one entry per transaction, and
the file is append-only.

```json
{"rev":12,"tx":"t_0007","ts":"2026-11-23T18:04:11Z","author":"agent","msg":"add cork","ops":["rect 6,1 4,3 ink"],"bbox":[6,1,4,3],"undo":{"pixels":"<base64 packed deltas>","meta":[]}}
```

- **Entries and transactions**: an entry is one *step*, with one rev and one
  caption. A transaction (`tx`) is one command or one `run`. A `run` with
  `--- step` markers writes several entries that share the same `tx` id.
  Single commands write one entry.
- **Undo works on transactions**: `undo` reverts every entry of the latest
  non-undone `tx` by the current author (`--any` for anyone's). `undo --step`
  reverts only the latest entry. `redo` mirrors both. If another author has
  since changed the same pixels or palette entries, undo fails with
  `undo_conflict` unless `--force` is given (see
  [Undo and redo rules](cli.md#undo-and-redo-rules)).

- `ts` is when the entry was written to the file, in UTC, to the second.
  Every entry of a transaction has the same one. A paced `run` is stamped
  when it ends, not when it starts.
- `ops` holds the normalized script lines that were applied. They feed the
  captions in viewers and `log`. No command runs them again: replay and
  timelapse rebuild each rev from the `undo` deltas.
- `undo` holds the deltas in both directions, enough to undo and redo
  without document snapshots **[done]**. `undo.pixels` is base64 of
  run-packed pixel deltas, `""` when no pixel changed. `undo.meta` is `[]`,
  or one `{"before", "after"}` pair with the canonical text of the document
  header (no cels, `rev = 0`) when the palette, ramps or another non-pixel
  part changed. The packed pixel bytes are: byte 0 the version (`1`), then
  for each cel its layer, frame, canvas width and run count, then the runs.
  A run is consecutive row-major pixels that share the same before and
  after value: the gap from the end of the previous run, the length,
  before and after. All numbers are unsigned varints. Both directions are
  stored, so one entry serves undo, redo and the conflict check.
  `undo.links` is left out, or lists the cels linked or unlinked as `[layer,
  frame, before, after]`, where the frames are the link targets and `-1` means
  "not linked". A step that changes the canvas size (`resize`,
  `crop`, ...) encodes its pixels for the wider of the two canvases, and a
  pixel off one of them is transparent on that side. Any other step encodes them
  for the canvas it was made on, also when an undo of several steps goes on to
  resize it. An entry with another width is refused (`no_history`). Versions 0.3 to 0.6
  could write such entries.
  `undo.shifted` is left out, or gives the layer and frame slots whose cels a
  step moved as `[layer from, layer to, frame from, frame to]`, half-open and
  `from = to` for none.
- `msg` is omitted when the step has no caption. `bbox` is the box around the
  pixels in `undo`, and omitted when there are none. It can be larger than the
  one the command reports, because a pixel is in `undo` when its palette entry
  moved, even if it looks the same. A normal step that changes nothing writes no entry;
  undo and redo entries are always written.
- `restore`, replay and timelapse walk back from the document itself, one entry
  at a time.
- **[done]** Named checkpoints are created with `pixopher checkpoint "before
  arms"`: an entry with `"kind": "checkpoint"` and `"name"`, its own rev,
  `"ops": []` and empty deltas, so it changes nothing. Undo and redo
  skip it:

  ```json
  {"rev":14,"tx":"t_0014","ts":"2026-11-23T18:06:00Z","author":"agent","kind":"checkpoint","name":"before arms","ops":[],"undo":{"pixels":"","meta":[]}}
  ```

- **[done]** `restore` writes a normal entry whose `ops` is `["restore 12"]`,
  with the deltas from the document to that rev.
- `undo` and `redo` append entries too **[done]**: one per reverted or
  re-applied entry, with `"kind": "undo"` or `"redo"` after `author`,
  `"target"` (the rev of the entry acted on), `"ops": []`, and their own
  deltas in `undo`. Normal entries have no `kind`. The log is never
  rewritten, so the drawing process can always be replayed, mistakes
  included:

  ```json
  {"rev":13,"tx":"t_0013","ts":"2026-11-23T18:05:00Z","author":"agent","kind":"undo","target":12,"ops":[],"bbox":[6,1,4,3],"undo":{"pixels":"<base64 packed deltas>","meta":[]}}
  ```

- **Effective history** **[done]**: readers follow the chain that leads to
  the document's rev. Reading backward from the end, an entry counts only
  when its rev is below the last one counted, starting below the
  document's rev + 1. Entries above the document's rev and entries
  abandoned after a rollback are ignored, and undo checks every entry
  against the document before applying it.
- **An entry with a field or a `kind` that this version doesn't know** is a
  `parse_error`, with a hint that it may be older than the log, for `undo`,
  `redo`, `restore`, `checkpoint`, `log`, `diff`, `replay` and timelapses. Skipping it
  could undo the wrong step. Drawing goes on, and the entry stays in the log.
  `look` still works, and `watch` shows the drawing without a caption.

Commit the log to git next to its document; replay and timelapse need it.
To keep diffs readable, add `*.pxo.log -diff` to `.gitattributes`. If the log is missing, the document still opens, with no undo history.
If its last line is incomplete (a crash during append), readers ignore that
line and the next append cuts it off. When the document is a symbolic link, the
log and the lock are next to the file it leads to.

Writers also create `<name>.pxo.lock`, the advisory lock file. It is
never deleted and holds no data; add `*.pxo.lock` to `.gitignore`.

## Versioning

- Additive changes (new optional keys, new values, new log fields and kinds) keep
  `pixopher = 1`. Every version reads all earlier files; an older one refuses what it
  doesn't know ([what stays the same](stability.md#files)).
- A change that isn't additive needs `pixopher = 2` and a new major version of
  the program, with a command that upgrades old files.
