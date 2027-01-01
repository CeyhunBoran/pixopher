# CLI specification

The binary is `pixopher`, and `pxo` is the same binary under a short name.
`go install github.com/CeyhunBoran/pixopher/cmd/pxo@latest` installs `pxo`
from source [done]. Release archives ship both binaries [done].
Examples use `pxo`.

## Conventions

### File resolution [done]

Most commands act on one document. The document is chosen in this order:

1. `-f, --file <path>` flag, or the first positional argument when it ends in
   `.pxo` (`pxo rect hero.pxo 1,1 4,4 ink` is valid). `diff`, `part sync` and `palette sync` take another document as
   their argument, so there a single `.pxo` is that one, and the first of two is this. Giving both is a
   `usage` error,
2. `PIXOPHER_FILE` environment variable,
3. `pxo use <path>`, which stores the current file in
   `.pixopher/current` in the working directory,
4. the only `*.pxo` file in the working directory, if there is exactly one.

Otherwise the command fails with `no_file`, and the message lists the
candidates in name order. The `.pxo` suffix is matched case-sensitively
everywhere. If the file stored by `use` no longer exists, the command fails
with `no_file` and says so.

A document that is a symbolic link stands for the file it leads to: changes go
there, the link stays, and the lock and the history log are next to that file.

### Coordinates and geometry

- Origin is the **top-left**. `x` grows right, `y` grows down, and both are
  0-based.
- Point: `x,y`, e.g. `3,4`. Negative values are allowed where clipping makes
  sense (shapes may extend off-canvas and are clipped; `px` out of bounds is
  an error).
- Size: `w,h` or `wxh`. Sizes and rect widths and heights are at least 1.
  Every number in a point, size or rect is within ±1048576.
- Rect: `x,y w,h` (two args) or `x,y,w,h` (one arg). A flag value takes the
  one-arg form.
- Area (`erase`, `dither`): a rect, or one pixel `x,y`.
- Half point (`ellipse` and `circle` centers, `poly` vertices): `x,y` where
  each number is whole or `.5`, written with a digit before the point
  (`16.5,12`, `-0.5,3`). Coordinates name pixel *edges*: pixel `x` spans
  `x..x+1` and its center is at `x+.5`. So `circle 16,16 4` is centered on
  the line between pixels 15 and 16 (8 wide), the same axis as
  `sym x --axis-x 16`, and `circle 8.5,8.5 3` is centered on pixel 8 (7
  wide).
- Number (`dither --level`): a decimal with at most 4 digits after the
  point, written with a digit before it (`0.25`).
- Anchor reference: `@cork`, with an offset `@cork+1,-2` or `@cork-1,0`.
  It reads the target frame's position when the frame overrides it.
- Region reference: `%flask` (a rect). `%flask.center`, `.tl`, `.tr`,
  `.bl`, `.br`, `.top`, `.bottom`, `.left` and `.right` give points, which
  take an offset too (`%flask.tl+1,0`). A bare `%flask` takes none.
- References work in every point, rect, area and half-point argument,
  flags included [done]. A rect or area positional also takes a point
  reference and a size (`@cork 2,2`). A region where a point is needed, or
  a point where a rect is needed, is `usage`; a missing name is
  `unknown_region` or `unknown_anchor` with a "did you mean" hint. Logged
  lines keep the references as written.
- `--layer <name|index>` and `--frame <index|tag:name>` choose the target. The
  default is the *active* layer/frame, which is stored in the document's
  `[meta]` and set by `layer use` and `frame use` [done]. The ops that write pixels of the target
  cel (every op that takes `--mask`) also take `--layer` and `--frame`, which
  choose the cel for that one call and leave the active layer and frame
  alone [done]. A frame is an index or `tag:<name>`, the first frame of
  a tag.

### Colors

See [palettes.md](palettes.md#color-syntax-everywhere-a-color-is-accepted-done).

### Common flags (all mutating commands)

| Flag | Meaning |
| --- | --- |
| `-f, --file <path>` | the document (see [file resolution](#file-resolution-done)) |
| `-m, --message <text>` | caption for this transaction (shown live, stored in the log). Without one, `palette load` of a file takes the file's name |
| `--as <author>` | author label (default `$PIXOPHER_AUTHOR` or `cli`) |
| `--expect-rev <n>` | fail with `rev_conflict` unless the doc is at rev n (a file that another program changes while a command runs is `rev_conflict` too, without the flag) |
| `--dry-run` | compute and report the change without writing |
| `--mask <%region\|layer>` | only affect pixels inside the mask [done] (an op argument, see below) |
| `--json` | machine-readable output (every command, not only mutating ones) |
| `--no-server` | don't forward to a running [`serve`](#serve-done) daemon |

`-f`, `-m`, `--as`, `--expect-rev`, `--dry-run`, `--no-server` and `--json`
are **[done]**. `--mask` is **[done]** too, but it is an op argument like
`--no-sym`, not an engine flag: it works in `run` script lines and stays in
the logged line. Only the ops that write pixels of the target cel
take it (`px`, `line`, `rect`, `fill`, `erase`, `replace`, `clear`,
`gradient`, `dither`, `grid`, `stamp`, `ellipse`, `circle`, `poly`,
`polyline`, `mirror`, `outline`, `shade`, `highlight`, `aa`, `lint fix`); on the
others it is an unknown flag, a `usage` error. `new` creates its document instead of changing one, so it
takes only `--dry-run`, `--json` and its own `--force`. The others arrive with the features they control. An op can't
define a flag with the same name or short letter as a common flag.

Observation commands (`info`, `palette list`, `show`, `get`, `stats`, ...)
take only `-f`, `--json` and their own arguments. They never write, so the other common flags are
`usage` errors there, and they read the document without waiting for the
lock.

Flags may appear anywhere on the command line, before or after the
positionals. A token that starts with `-` and a digit is a value, not a
flag, so negative coordinates need no quoting (`pxo rect -2,-2 5,5 ink`).
Everything after `--` is positional. A flag given twice is a `usage` error.

### Output [done]

Human output is short by default: `ok rev 13  +24px  bbox 6,1 4,3`.
A command that changes nothing prints `ok rev 12  +0px`, and a dry run
appends `  (dry run)`. Warnings go to stderr as `warning: ...`.

With `--json`, stdout gets exactly one line of JSON:

```json
{"ok": true, "rev": 13, "changed": 24, "bbox": [6, 1, 4, 3], "warnings": []}
```

`changed` counts the pixels that look different after the command, and `bbox`
is the box around them, left out when there are none. Colors decide, not
palette entries: `palette set` counts every pixel it recolors, while
`palette rm`, `tidy`, `widen` and a `palette load` without `--remap` count none.
Every layer and frame counts, hidden ones too, each on its own; a linked cel
isn't counted besides the one it shows. Two fully
transparent pixels look the same. So `+0px` can still be a new rev. A command that changes nothing writes
nothing and keeps the rev. With `--dry-run`, `rev` is the rev the command
would produce and the output adds `"dry_run": true`.

`import` adds what it made: `size` and `colors`, and with `--detect-scale` how
many times the image was enlarged. The text says the same:
`ok rev 0  +46px  bbox 0,0 8,8  size 8x8  scale 4  colors 5`.

```json
{"ok": true, "rev": 0, "changed": 46, "bbox": [0, 0, 8, 8], "size": [8, 8], "scale": 4, "colors": 5, "warnings": []}
```

`ramp gen` adds the ramp it made, or kept with `--if-missing`, in the form `palette list` has it: `base` is
the position of the base step, from 0. The text gets a second line,
`ramp gem  b c [d] e f`.

```json
{"ok": true, "rev": 1, "changed": 0, "ramp": {"steps": ["b", "c", "d", "e", "f"], "base": 2}, "warnings": []}
```

`lint fix` adds what it changed, by rule, in the order it fixes them:
[pixels, or colors for the palette rules](lint.md#fixing-done). `fixed` is `[]`
when there was nothing to fix. The text gets a second line,
`fixed orphan-pixel 3, doubled-line 1` or `fixed nothing`.

```json
{"ok": true, "rev": 5, "changed": 3, "bbox": [2, 2, 4, 1], "fixed": [{"rule": "orphan-pixel", "count": 3}], "warnings": []}
```

A `run` reports the same for its lines: `ramps` has the ramps that its
`ramp gen` lines made, by name, as they are at the end of the script (one that a
later line removed is left out), and `fixed` adds up its `lint fix` lines. Both
are left out when there is nothing in them. The text gets a line per ramp and
the `fixed` line.

```json
{"ok": true, "rev": 3, "changed": 40, "bbox": [2, 2, 8, 8], "ramps": {"gem": {"steps": ["b", "c", "d", "e", "f"], "base": 2}}, "fixed": [{"rule": "orphan-pixel", "count": 1}], "warnings": []}
```

On error, with `--json`, the error envelope goes to **stdout** and nothing
goes to stderr:

```json
{"ok": false, "error": {"code": "out_of_bounds", "message": "x=40 is outside the canvas", "hint": "canvas is 32x32; valid x is 0..31", "arg": "at"}}
```

`hint` and `arg` are omitted when empty. Some codes add a `details` object
(`undo_conflict`, see [History](#history-m1-m7); grid paint errors give
`{"row": n}` and, for one bad cell, `"col": n`, both from 1). A `script_error` from
`run` adds `line`, the script line at fault, and `cause`, the code of the
error it wraps; its message starts with `line <n>: <cause>: ` and the hint
and `arg` are the wrapped error's:

```json
{"ok": false, "error": {"code": "script_error", "message": "line 4: unknown_color: unknown color \"inc\"", "hint": "did you mean \"ink\"?", "arg": "color", "line": 4, "cause": "unknown_color"}}
```

Without `--json`, stderr gets
`error[<code>]: <message>` and, when there is one, `hint: <hint>`.
A `usage` error
without its own hint gets ``see `pixopher <command> --help` ``.
A misspelled command, command of a group (`ramp gne`) or long flag gets the
closest one (`did you mean "ramp gen"?`, `did you mean --steps?`), also in a
script. A flag's name cut short counts as misspelled: `--all-f` is an error that
names `--all-frames`. In a flag of up to 7 letters only one slip counts, because
a wrong guess is worse than none. `lint --fix` is pointed at `lint fix`, and
`--region-light` of `highlight` and `outline` at `shade`. There is no `layer list` or `frame list`, because `info`
lists both; the hint says so. A wrong second word (`anim wave`) is an unknown command, also
when flags come with it. Only an unknown flag without a `=`, written before the word, is reported first.

A malformed argument (`1;1` for a point, an unknown enum value, a missing
or extra positional, an unknown flag) is a `usage` error. `arg` names the
argument when it is one the command declares, so it is absent for an
unknown flag or an extra positional. A well-formed value the document
rejects (off the canvas, an unknown color) is a domain error with its own
code.

Colors are the exception to the "malformed is `usage`" rule. Whether a
color text is a key, a name or a ramp step depends on the document (its key
width and palette), so colors are checked against the document, and both
`invalid_color` and `unknown_color` are domain errors (exit 2), even for a
typo.

`help`, `--help` and `completion` print text even with `--json`: programs
read [`schema`](#describing-itself-done) instead, and completion prints a
shell script.

`PIXOPHER_JSON` turns `--json` on globally, which is handy for agents. Any
value Go's `strconv.ParseBool` reads as true counts (`1`, `t`, `true`,
...). An explicit `--json=false` still wins.

### Exit codes [done]

| Code | Meaning |
| --- | --- |
| 0 | success |
| 1 | usage error (bad flags, unknown command): `usage` |
| 2 | domain error (bounds, color, missing layer, ...): every code not listed on another row |
| 3 | conflict: `rev_conflict`, `locked`, `undo_conflict` |
| 4 | I/O error: `io`, `no_file`, `server_unavailable` |
| 5 | lint findings at or above `--fail-on` severity: `lint_failed` [done] |

The exit code follows from the error code alone, so an agent can branch on
either one. Exit 5 is `lint --fail-on`: it is an error like the others, with one exception to the output rules above. The human form prints the findings on stdout and then the `error[lint_failed]` line on stderr, so they are not lost; `--json` prints only the error envelope, with the report as its `details`.

### Error codes [done]

`usage`, `no_file`, `file_exists`, `parse_error`, `unsupported_version`,
`out_of_bounds`, `invalid_color`, `unknown_color`, `unknown_layer`,
`unknown_frame`, `unknown_region`, `unknown_anchor`, `unknown_part`,
`unknown_variant`, `layer_locked`, `rev_conflict`, `locked`, `undo_conflict`, `no_history`, `too_large`,
`palette_full`, `grid_mismatch`, `script_error` (wraps another error and adds
`line` and `cause`), `io`, `unsupported_format`, `server_unavailable`, `already_exists`
(a key or name is taken), `in_use` (removing something still used;
also the last layer or frame), `lint_failed` (`lint --fail-on` found
something that serious), `outside_root` (a path that leads out of the
`--root` of `mcp`).

Codes are stable, and so are commands, flags, defaults and the keys of `--json`
output: see [what stays the same](stability.md).

## Command reference

Groups and commands. `[M#]` is the roadmap milestone that delivers the command.

### Document

```
pxo new <file> [--size 32x32] [--bg <color>] [--palette default|none|<file>|<list>] [--tile x|y|xy] [--force]   [done]
pxo tile <off|x|y|xy>                 tile mode: the canvas repeats and drawing wraps around its edges   [done]
pxo info                              size, rev, palette size, symmetry, light, tile mode, layers, frames, regions, anchors   [done]
pxo use <file>                        set current file for this directory   [done]
pxo resize <w,h> [--anchor tl|t|tr|l|c|r|bl|b|br]  change canvas size, keeping pixels   [done]
pxo crop <rect|%region|auto>          crop canvas (auto = content bbox)   [done]
pxo clear [color]                     clear target cel, or fill it with color   [done]
```

`info --json`, wrapped here for reading (the output is one line):

```json
{"ok": true, "rev": 12, "size": [16, 16], "key_width": 1, "palette": 6,
 "symmetry": {"mode": "x", "axis_x": 8, "axis_y": 8},
 "layers": [{"name": "body", "visible": true, "locked": false, "opacity": 255, "blend": "normal", "active": true},
            {"name": "shine", "visible": false, "locked": false, "opacity": 255, "blend": "normal", "active": false}],
 "frames": [{"duration_ms": 120, "active": true}],
 "tags": [{"name": "idle", "from": 0, "to": 0, "direction": "forward"}], "regions": {"flask": [3, 4, 10, 11]}, "anchors": {"cork": [8, 1]}}
```

`light` is the document's light direction, such as `"top-left"`; it is left
out until an op has lit the document. `tile` is `"x"`, `"y"` or `"xy"` in
[tile mode](drawing.md#tile-mode-done), and left out otherwise. `region_lights` lists the regions lit
from another side, `[{"region": "face", "light": "right"}]`, the first
winning where they overlap, and `lint` holds the lint settings that are not
at their default, by their names in the file:
`{"max_colors": 12, "disable": ["banding"], "allow_alpha": ["glass"]}`. Both
are left out when there is nothing in them. `palette` counts the entries other than
transparent, `symmetry` has the
mode (`off`, `x`, `y` or `xy`) and both axes, kept while the mode is off,
`layers` are bottom
first, and exactly one has `"active": true`, the layer commands draw on. A
reference has `"reference": true`, and other layers leave it out.
`frames` have exactly one `"active": true`, `tags` is `[]` when there
are none, and `regions` and `anchors` are `{}` when there are none. Without
`--json` it prints one labelled line each:

```
size     16x16
rev      12
palette  6 colors, key width 1
symmetry x, axis x 8
layers   body (active), shine (hidden)
frames   1 (120 ms)
tags     idle 0-0
regions  flask 3,4 10,11
anchors  cork 8,1
```

A `light` line follows `symmetry` when the document has a light, with the
regions lit from another side after it (`top-left, face right`), then a `tile` line in tile mode, and a `lint`
line comes last when lint has settings. The text
form marks the active layer and frame (`, active 1`) only when there is
more than one, and prints `tags` only when there are some.

### Palette, ramps, variants

See [palettes.md](palettes.md). The `palette`, `ramp`, `variant` and
`recolor` groups, all **[done]**:

```
pxo palette list | add <key> <#hex> <name> | set <entry> <#hex> | rename <entry> <name> | rm <entry> [--replace color]
pxo palette library [name]
pxo palette load <file.(hex|gpl|pal|ase|aseprite)|built-in|'#hex=name,#hex'> [--remap [--match-ramps]]
pxo palette save <out.(hex|gpl|pal|ase|png)>
pxo palette sync <file.pxo>
pxo palette tidy [--unused]
pxo palette widen
pxo ramp add <name> <entry>... [--base entry] | rm <name>
pxo ramp gen <name> <color> [--steps 5] [--hue-shift 10] [--keys "a b c d"] [--if-missing]
pxo variant add <name> [--ramp 'glass=#hex,...'] [--set 'entry=#hex'] [--swap 'ramp=ramp ...'] [--from variant]
         [--tint C] [--amount 0.5] [--darken n] [--hue-shift n] [--keep name,...] [--only name,...]
pxo variant list | rm <name>
pxo recolor <from>=<to>... [--region rect|%r] | --variant <name>
```

### Drawing [M1–M2]

```
pxo px <x,y> <color> [<x,y> <color> ...]        set pixels   [done]
pxo line <x,y> <x,y> <color> [--width 1]         Bresenham line, no L-corners by construction   [done]
pxo polyline <x,y> <x,y> ... <color> [--closed] [--raw]   joined lines, no L-corners at joints unless --raw   [done]
pxo rect <x,y> <w,h> <color> [--outline]        filled unless --outline   [done]
pxo ellipse <cx,cy> <rx,ry> <color> [--outline]   midpoint ellipse without doubled pixels, filled unless --outline; center whole or .5   [done]
pxo circle <cx,cy> <r> <color> [--outline]       an ellipse with rx = ry = r   [done]
pxo poly <x,y> <x,y> <x,y> ... <color>            filled polygon (even-odd, pixel centers); vertices whole or .5   [done]
pxo fill <x,y> <color> [--contiguous=true] [--8]   [--sample layer|composite]   [done]
pxo erase <rect|%region|x,y>                     to transparent   [done]
pxo replace <from> <to> [--region rect|%r]       only inside the rect, clipped, with --region   [done]
pxo grid <x,y> [grid] [--legend "a=skin b=ink"] [--opaque] <<'EOF' ... EOF   paint a letter grid (see agent-workflow.md)   [done]
pxo stamp <part> <x,y|@anchor> [--flip h|v] [--rot 90|180|270] [--align tl|c|bc] [--opaque] [--add-colors]   <part> can be one of another document, house.pxo:door; flip, then rotate clockwise; transparent part pixels leave the target alone unless --opaque   [done]
pxo gradient <rect> <ramp> [--dir down|up|right|left] [--dither none|checker|bayer2|bayer4|bayer8]   darkest step first along --dir   [done]
pxo dither <area|%r> <a> <b> [--pattern checker|bayer2|bayer4|bayer8] [--level 0.5]   --level is b's share; default pattern bayer4   [done]
```

### Symmetry and transforms [done]

```
pxo sym <off|x|y|xy> [--axis-x 16] [--axis-y 16]     document symmetry mode (mirrors every draw op); an axis left out is kept   [done]
pxo mirror <h|v> [--region x,y,w,h|%r] [--from left|right|top|bottom]   copy one half onto the other, across the symmetry axis or the rect's center   [done]
pxo flip <h|v> [--layer L] [--region %r] [--move-markers]    or  flip <h|v> --all   [done]
pxo rotate <90|180|270> [...]                    clockwise   [done]
pxo shift <dx,dy> [--wrap] [...]                 nudge pixels   [done]
pxo shear <h|v> <k> [--step 1] [...]             "lean" by k px every --step rows or columns   [done]
pxo scale <n> [...]                              integer nearest-neighbor upscale   [done]
```

The [transforms](drawing.md#transforms-done), `resize` and `crop` are in the
`transforms` group. The transforms take `--layer`, `--frame`, `--mask`,
`--region`, `--move-markers` and `--all`, and no symmetry. `--all` goes with
none of `--layer`, `--frame`, `--mask` and `--region`. Errors: `usage` for
that, a bad factor or step, and `crop auto` on an empty document;
`out_of_bounds` for a `crop` rect that leaves the canvas and for a marker
that would leave it; `too_large` above 1024 pixels a side; `layer_locked`
when a locked layer would change (`--all`) or lose pixels (`resize`,
`crop`). `changed` and `bbox` count the pixels a smaller canvas cuts off, so
`bbox` can reach past it.

The draw ops that symmetry mirrors (see [drawing.md](drawing.md#symmetry-done))
take `--no-sym`, which skips mirroring for that one call. It is an op
argument, not a common flag, so it is kept in the logged line.

### Tilesets [done]

```
pxo tileset autotile <layer> -o <out.pxo> [--template blob47|wang16] [--preview <map.png>] [--frame F] [--dry-run] [--force]   every tile of a terrain from five   [done]
```

It reads the document and makes another one
([drawing.md](drawing.md#autotile-done)), so it is no op: a script can't have it,
and it writes no history. It prints `sheet.pxo  47 tiles of 16x16, 8 in a row, 128x96`, with
`--preview` also `map.png  a map of 18x11 cells, 864x528`,
or with `--json`, wrapped here for reading:

```json
{"ok": true, "path": "sheet.pxo", "template": "blob47", "size": [128, 96], "tile_size": [16, 16], "cols": 8,
 "neighbors": ["n", "ne", "e", "se", "s", "sw", "w", "nw"],
 "tiles": [{"index": 0, "mask": 0, "neighbors": [], "rect": [0, 0, 16, 16]},
           {"index": 1, "mask": 1, "neighbors": ["n"], "rect": [16, 0, 16, 16]}],
 "warnings": []}
```

The outer `neighbors` names the bits of `mask`, from bit 0. A tile is for a cell
of a map whose `neighbors` have the same terrain. `rect` is `[x,y,w,h]` on the
sheet. With `--preview` there is a `"preview": "map.png"` after `path`. Tiles that are
empty or don't fit together are `warnings`. Errors: `unsupported_format` for a
preview that doesn't end in `.png`; `usage` for a missing `--out`, one that doesn't end in `.pxo` or is
the document itself, a canvas that is not five tiles wide (each at least 2x2), and an
empty layer; `file_exists` without `--force`; `too_large` for tiles over
128 pixels wide or 170 high (`wang16`: 256 each way); `locked` when a `serve` holds the document to
replace: stop that `serve` first. A preview that can't be written is `io`. That is tried before the sheet is made, so
there is none then either.

### Masks [done]

`--mask %head` limits a call to the pixels inside the region `head`.
`--mask body` (a layer name or index) limits it to the pixels where that
layer has a non-transparent pixel in the target frame. The mask is read
when the call runs, and for a layer it is a snapshot, so a call that
writes its own mask layer is not cut short by itself.

- A mask only clips writes. Pixels outside it are never changed, a hex
  color that would only be painted outside it adds no palette entry, and
  `--region` of `replace` and `mirror` intersects with it.
- Under symmetry, mirrored pixels must be inside the mask too. Center a
  region on the axis to mask both sides (`%head`, `%torso`), or the mirrored
  half is dropped.
- `fill` treats the mask as a wall: the flood only spreads through
  masked pixels, and a seed outside the mask fills nothing.
- Only a whole `%region` or a layer is a mask; `@anchor` and `%r.center`
  are `usage` errors at parse time. A missing name is `unknown_region` or
  `unknown_layer`, naming `mask`.


### Parts, regions, anchors [done]

```
pxo part save <name> <rect|%region> [--layer L]      capture pixels as a reusable part; the rect must lie on the canvas   [done]
pxo part add <name> <<'EOF' ... EOF                  define from a letter grid of palette keys and .   [done]
pxo part import <file.pxo>:<part> [--name n] [--replace] [--add-colors]   copy a part of another document, with its anchors and data   [done]
pxo part sync <file.pxo> [--add-colors]              copy the parts again that came from that document   [done]
pxo part list | show <name> [--legend] | rm <name>   [done]
pxo region set <name> <rect> | rm <name> | list   set adds or moves; the rect must lie on the canvas   [done]
pxo anchor set <name> <x,y> [--frame n|--part p] | rm <name> [--frame n|--part p] | list   set adds or moves, or with --frame moves it in one frame; rm drops every frame's position too, or with --frame only that frame's; --part is an anchor of a part   [done]
pxo data set <on> <key=value>... | rm <on> [key...] | list   values for the game, on doc, part:<name>, region:<name>, anchor:<name> or part:<name>/<anchor>   [done]
```

`part list` prints `eye   3x2` per part, sorted by name (`no parts` when
there are none), with `  from house.pxo:door` after a copy, and `part show` prints the part's rows as `show` does,
with the legend under `--legend`. Their `--json` forms are (each one line):

```json
{"ok":true,"parts":[{"name":"drop","size":[1,3]},{"name":"eye","size":[3,2],"from":"face.pxo:eye"}]}
{"ok":true,"name":"eye","size":[3,2],"rows":["ow.","oob"],"legend":{".":{"name":"transparent","color":"#00000000"},"b":{"name":"blue","color":"#3b5dc9"},"o":{"name":"ink","color":"#1a1c2c"},"w":{"name":"white","color":"#f4f4f4"}}}
```

`from` is left out for a part that is no copy. `part show`'s `legend` holds every key in `rows`, as in `show`. A part that
doesn't exist is `unknown_part`, with a "did you mean" hint when a name is
close.

`region list` prints `head  2,1 8,8` per region and `anchor list` prints
`eye_l  4,4` per anchor, sorted by name, with `  frame 1: 5,4` for each
frame that moves the anchor (`no regions` and `no anchors` when there are
none). Their `--json` forms are (each one line):

```json
{"ok":true,"regions":[{"name":"head","rect":[2,1,8,8]},{"name":"jaw","rect":[2,5,8,4]}]}
{"ok":true,"anchors":[{"name":"eye_l","at":[4,4],"frames":[{"frame":1,"at":[5,4]}]},{"name":"mouth","at":[6,6]}]}
```

`frames` is left out for an anchor that no frame moves. `anchor set
--frame` needs the anchor to exist (`unknown_anchor`), and `anchor rm --frame`
the frame to have its own position for it (`unknown_anchor`, naming `frame`).
A missing frame is `unknown_frame`. With `--part`, a part that doesn't exist is `unknown_part`, `--frame` is `usage`,
and `anchor list` adds those anchors as `lamp/flame  3,1`, in JSON as `"parts":[{"name":"lamp","anchors":[{"name":"flame","at":[3,1]}]}]`, left out when no part has any. The commands are in the `markers` group.

`data list` prints `anchor:flame  anim="flicker" radius=24` for each thing that has data (`no data` when nothing has), and with `--json`:

```json
{"ok":true,"data":[{"on":"anchor:flame","values":{"anim":"flicker","radius":24}}]}
```

`data set` and `data rm` on something that isn't there are `unknown_part`,
`unknown_region` or `unknown_anchor`, naming `on`. A bad pair, or a key to remove that isn't there, is `usage`.

### Style effects

```
pxo outline [--color ink|auto] [--outer|--inner] [--corners] [--selective] [--light L] [--no-region-lights] [--to-layer L2] [--each]   [done]
pxo shade [--light L] [--style hard|soft|rim] [--strength 1] [--region-light %r=L,...|--no-region-lights] [--occluder %r,...] [--shadow 2]   [done]
pxo highlight [--light L] [--no-region-lights]     specular pixels on the edges facing the light   [done]
pxo aa     one in-between pixel per step of a jagged edge   [done]
```

`L` is a [light direction](drawing.md#light-done). `outline`, `shade`,
`highlight` and `aa` take `--layer`, `--frame` and `--mask`, and no symmetry. `usage`
errors: `--inner` with `--outer`, `--light` or `--no-region-lights` without
`--selective`, `--region-light` with `--no-region-lights`, `--each`
with `--layer` or `--to-layer`, `--to-layer` naming the source layer,
`--shadow` without `--occluder`, a bad light, a `--strength` that is not
above 0 and at most 4, and a `--region-light` or `--occluder` value that is
not written `%region`. A missing region is `unknown_region`, naming the flag.
`shade` remembers its region lights for later calls of all three,
`--no-region-lights` leaves them out of one call, and
`--region-light none` forgets them ([drawing.md](drawing.md#light-done)).

Details are in [drawing.md](drawing.md).

### Layers and frames [done]

```
pxo layer add <name> [--below L|--above L]   new empty layer, on top by default   [done]
pxo layer rm <layer>                         remove a layer with its pixels   [done]
pxo layer rename <layer> <new>               [done]
pxo layer mv <layer> <index>                 move to a stacking index, 0 is the bottom   [done]
pxo layer import <image|-> <name> [--reference] [--at x,y] [--palette doc|keep|quantize:16|<palette>]
          [--pixelate 32x32|--detect-scale] [--frames] [--opacity n] [--below L|--above L]   an image as a new layer   [done]
pxo layer reference <layer> [on|off]         a picture to draw over: locked, left out of exports and lint   [done]
pxo layer dup <layer> [<name>]               copy just above the original, default name <layer>_copy   [done]
pxo layer use <layer>                        make it the active layer   [done]
pxo layer hide|show|lock|unlock <layer>      [done]
pxo layer opacity <layer> <0-255>            [done]
pxo layer blend <layer> <normal|multiply|add|screen>   [done]
pxo layer solo <layer> | unsolo              show only this layer in watch (viewer setting)   [done]
pxo layer merge <upper> [--into <lower>]     paint a layer onto the one below (or --into), then remove it   [done]
pxo layer flatten                            bake the visible layers of every frame into one layer   [done]
pxo cel link <layer> <frames> <from>         share one frame's pixels across frames (N, a-b, tag:<name> or all)   [done]
pxo cel unlink <layer> <frames>              give linked cels their own pixels   [done]
pxo frame add [--after n] [--dup]            new empty frame, at the end by default; --dup copies the frame it follows   [done]
pxo frame rm <n> | mv <n> <to> | use <n>     [done]
pxo frame duration <n> <ms>                  1..60000   [done]
pxo frame shift-layer <layer>... <dx,dy> [--frames 2-3] [--move-markers]   move layers in some frames only   [done]
pxo tween <layer>... <dx,dy> [--frames 0-4] [--ease linear|in|out|in-out] [--move-markers]   move layers along a line over frames   [done]
pxo anim bob <layer>... [--by 0,-1] [--frames 0-3] [--move-markers]   up and back down, as a loop   [done]
pxo anim breathe <layer>... [--frames 0-3] [--split-row 18] [--move-markers]   the upper part sinks a pixel and comes back   [done]
pxo anim blink <part> <at>... [--frames 3] [--layer L] [--align tl|c|bc]   closed eyes in some frames   [done]
pxo tag add <name> <from>-<to> [--dir forward|reverse|pingpong]   [done]
pxo tag rm <name> | list                     [done]
pxo onion <on|off> [--before 1 --after 1]          viewer setting stored in doc meta   [done]
```

`layer solo`, `layer unsolo` and `onion` are **[done]** and are viewer
settings: they are stored in `[meta]`, are logged like any step but are not
undo targets, and only `watch` uses them (`render`, `export`, `show` and the rest ignore them). `onion on`
ghosts `--before` and `--after` frames (0..8, default 1 each, not both 0);
`onion off` clears both. Renaming the soloed layer keeps it soloed, and
removing it clears the solo.

`layer flatten` is **[done]**: it paints each frame's composite, as `export`
draws it, on the bottom layer and removes the others (hidden ones too). Colors
the palette lacks, from translucent or blended layers, become auto entries
(`palette_full` when there is no free key); any locked layer is
`layer_locked`. Blend modes are drawn by `render` and `export`.

`cel link` and `layer merge` are **[done]**. A linked cel shows the
pixels of the same layer's cel in another frame, for layers that don't change
across an animation; drawing on any of the linked frames draws on the shared
pixels, and `cel unlink` first gives a frame its own copy. `cel link` takes
the pixels of `<from>` (it must have some, `usage` otherwise) and replaces
what the target frames held; a locked layer is `layer_locked`, and a frame
that other frames show is `in_use` unless they are linked too. `layer merge`
needs a visible, fully opaque, `normal` upper layer (`usage` otherwise: a
translucent layer has no palette colors to merge, which `flatten` will bake
in), and neither layer locked (`layer_locked`); the bottom layer needs
`--into`. Layer and frame steps that move linked cels give those cels pixels
of their own, so the picture stays the same, and undo brings the links back.
A step that leaves the shared cel empty (`clear`, `erase`, `shift`, `crop`,
...) unlinks the cels that showed it, so they don't pick up what is drawn on
it next; undo brings those links back too.

The `frame` and `tag` commands are **[done]** too. `<n>` is a frame
index or `tag:<name>`. `frame add` puts the frame after `--after` (default
the last one), and `--dup` also copies its duration and anchors. `rm`, `mv`
and `add` renumber the frames: the tags move with them (a tag covers the new
positions of its old frames, so a frame added inside a tag joins it, and a
tag whose frames are all gone is removed), and so do the active frame and a
script's target frame. `rm` of a frame that a locked layer has pixels in is
`layer_locked`, `rm` of the last frame `in_use`, an unknown frame or tag
`unknown_frame`, a bad duration `usage`. Tag names are unique
(`already_exists`), a bad range is `usage`, and a range past the last frame
`unknown_frame`. Frame steps can't be undone while a later frame step stands.

`frame shift-layer`, `tween` and `anim` are the
[animation helpers](drawing.md#animation-helpers-done). In a `<frames>` argument
and in `--frames`, `tag:<name>` is every frame of the tag; where one frame is
needed it is the first.

The `layer` commands are **[done]**. `<layer>` is a name or an
index (bottom is 0), like `@set layer=`. They are ops, so they work in
`run` scripts, where `layer use` moves the target for the lines after it.
The commands that only set a property (`use`, `hide`, `show`, `lock`,
`unlock`, `opacity`, `blend`, `reference`, `rename`) change the document header. `rm`,
`mv`, `dup` and `add --below/--above` renumber the layers, and undo
restores them, pixels included. Errors: `unknown_layer` (a name or index
that doesn't exist), `already_exists` (a taken name), `layer_locked` (`rm`
of a locked layer), `in_use` (`rm` of the last layer), `out_of_bounds` (`mv` to a bad index) and `usage`
(a bad name, an opacity outside 0..255, `--below` with `--above`). Lock
guards pixels only: a locked layer can still be renamed, moved,
made translucent or hidden.

### Observation (non-mutating)

```
pxo show [--grid] [--rulers] [--legend] [--full]   grid of palette keys   [done]
         [--region rect|%r] [done]  [--ansi [--bg checker|dark|light] [--zoom 1-8]] [done]  [--layer L|--composite] [--frame n] [done]
pxo get <x,y>                                        key, color and name at a pixel   [done]
         [--layer L|--composite] [--frame n] [done]
pxo stats [--layer L|--composite] [--frame n]  filled count, coverage, bbox, color counts   [done]
pxo diff [<rev>|<checkpoint>|<file>] [--grid] [--layer L|--composite] [--frame n]   what changed since then   [done]
pxo look [-o file.png] [--zoom 8] [--frame n|tag:name] [--critique] [--variants] [--on color|image] [--at x,y] [--no-labels]   preview sheet for multimodal agents   [done]
pxo lint [--rule r,r] [--fail-on warn] [--layer L|--composite] [--frame n|tag:name|--all-frames] [--region rect|%r] [--limit 10]   see lint.md   [done]
pxo lint fix [--rule r,r] [--layer L] [--frame n|tag:name|--all-frames] [--mask %r|layer]   repairs the target cel and palette   [done]
pxo lint config set <key> <value> | reset <key> | disable <rule,...> | enable <rule,...>   the document's lint settings, see lint.md   [done]
```

`show`, `get` and `stats` read the target cel, the one drawing commands
write: the active layer and frame, unless `--layer`, `--composite`
or `--frame` choose another. On the document drawn
in [agent-workflow.md](agent-workflow.md#grid-read-letting-text-only-agents-see-done),
the `--json` forms are (each one line):

```json
{"ok":true,"origin":[0,0],"rows":["..oooooooo..","..o.r....o..","..o....w.o..","..oooooooo.."],"legend":{".":{"name":"transparent","color":"#00000000"},"o":{"name":"ink","color":"#1a1c2c"},"r":{"name":"red","color":"#b13e53"},"w":{"name":"white","color":"#f4f4f4"}}}
{"ok":true,"at":[4,1],"key":"r","name":"red","color":"#b13e53"}
{"ok":true,"size":[12,4],"filled":22,"coverage":0.4583,"bbox":[2,0,8,4],"colors":[{"key":"o","name":"ink","color":"#1a1c2c","count":20},{"key":"r","name":"red","color":"#b13e53","count":1},{"key":"w","name":"white","color":"#f4f4f4","count":1}]}
```

`look` [done] writes the [preview sheet](agent-workflow.md#look-letting-multimodal-agents-see-done)
to `.pixopher/look.png`, or to `-o`, which must end in `.png`, and prints
that path. It changes no document, but remembers the rev it showed in
`.pixopher/state`, so that the next look can ring what changed since.
`--zoom` is 1 to 64 (default 8), and `--frame` is an index or `tag:<name>`
(default: the active frame). Its `--json` form is one line:

```json
{"ok":true,"path":".pixopher/look.png","rev":25,"frame":0,"size":[248,184],"zoom":8,"since":22,"changed":5,"compared":{"rev":22,"frame":0},"changed_frames":[0,1,2,3],"tiles":[{"name":"dark","rect":[8,18,64,64]},{"name":"light","rect":[80,18,64,64]},{"name":"grid","rect":[152,18,64,64]},{"name":"1x","rect":[224,18,8,8]},{"name":"2x","rect":[224,44,16,16]},{"name":"silhouette","rect":[8,100,64,64]},{"name":"changes","rect":[80,100,64,64]},{"name":"frames","rect":[152,110,88,66]}],"warnings":[]}
```

`size` is the sheet's, `zoom` the one used for the large tiles, and `rect` is
`[x,y,w,h]` on the sheet: the art only, without the label above it (the
`frames` rect starts at the first row of frames, below its numbers). `since` (the rev of the last look) and `changed`
(canvas pixels that differ from it) are left out when there is nothing to
compare with, and `warnings` says why. For a frame that the last look didn't
have, `changed` counts what differs from the frame before it. `compared` is the
frame it counts against and the rev that frame is of: the last look's, or this
document's for a new frame. A new frame 0 has none before it, so it is compared
with the last look's frame 0. `changed_frames` lists **every** frame that looks different
than at the last look, whichever one is shown large, and those that look didn't have. It is `[]` when
none does. `compared` and `changed_frames` are left out with `changed`. `warnings` also says when an explicit
`--zoom` had to be lowered, when the sheet is over 1024 px, when `--variants`
finds no variant, and when this look couldn't be recorded. Without `--json` the warnings go to stderr. Errors: `usage` (`--zoom` out of
range), `unsupported_format` (`-o` not a `.png`) and `unknown_frame`.

`--variants` [done] adds a tile per variant, named `variant:<name>`, below the
others.

`--on` [done] adds two tiles, `on:1x` and `on:2x`, with the art on a background of your
choice and some of that background around it, which is in their `rect` too. The value is a
solid color in any color syntax, or the path of an image (PNG, GIF, JPEG or WebP; of an
animation the first frame). More than two characters with a dot or a slash in them are a path.
- An image at least as large as the canvas is a scene: the canvas must be inside it, in the
  middle or with its top left corner at `--at`. The tiles end where the scene ends.
- An image that is smaller in width or height repeats, as ground does. The canvas starts at
  0,0 of it, or at `--at`, which can be any point.

`--at` is `x,y` in the image, so an anchor or region of the drawing is a `usage` error.

What is see-through in the image shows mid gray. Errors: `usage` (a see-through color, `--at`
without an image), `out_of_bounds` (`--at` puts the canvas outside the scene), `unknown_color`,
`invalid_color`, `io` and `unsupported_format` (not an image).

In [tile mode](drawing.md#tile-mode-done) [done] the sheet has one more tile, named
`repeat`: the canvas three times in each direction it repeats.

`--no-labels` [done] leaves out the tile labels and frame numbers, which are
on by default (see [agent-workflow.md](agent-workflow.md#look-letting-multimodal-agents-see-done)),
and gives the sheet of pixels only, with the tiles where they are without
labels.

`--critique` [done] adds what `lint --frame n` reports for the frame shown
large, and boxes the findings that have a position on the grid tile.
`--json` gets two more keys, `findings` and `counts`, with the shapes of
[`lint --json`](lint.md), `omitted` when a rule has more than 10 findings (the
sheet has a box for each one all the same), and `disabled` when rules are switched off;
`findings` is `[]` when there are none, and all
are left out without the flag. Without `--json`, the findings follow the
path on stdout, in `lint`'s human form (`no findings` when clean). The exit
code is 0 whatever it finds; `lint --fail-on` is the command that fails.

`show --region` prints only that rect, clipped to the canvas (a rect off
the canvas is `out_of_bounds`), instead of cropping to the content.

`show --ansi` [done] prints the composite of the target frame as truecolor
half-block text (two pixels per cell, the encoder `watch` uses), one line per
row of cells, each ending with a reset. It works without a terminal, so an
agent or a CI log can see color, and `NO_COLOR` does not strip it.
`--bg` is what shows through transparent pixels (`checker`, the default,
`dark` or `light`), `--zoom 1..8` is the columns per pixel (default 1), and
`--region` and the crop of canvases over 64 px to their content (`--full`
turns it off) apply as for the grid. It can't be combined with `--grid`,
`--rulers` or `--legend`, and `--bg` and `--zoom` need `--ansi` (`usage`). No tiling: a row is as wide as the canvas times the zoom. Its `--json`
form is one line, with the rows as strings that hold the escape sequences:

```json
{"ok":true,"origin":[0,0],"size":[8,6],"zoom":1,"ansi":["\u001b[38;2;153;153;153m...\u001b[0m","..."]}
```
`show`'s `origin` is the canvas position of the first key of `rows`, and
its `legend` holds every key in `rows`; `--rulers` and `--legend` only
change the human form. `stats` counts non-transparent pixels in `filled`,
rounds `coverage` (`filled / (w*h)`) to 4 decimals, leaves out `bbox` when
nothing is filled, and lists the used colors in palette order. `get` prints
`r  #b13e53  red` without `--json`, and `stats` prints:

```
size     12x4
filled   22 of 48 px (45.83%)
bbox     2,0 8,4
colors   3
  20  o  #1a1c2c  ink
   1  r  #b13e53  red
   1  w  #f4f4f4  white
```

`--layer <name|index>` reads that layer's cel even when it is hidden;
`--composite` reads the composite of the visible layers without references, as `export` draws it
(blend modes and opacity included), and `--frame <n|tag:name>` picks the
frame; they can't be combined with each other (`--layer` with `--composite`
is `usage`). With `--composite`, a pixel whose color is not exactly a palette
color shows as `+` (as many characters as the key width), with `+ blended` in
the legend. `get` then gives its color without a key or name, and `stats`
counts these pixels as `blended`, part of `filled`, and leaves them out of
`colors`. `show --ansi` with `--layer` draws that layer alone.
`fill --sample composite` decides the area to fill from the composite
instead of the target layer, so the paint covers what the eye sees as one
area; the paint still goes on the target layer.

`diff` [done] compares the document with an earlier state of itself, or with
another file, and says what changed. The base is a rev (digits only: it
is rebuilt from the history log, so a document with no log can only be
compared with a file), the name of a [checkpoint](#history-m1-m7), a `.pxo`
file, or, with no argument, the state before
the latest transaction (a whole `run` counts once, and so does an `undo`).
A checkpoint wins over a file of the same name, except that a name ending in
`.pxo` means the file when it exists.
The document is the usual one (`-f`, `PIXOPHER_FILE`, the fallbacks); a lone
`.pxo` argument is always the base, and `pxo diff cur.pxo old.pxo` names both.
It compares one view by color, not palette index, so a reordered palette or
another file's keys are no change: the target cel unless `--layer` or
`--composite` say otherwise, of the active frame or `--frame`, with layers
matched by name and frames by index. A canvas of another size compares over the
larger one. `--json` is one line:

```json
{"ok":true,"from":"rev 12","to":"rev 13","frame":0,"layer":"body","changed":3,"bbox":[0,0,7,2],"cells":[{"x":0,"y":0,"before":".","after":"o"}],"cels":[{"layer":"body","frame":0,"changed":3}],"header":["palette +k skin #ffcc99"]}
```

`from` is `rev <n>`, for a checkpoint too, or the file path as given, and `to` is the document's rev.
`changed` and `bbox` are for the view compared (`bbox` is left out when
nothing changed, and so is `layer` for the composite). `cells` lists the first
64 changed pixels by row, with the palette key of the base and of the document
for each (a color with no entry shows as `#rrggbb[aa]`), and `more` counts the
rest (left out when there are none). `cels` lists every cel of every layer and frame that differs, with its
count, so a change off the compared view is not missed, and `header` lists
changes outside the pixels, one line each (size, frames and durations, layers,
palette entries, tags, ramps, regions, anchors, parts, variants, the light,
symmetry, lint settings). `--grid` keeps `cells`, which have both keys of a pixel
where a row only has the new one, and adds `origin` and `rows`: the bbox with each changed
pixel as the document's key and spaces for the rest, and the human form draws
it with a legend. Errors: `out_of_bounds` (a rev above the document's),
`no_history` (the log can't reach the rev, or there is none), `no_file` (a
base that is neither a checkpoint nor a file that exists; the hint lists the
checkpoints) and `unknown_layer` or `unknown_frame`, as for
`show`.

### Describing itself [done]

```
pxo schema [command...] [--json]      what commands take, as JSON   [done]
pxo guide [topic] [--install <dir>]   the agent manual, or a topic: scripts, palettes, shading, animation   [done]
pxo help [command]                    the full reference page of one command   [done]
pxo docs --markdown <dir>             that page for every command, the guide, an index and llms.txt   [done]
```

These commands read no document, so they work in any directory. They are
generated from the specs of the ops and of the commands outside the registry
that have one: `undo`, `redo`, `log`, `checkpoint`, `restore`, `replay`,
`run`, `look` and `export`.

**`schema`** prints one object. `--json` puts it on one line, and without it
the same JSON is indented. Wrapped here, `pxo schema rect --json` is:

```json
{"ok": true,
 "types": {"color": "a palette key (o), ...", "rect": "top-left and size ...", "...": "..."},
 "common": {"change": [{"name": "message", "type": "string", "flag": true, "short": "m", "help": "..."}]},
 "commands": [{"name": "rect", "group": "draw", "kind": "change", "script": true,
   "summary": "Draw a filled rectangle, ...", "usage": "pxo rect <rect> <color>",
   "args": [{"name": "rect", "type": "rect", "flag": false, "required": true},
            {"name": "color", "type": "color", "flag": false, "required": true},
            {"name": "outline", "type": "bool", "flag": true, "help": "draw only the 1-px border"}],
   "common": "change", "examples": ["pxo rect 2,2 12,8 skin"]}]}
```

- `kind` is `change` (an op that changes the document), `read` (one that
  only looks), `create` (`new`) or `command` (not an op). `script` says
  whether it can be a line of a `run` script.
- `args` lists the positionals in order and then the flags. It is a list
  because a positional and a flag can share a name (`export <out>` and
  `--out`). `required`, `repeat`, `min`, `default`, `short`, `enum`,
  `words` and `help` are left out when they don't apply. Neighboring
  arguments with `repeat` repeat together, and `min` is the least number of
  times. `enum` holds every allowed value, and `words` holds words allowed
  besides the type's own values (`crop auto`).
- `common` names a set of flags, listed once at the top. `types` explains
  the syntax of each type. Both hold only what the listed commands use.
- Names choose commands. A two-word name may be quoted or not, and the first
  word of a group (`layer`) gives all of it, unless it is a command itself
  (`lint`). An unknown name is `usage`, with a "did you mean" hint.

**`guide`** prints Markdown. Its `--json` form is
`{"ok":true,"text":"...","topics":["scripts",...]}`, with `"topic"` when one
was asked for. An unknown topic is `usage`. `--install <dir>` writes the
guide to `pixopher.md` in a directory that exists and prints
`wrote <path>`, or `{"ok":true,"path":"..."}`. It takes no topic.

**`help <command>`** prints the reference page; `--help` stays short. For a
group (`help layer`) it lists the group's commands with their arguments. For
commands without a page (`use`, `serve`, `watch`, ...) both print the same. An unknown command is `usage`.

**`docs --markdown <dir>`** makes the directory when it is missing and
prints `wrote <n> files to <dir>`, or
`{"ok":true,"dir":"...","files":["README.md",...]}`. The pages hold no
version or date. They are committed in [reference/](reference/README.md),
where a test compares them with the code, and published with GitHub Pages.

`docs` and `guide --install` replace only files that hold pixopher's
"generated by" marker. Any other file at one of the paths is `file_exists`,
and then nothing is written. `docs` deletes nothing, so a page of a command
that is gone stays until someone removes it.

### Batch

```
pxo run [<script>|-] [-m msg] [--continue-on-error] [--pace 40ms]   [done]
```

`run` takes the common flags of mutating commands. With no script, or `-`,
it reads stdin. `-m` captions the steps that have no `--- message` of their
own. `--pace` takes `0` to `10s` and only has an effect with
[`serve`](#serve-done). The result is one line for the whole run,
like any mutating command; with `--continue-on-error`, each skipped line adds
a warning.
Details are in [agent-workflow.md](agent-workflow.md#batch-scripts-done).

### History [M1, M7]

```
pxo undo [n] [--step] [--any] [--force] | redo [n] [--step] [--force]   own last n transactions (a whole `run`), or n steps with --step; --any: anyone's   [done]
pxo log [--limit 20] [-f file] [--json]          0 shows all   [done]
pxo checkpoint <name> | restore <name|rev>       [done]
pxo replay [--from rev] [--to rev] [--speed 2x] [--mode m]   [done]
```

`undo` and `redo` also take the common flags of mutating commands (`-f`,
`-m`, `--as`, `--expect-rev`, `--dry-run`, `--json`). They read
the document's effective history: entries above the document's rev,
or abandoned after a rollback, are ignored with a warning. Each reverted or
re-applied entry is checked against the document first, with the entries
before it in the same run counted as undone or redone, so `undo 3` is checked
like three single `undo`s, and writes nothing when one is refused. The
checks, and which of them `--force` can override, are listed under
[Undo and redo rules](#undo-and-redo-rules).
Nothing to undo or redo is `no_history`; when someone else made a change that
could be undone, the hint of `undo` names the latest one and its author. `redo` brings back what the same
author undid, until that author draws again. The result adds the entries
acted on, in order:

```json
{"ok": true, "rev": 15, "changed": 24, "bbox": [6, 1, 4, 3], "undone": [{"rev": 13, "tx": "t_0012"}, {"rev": 12, "tx": "t_0012"}], "warnings": []}
```

(`"redone"` for `redo`); the human line is
`ok rev 15  +24px  bbox 6,1 4,3  undid t_0012`. An `undo_conflict` from
later changes has `details` in its error. Each pixel is
`[layer, frame, x, y]`, with layer and frame as indices:

```json
{"ok": false, "error": {"code": "undo_conflict", "message": "undoing rev 2 (t_0002) would overwrite later changes to 1 pixel", "hint": "they were changed by t_0003; pass --force to undo anyway", "details": {"target": 2, "count": 1, "pixels": [[0, 0, 1, 1]], "txs": ["t_0003"]}}}
```

`log` shows the effective history newest first, one line per entry
(`rev 3  t_0003  cli  2026-11-25T09:00:00Z  px 2,2 ink  -m 'the eyes'`).
Control characters are shown as escapes such as `\x1b`. When an entry is missing in the
middle, a warning names the oldest rev that can still be restored.
With `--json`:

```json
{"ok": true, "rev": 4, "entries": [{"rev": 4, "tx": "t_0004", "ts": "2026-11-25T09:00:00Z", "author": "cli", "kind": "undo", "target": 3, "ops": [], "bbox": [0, 7, 8, 1]}, {"rev": 3, "tx": "t_0003", "ts": "2026-11-25T09:00:00Z", "author": "bot", "ops": ["line 0,7 7,7 #38b764"], "bbox": [0, 7, 8, 1], "undone": true}], "warnings": []}
```

`replay` plays the history in the terminal viewer; see
[live-view.md](live-view.md#replay-and-timelapse-done). A bad
`--speed` is `usage`, a `--from` or `--to` outside `0..rev` is
`out_of_bounds`, a `--from` the log can't reach is `no_history`, and it
needs a terminal like `watch`.

`checkpoint <name>` names the document as it is. It writes an entry
of its own, `"kind": "checkpoint"` with `"name"`, that takes a rev and changes
nothing else; undo and redo skip it, and it doesn't clear a redo stack. A
name is 1 to 64 printable characters with no space at either end, and not only
digits (so `restore 12` is always a rev); anything else is `usage`, and so is
an author that is not UTF-8. A name
used before moves to the new rev, with a warning. The result adds
`"checkpoint": "<name>"`, and the human line ends in `  checkpoint '<name>'`.

`restore <name|rev>` brings the document back to a rev, or to the rev of the
newest checkpoint with that name, rebuilt from the log's deltas. It is
one normal entry, logged as `restore 12`, so `undo` takes it back like any
step; the view settings (active layer and frame, solo, onion) stay as they
are, falling back as in [Undo and redo rules](#undo-and-redo-rules) when
they name a layer or frame that rev lacks. A
restore that changes nothing writes nothing. A rev above the document's is
`out_of_bounds`, and an unknown name, or a rev the log can't reach, is
`no_history`, both with `"arg": "to"`. Both take the common flags of mutating
commands. The result adds the rev restored:

```json
{"ok": true, "rev": 7, "changed": 2, "bbox": [1, 1, 4, 1], "restored": 2, "warnings": []}
```

and the human line is `ok rev 7  +2px  bbox 1,1 4,1  restored rev 2`. `log`
shows a checkpoint as `checkpoint 'before eyes'`, and `--json` gives its
`kind` and `name`.

### Undo and redo rules

One place for what `undo` and `redo` pick and refuse. The reasons are in the
decisions named in each row; an older decision may say `--force` can do more
than it does now.

**What is picked**

- `undo [n]` reverts the latest `n` transactions of the current author
  (`--as`, `PIXOPHER_AUTHOR`, default `cli`); `--any` takes anyone's; `--step`
  counts entries, not transactions. A `run` is one transaction.
- Undo and redo write new entries and never rewrite the log. Undo, redo and
  checkpoint entries are never targets themselves; a `restore` is
  a normal step and is.
- `redo` re-applies what the same author undid, newest first, until that
  author draws again. Other authors' work doesn't clear it.
- A view-only transaction (`layer use`, `frame use`,
  `layer solo|unsolo`, `onion`) is skipped by `undo`, `undo --any` and the
  viewer's `u`, doesn't count in `n`, and doesn't clear the redo stack. `diff`
  with no argument skips it too. It stays in `log`. Run the command again to
  take it back. Undoing or redoing anything else leaves these settings as
  they are, unless the step itself changed one and nobody has since, and then
  gives it back; a setting that names a layer or frame that is gone falls
  back to the bottom layer, no solo, or the last frame.
- The viewer's `u` is `undo --any` and `U` is `redo`, both as author `viewer`
  and never forced.
- `undo 3` is checked as three single undos and writes nothing if one is
  refused. Fewer than `n` available is `no_history` and also writes nothing.

**What is refused** (`undo_conflict`, exit 3). Pixels are
`[layer, frame, x, y]` in `details`.

| Refused when | `--force` |
| --- | --- |
| a pixel the step wrote, or a [part of the header](#undo-and-the-header) it changed, has changed since | overrides |
| the step's deltas don't fit the canvas width, layers, frames or rows now | no |
| the result wouldn't validate (a pixel would name a palette entry that is gone) | no |
| a palette key or name the step brings back is taken, an entry it removes is still used, or pixels would go to a removed entry | no |
| a variant, pixel, ramp or part made since would [change color](#undo-and-the-header) | overrides, changes the color |
| another author's new palette entry, another order of the palette, or `palette widen` | never a conflict |
| a later layer `mv`, `rm`, `add`, `dup` or `rename` is in effect | no |
| a later frame `add`, `rm` or `mv` is in effect, or an import that added frames | no |
| cels aren't linked as the step left them | no |
| it would leave a linked cel showing an emptied one | no |
| it would link a frame over pixels drawn there since | overrides, removes them |
| it would cut pixels off after a canvas resize, or needs the canvas the step left | overrides, records the loss |
| it would drop layers or frames that hold others' pixels or links | overrides, records the loss |
| cels a restack moved differ from what the step left, or the log can't rebuild that rev | overrides |

A hand edit that changes a pixel and changes it back is not a conflict, and
entries above the document's rev or abandoned by a rollback are ignored with
a warning. `--force` never removes a conflict that would corrupt the
document, which is why most structural rows say no.

#### Undo and the header

Only the parts of the header that the step changed are compared and put back,
so a tag added after a `palette load` doesn't block its undo. The parts are:

- **each palette entry**, found by its key. The order of the palette goes back
  with a `palette load` too, unless another load has set a new one since;
- **each ramp**, **each part** and **each variant**, by name;
- **the data on each thing**. A step that made a part, region or anchor can't be undone
  while it has data from a later one, also with `--force`;
- the lint setting `allow_alpha`, and the other lint settings together;
- everything else as one: layers, frames, regions, anchors, tags, symmetry and
  lights.

What was made since and would change its colors is a conflict too:

- a variant, when the undo gives a ramp or an entry that it names to other
  colors of the drawing;
- pixels, ramps and parts with a key that the step gave to another color, as a
  `palette load` does when no key is free, or a `run` that removes an entry and
  adds another one with its key. A color that `palette set` changed
  goes back everywhere instead.

`palette widen` itself, and a load that reuses keys and changes their order,
compare the whole header.

### Live and integration

```
pxo watch [file] [--mode auto|halfblock|kitty|ascii] [--read-only] [--poll <interval>] [--no-stream]  [done]
pxo serve [files...] [--port 7777] [--open] [--read-only]  [done]
pxo mcp [--root dir]                                        [done]
```

`watch` needs a terminal on stdout (`usage` otherwise). `--mode` takes
`auto`, `halfblock`, `kitty` and `ascii`. `auto` is ascii under `NO_COLOR` or `TERM=dumb`, halfblock inside
tmux, and otherwise asks the terminal and uses kitty graphics where it
can (kitty, Ghostty) and halfblock where it can't. `--mode kitty` skips
the question; in tmux it needs `set -g allow-passthrough on`, and without it
the viewer draws halfblock and says why in the caption bar for 10 seconds.
It follows the document: when another process changes the
file or its history log, the view updates, flashes the changed pixels, and
shows the newest step in a caption bar. Keys: `+`/`-` (or `=`/`_`) zoom,
`f` or `0` fit, `hjkl` or the arrows pan, `b` background (not ascii), `q`,
`esc` or `ctrl+c` quit. `u` undoes the newest transaction by anyone and `U`
redoes what `u` undid, as author `viewer`; `--read-only` turns both off.
Some network and container mounts deliver no change events, so the view never
updates there; `--poll <interval>` also re-reads the document on that timer.
It is off by default and takes `100ms` to `1m`, or `0` for off; any
other value is a `usage` error. When `serve` serves the document, `watch` also
follows its event stream: the strokes of a command show as it draws them, and
the header says `served` ([live-view.md](live-view.md#pxo-watch-terminal-viewer-done)).
`--no-stream` follows the file only, so paced runs don't wait for this
viewer; `u`/`U` still go through the server. `watch` has no `--no-server`.

#### serve [done]

`serve` keeps documents parsed in memory and applies the changes that other
commands forward to it, until it gets an interrupt or a terminate signal.
With no files it serves the document that
[file resolution](#file-resolution-done) picks. The files must exist. It
prints where each one listens, then where the events and the web viewer are,
and stays in the foreground:

```
serving hero.pxo on unix:/run/user/1000/pixopher/3f9c1e0a7b2d4c55.sock
events on http://127.0.0.1:7777/events?token=GJ3K5Q7ZQ1M0TXH4A2EXAMPLE
viewer on http://127.0.0.1:7777/?token=GJ3K5Q7ZQ1M0TXH4A2EXAMPLE
```

With `--json`, one line for all of them:

```json
{"ok": true, "serving": [{"file": "hero.pxo", "network": "unix", "address": "/run/user/1000/pixopher/3f9c1e0a7b2d4c55.sock"}], "events": "http://127.0.0.1:7777/events?token=GJ3K5Q7ZQ1M0TXH4A2EXAMPLE", "viewer": "http://127.0.0.1:7777/?token=GJ3K5Q7ZQ1M0TXH4A2EXAMPLE"}
```

`network` is `unix`, or `tcp` where a Unix socket can't be used. `events` is
the [event stream](live-view.md#the-servers-event-stream-done) viewers
subscribe to, and `viewer` is the [web viewer](live-view.md#pxo-serve-web-viewer-done),
both on `127.0.0.1` with the token of this run.

| Flag | Meaning |
| --- | --- |
| `--port n` | the viewer's port, default 7777. When the default is busy a free port is used; a busy port named here is an `io` error. `0` picks a free one. Outside 0..65535 is a `usage` error |
| `--open` | open the viewer in the default browser (a browser that won't start is a warning) |
| `--read-only` | the viewer's undo and redo are refused |

- **Nothing changes for the commands.** A mutating command, `new`, `run`,
  `undo` and `redo` find the server by themselves and print, exit and write
  exactly what they would without it. Reading commands read the file.
- **The server holds each file's lock**, so `--no-server` on a served file
  fails with `locked`, and so does a second `serve` of it.
- **Edits from outside are kept**: before each change the server compares the
  file with its parsed copy and reads it again if they differ. Viewers are
  told to reload as soon as the file changes.
- **`run --pace`** waits after each call only while a viewer is subscribed to
  the document. The run holds the server's turn for that document meanwhile,
  so other changes to it wait. The waits of one run add up to at most 2
  minutes: the wait that reaches the cap is cut short, and the rest of the
  run goes at full speed, its calls still shown to viewers. The run prints
  nothing about it, so its output is the same with and without a server;
  `serve` prints `warning: a paced run of <file> reached 2 minutes of
  waits, so the rest of it goes at full speed` on its stderr.
- **`server_unavailable`** (exit 4) means a server answered and the command
  could not finish with it: the two are different builds of `pxo` (restart
  `serve`), or the connection broke. In the second case the change may or may
  not be written, so check `pxo log` before running it again. A server that
  is gone is not an error: the command runs in direct mode.

#### mcp [done]

`mcp` is the server that agent applications start to draw through tools
instead of commands. It speaks the Model Context Protocol on stdin and
stdout, so it prints nothing else there, and ends with exit 0 when stdin ends
or on an interrupt. `--root` (default: the working directory) is where all
files must be. A root that doesn't exist or isn't a directory is `io`, and
starting in the root of the file system without `--root` is `usage`. The tools
are in [agent-workflow.md](agent-workflow.md#mcp-server-done).

### Import and export [M1, M4, M9]

```
pxo export [doc.pxo] <out.(png|svg|gif|json|jpg|webp|ico)> [--scale 4] [--rgba] [--frame n|--tag idle|--all-frames]
           [--layer L|--composite|--each-layer] [--include-hidden] [--format f] [--out template]
           [--sheet grid|row|col|packed --cols 8 --pack frames|regions|parts --padding 1 --atlas out.json [--atlas-format aseprite|aseprite-array]]
           [--loop n] [--css-vars]                                    [done, M4]
           [--variant v|--variants all|a,b]                           [done, M6]
           [--bg color] [--quality 95] [--sizes 16,32,48 [--resample nearest]]   [done, M9]
pxo export <doc.pxo>... --out <template> ...                       [done, M4]
pxo export --timelapse out.gif [--fps 12] [--from rev] [--to rev] [--per-tx|--per-pixel] [--captions]
           [--duration 20s] [--hold-last 2s] [--frame n] [--scale n] [--loop n]   [done, M7]
pxo export [doc.pxo] - --format png ...                            to stdout   [done]
pxo import <image|-> <new.pxo> [--palette keep|quantize:16|<palette>] [--pixelate 32x32|--detect-scale]
           [--frames|--sheet 8x1] [--ramps auto] [--force]            [done, M9]
```

`export` is **[done]** for PNG and, since M4, for GIF, sprite
sheets with `--atlas`, SVG and JSON, with `--frame`, `--tag`, `--all-frames`,
`--layer`, `--each-layer`, `--include-hidden`, `--format`, `--loop`,
`--css-vars`, the path placeholders and several documents with `--out`
`--variant` and `--variants` (M6), and since M9 for JPEG (`.jpg` or `.jpeg`),
lossless WebP and ICO, with `--bg`, `--quality`, `--sizes` and `--resample`
(see [export-import.md](export-import.md)). Options that don't go with the
format, such as `--loop` on a png or `--scale` on a json, are `usage`. Several
documents without `--out` are `usage`, and an error about one of several
documents starts with its path. `--format jpeg` is `jpg`.
With `--json`:

```json
{"ok": true, "written": ["out/hero@8x.png"], "warnings": []}
```

Without `--json` it prints each written path on its own line (the atlas of a
sheet after its image). Any other extension is `unsupported_format`, and so
is an output or atlas that ends in `.pxo`, `.pxo.log` or `.pxo.lock`, whatever
`--format` says: an export never replaces a document.

An output of `-` is stdout **[done]**, which then gets the bytes of the file and nothing else;
warnings go to stderr. The format comes from `--format`, and `./-` is a file
of that name. These are `usage`: `-` without `--format`, with `--json` (its answer needs
stdout too), with `--atlas`, or for an export that makes several files, and a
format other than svg and json when stdout is a terminal.

`--scale` is 1 to 64, and an image side over 8192 px is `too_large`. A GIF
with more than 255 colors is `too_large` too. `warnings` has what the
format could not keep, such as GIF delays rounded to 10 ms, and is never empty
for a JPEG.

Details are in [export-import.md](export-import.md), and those of `import` and
`layer import` in [its section on import](export-import.md#import-done).

`export --timelapse` writes the document's history as a GIF; what it shows
is in [live-view.md](live-view.md#replay-and-timelapse-done). It takes
one document and a `.gif` output. Its own flags without `--timelapse` are
`usage`, and so are the export flags it has no use for (`--tag`,
`--all-frames`, `--layer`, `--each-layer`, `--include-hidden`, `--variant`,
`--variants`, `--sheet` and its flags, `--rgba`, `--css-vars`, `--bg`,
`--quality`, `--sizes`, `--resample`, `--out`).
`--fps` is 1 to 50, `--duration` 1s to 10m or 0, `--hold-last` 0 to 1m,
`--frame` an index. A `--from` or `--to` above the document's rev is
`out_of_bounds`, and a `--from` the log can't reach is `no_history`. The
result is the same as for any export, with a warning when the history was
sped up.

### Misc [done]

```
pxo version | help <cmd>
pxo completion <bash|zsh|fish|powershell> [--name pxo] [--no-descriptions]
```

`pxo --version` and `pxo -v` print the same line as `version`.
`version` leaves out the commit and the build date when they aren't known, as after
`go install` (`--json` has them as `none` and `unknown`). When `pxo` and `pixopher` are both
installed and the other one on `PATH` is another version, a warning says so, in `warnings`
with `--json`. It reads the version from the file and doesn't run it.

`completion` prints the script that makes a shell complete commands. A script
works for one command name: `--name` says which, and it is `pixopher` without
it. An alias of your own works too, as long as it has only letters, digits,
`-` and `_` and doesn't start with a sign; anything else is `usage`, because
the name becomes code in the script. `--no-descriptions` completes names
without their descriptions. The Homebrew, deb, rpm and AUR packages install
the scripts for both names ([packaging](packaging.md)). Completion offers
commands, flags, the values of a flag or argument that takes one of a few, and
from the document the names of layers, colors and regions.

`version` prints one line, `pixopher <version> (commit <sha>, built <date>)`.
`pxo --version` prints the same line, always as plain text, and only on the
root command (there is no `-v`). With `--json`, `version` prints
`{"ok": true, "version": "...", "commit": "...", "date": "..."}`. `use`
prints `using <file>`, or `{"ok": true, "file": "<file>"}` with `--json`,
where `<file>` is the stored path.
Release builds set the three values with
`-ldflags "-X main.version=... -X main.commit=... -X main.date=..."`. Without
ldflags, they come from the module version and VCS stamps that Go embeds in
the binary, and fall back to `dev`, `none` and `unknown`.
