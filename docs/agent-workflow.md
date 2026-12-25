# Agent workflow

This doc covers the features that make pixopher pleasant for an AI agent:
drawing a lot per call, seeing the result as text or as an image, getting
objective feedback, and narrating the process for the human watching.

## The loop pixopher is designed for

```
plan  →  block in (batch)  →  look / show --grid  →  lint  →  refine (batch)  →  ...  →  export
```

Every step is one command and returns compact output. `--json` everywhere
lets agents parse results reliably.

## Batch scripts [done]

`pxo run [script|-]` applies many ops as **one transaction**, so one
`undo` reverts the whole run (`undo --step` reverts only the last step).

```sh
pxo run -m "draw the cork and neck" <<'EOF'
# comments start with #
rect 6,1 4,2 cork
rect 6,3 4,1 cork_dark
line 5,3 5,5 ink
line 10,3 10,5 ink
EOF
```

Syntax **[done]**:

- One op per line, using the same words as the CLI without the `pxo` prefix.
  Only ops that change the document can run; `show`, `new`, `undo` and
  the like are errors. For a command, such as `look`, `export` or `tileset
  autotile`, the hint says what to run outside the script: that command, or over
  MCP the tool.
- A comment is `#` at the start of a line, or `#` followed by a space or the
  end of the line. `#` followed directly by hex digits (`#ff8800`) is a
  color, so hex colors need no quoting in scripts.
- Quoting follows shell rules (`"..."`, `'...'`) for args with spaces.
- `--- <message>` starts a new **step** inside the same run. Each step gets
  its own caption in the live viewer and its own history entry and rev. All
  of a run's steps share one `tx` id. Steps without a message of their own
  (the lines before the first `---`, or a bare `---`) take the `-m`
  caption. The whole run rolls back if any line fails, and nothing is
  written.
- `@set layer=shine frame=2` changes the target for the following lines,
  across steps, until the next `@set`. Layers are named or numbered, and
  frames are numbered from 0 (`tag:<name>` for a tag).
- Heredoc blocks for grids are allowed inside scripts. A line that ends
  in a bare `<<` starts the block, and a line that is `>>` ends it; every
  line between is a row, even one that looks like `---` or a comment.
  The log stores the grid as one token, rows joined by commas:

  ```
  grid 4,4 <<
  ..oo..
  .oRRo.
  ..oo..
  >>
  ```

- On error, nothing is written, and the error is a `script_error` that
  names the line and the code it wraps:

  ```
  error[script_error]: line 7: unknown_color: unknown color "inc"
  hint: did you mean "ink"?
  ```

  With `--json` the error also has `"line": 7` and
  `"cause": "unknown_color"` ([cli.md](cli.md#output-done)).
- With `--continue-on-error`, a failing line is skipped and rolled back
  instead, the rest of the run lands, and each skip is a warning:
  `line 7 skipped: unknown_color: unknown color "inc" (did you mean "ink"?)`.

**Pacing for viewers** [done]: `--pace 40ms` makes the engine emit each op as a
separate live event with a delay, so the human sees strokes appear one by one
even though the agent sent them in one call. It is purely cosmetic and only
affects viewers. The file is written once at the end. It takes a running
[`serve`](cli.md#serve-done) with a viewer (the web viewer, or `watch`)
subscribed to its [events](live-view.md#event-model); otherwise `--pace` is accepted and the run
goes at full speed. The waits of one run add up to at most 2 minutes, after
which the rest of it goes at full speed and is still shown.

## Grid paint [done]

An agent "draws" a whole area by writing a letter grid. This matches how
people already hand-write sprites in code.

```sh
pxo grid 4,2 --legend "s=skin S=skin_dark" <<'EOF'
....oooooo....
..oossssssoo..
.ossSsssssssso
EOF
```

- `.` is transparent and **does not overwrite** by default. `--opaque` makes
  `.` erase.
- `_` explicitly erases (it always clears to transparent).
- `--legend` maps grid letters to colors for this call only, so an agent can
  use mnemonic letters without changing the palette keys.
- Rows must have equal length; otherwise the command fails with
  `grid_mismatch` and reports the offending row in `details.row`
  (from 1). A cell that is not a key, a legend letter, `.` or `_` fails
  with `unknown_color` (`invalid_color` for a reserved character such as
  `+`), with `details.row` and `details.col`. Nothing is painted then.
- The grid can also be one argument, rows joined by commas:
  `pxo grid 0,0 .oo.,oRRo,.oo.`. This is how it is logged.
- The grid may reach off the canvas; it is clipped.
- With `sym` on, grid paint is mirrored like every draw op, so an agent
  can write only the left half. `_` cells write nothing, so they are not
  mirrored either.

## Grid read: letting text-only agents see [done]

`pxo show` prints the canvas as palette keys (`--grid`, the default).
`--rulers` adds coordinates and `--legend` names the keys shown. After
`pxo new s.pxo --size 12x4`, `pxo rect 2,0 8,4 ink --outline` and
`pxo px 4,1 red 7,2 white`, `pxo show --rulers --legend` prints:

```
   0         1
   012345678901
0  ..oooooooo..
1  ..o.r....o..
2  ..o....w.o..
3  ..oooooooo..
legend: . transparent  o ink #1a1c2c  r red #b13e53  w white #f4f4f4
```

- It reads the cel that drawing commands write. `--region %head`
  (or a rect) crops the output to that rect, and `--layer` or `--composite` chooses the source
  [done].
- Canvases with a side over 64 px are cropped to the content bbox
  automatically (`--full` to disable), and output over 128 px wide is
  printed in 128-column tiles. Rulers always show canvas coordinates, so a
  point can be copied from cropped output into the next command.
- `--json` returns `{"ok":true,"origin":[x,y],"rows":[...],"legend":{...}}`
  whatever the other flags (see [cli.md](cli.md#observation-non-mutating)).
- `pxo get 4,1` and `pxo stats` answer targeted questions cheaply.
- `pxo diff --grid` shows only the changed cells (others as spaces), so the
  agent can check exactly what its last batch did **[done]**: with no
  argument it compares with the state before the latest transaction, and
  `pxo diff 12` or `pxo diff old.pxo` compare with a rev or a file.

## Look: letting multimodal agents see [done]

`pxo look [-o .pixopher/look.png] [--zoom 8] [--frame n|tag:name] [--critique]`
writes one **preview sheet** PNG and prints its path:

```
┌──────────────┬──────────────┬──────────────┬──────────┐
│ 8x on dark   │ 8x on light  │ 8x + grid    │ 1x       │
│              │              │              │ 2x       │
├──────────────┼──────────────┼──────────────┴──────────┤
│ silhouette   │ changes since│ frames strip            │
│ (alpha→black)│ last look    │ (two or more frames)    │
└──────────────┴──────────────┴─────────────────────────┘
```

Every tile shows the composite of the visible layers. All but the strip show
one frame: the active one, or `--frame`.

- The **1x and 2x** views show the agent how the sprite reads at its real
  size, which is where most mistakes show. They are on mid gray, so both dark
  and light art can be seen.
- The **grid** has a line at every canvas pixel, and a white one every 8, to
  read coordinates by. Zooms under 4 have no lines.
- The **silhouette** tests readability.
- **Changes since last look** fades what stayed and rings what changed in
  magenta (below zoom 3 the changed pixels are filled with it). The rev of
  each document's last look is stored in `.pixopher/state`. Without one, or
  without the history to rebuild it, nothing is highlighted and a warning
  says why; `look` still succeeds. A frame that look didn't have is new
  and is compared with the frame before it, and the label says so
  (`vs frame 2`), because against nothing all of it would be a change. Frames
  are matched by number as long as there are as many as before. When some were
  added or removed, they are matched in order so that the fewest pixels differ,
  and a label such as `was frame 1` says when the number is another. That is a
  guess: a copy that you then drew on may be taken for the old frame, and frames that
  only changed places are compared by number. Following each frame through the log
  would be exact, but would have to follow undo, redo and tags as well.
  A new first frame has none before it and is compared with the old first one.
  `compared` in the JSON always has the frame that was used.
  Only the frame shown large has its changes ringed. The numbers of **all** frames that
  changed, new ones included, are magenta in the strip, and `changed_frames` lists them.
- The **frames strip** shows every frame in reading order, at the largest
  zoom up to the large tiles' at which it fits the width under the grid and
  the 1x and 2x column. Its art stays within the height of the large tiles;
  the frame numbers' bands don't count, so with labels the bottom row may
  be a little taller than the tiles. At 2x it may grow the sheet up to
  1024 px high, and at 1x as far as it needs.
- **Critique** (`--critique`) runs [`lint`](lint.md) on the frame shown
  large, boxes every finding that has a position in red on the grid tile, and
  prints the findings after the path. The box goes around the pixel, so the
  pixel keeps its color. Findings about the whole document (the palette,
  empty layers) have no box, only their line.
- The sheet stays small, so it is cheap to put into a model's context: the
  zoom is lowered until everything but the strip fits 1024 x 1024.
- **Labels** [done]: each tile is named above it in the Spleen 5x8 font, in
  light gray on the gaps: `dark`, `light`, `grid 8x` (with the zoom, to
  count pixels by), `1x`, `2x`, `silhouette`, `changes`, `frames`, and a
  variant's name. Each frame of the strip has its number, from 0 as
  `--frame` counts, above it. The labels are twice the font's size (16 px
  high) when the large tiles are at least 100 px wide, enough for
  `silhouette`, and at its size (8 px) otherwise. A label wider than its
  tile is cut and ends in `...`; the 1x and 2x column is widened to fit its
  own. The frame numbers are as large as the labels when the highest fits
  a frame of the strip, at the font's size otherwise, and never cut: each
  frame of the strip is spaced as wide as the widest number, so no two run
  together.
  `--no-labels` turns all of them off, which gives the sheet of pixels
  only. `--json` names each tile and gives the rect of its art
  (see [cli.md](cli.md#observation-non-mutating)).
- **Repeat** [done]: in [tile mode](drawing.md#tile-mode-done) the canvas is shown
  three times in each direction it repeats, so a seam or a pattern that stands
  out shows. It goes below the other tiles and has the largest zoom that fits.
- `--variants` adds one tile per variant below the sheet, in name order, with
  the frame shown large in that variant's colors on mid gray. The tiles are
  named `variant:<name>`. They use the large zoom, lowered as far as needed
  to keep the sheet within 1024 px, down to 1. A document without variants
  gets no tile and a warning.
- The MCP tool [`pixopher_look`](#mcp-server-done) returns this image inline **[done]**.

## Lint

See [lint.md](lint.md). Agents should run `pxo lint` before declaring a
sprite done.

## Narration

- `-m` on any command, and `--- step` in scripts, attach captions.
- Viewers show the caption as a subtitle while the strokes animate in.
- `pxo log` lists the narration. `pxo replay` and `export --timelapse` turn
  it into a shareable recording of the process.
- `--as <name>` labels the author, so multiple agents show as different
  colors.

## Agent guide [done]

`pxo guide` prints a compact manual written for agents, at most 16 KB (about
4k tokens):

1. The recommended loop (above), as a working example.
2. Coordinate and color syntax.
3. The command cheat-sheet, generated from the op registry: one line per
   command with its arguments and flags. A command with more than 12 flags
   points at `pxo help` instead.
4. **Pixel art craft rules** that the tool can check: pick a light direction
   first, use ramps with hue shifting, keep 1-px lines with consistent step
   patterns (1-1, 2-2, 2-1-2...), avoid orphan pixels, avoid pillow shading,
   outline the silhouette, test readability at 1x, keep colors under the
   palette limit, use clusters rather than noise.

`pxo guide <topic>` (`scripts`, `palettes`, `shading`, `animation`, `tiles`) prints
deeper sections. `palettes` has the table of built-in palettes and the rule for
choosing one, and `tiles` draws a repeating tile and a terrain for `tileset autotile`.

A test runs every command in the `sh` blocks of the guide and its topics.

`pxo guide --install <dir>` writes the guide as a markdown file
(`pixopher.md`) into a project, so an agent's instruction file can
reference it. `pxo help <command>` and `pxo schema` give one command's full
reference ([cli.md](cli.md#describing-itself-done)).

## MCP server [done]

`pxo mcp [--root <dir>]` runs a Model Context Protocol server over stdin and
stdout, so agent applications can call pixopher as native tools. The
application starts it, usually from a configuration like this one:

```json
{"mcpServers": {"pixopher": {"command": "pxo", "args": ["mcp", "--root", "/home/me/art"]}}}
```

The tool list is **small**. Many tiny tools waste the model's context, so
the batch script language does the heavy lifting:

| Tool | Fields besides `file` | Result |
| --- | --- | --- |
| `pixopher_guide` | `topic`; it has no `file` | the manual, a topic, or the page of a command, as Markdown |
| `pixopher_list` | `dir`; it has no `file` | JSON: `{"ok":true,"documents":["art/hero.pxo"],"warnings":[]}` |
| `pixopher_new` | `size`, `palette`, `bg`, `tile`, `force`, `dry_run` | JSON |
| `pixopher_import` | `image`, and those of `import` | JSON |
| `pixopher_run` | `script`, `message`, `pace`, `continue_on_error` and the common ones | JSON (rev, changed, bbox, warnings) |
| `pixopher_look` | those of `look` | the preview sheet as an **image**, then its JSON line |
| `pixopher_show` | `region`, `layer`, `composite`, `frame`, `full` | the grid as text, with rulers and legend |
| `pixopher_lint` | those of `lint`, without `fail_on` | JSON |
| `pixopher_info` | none | JSON |
| `pixopher_read` | `command`: one command that only reads and has no tool of its own, such as `palette list` or `diff --grid` (`show`, `lint` and `info` work here too) | JSON |
| `pixopher_history` | `action` (`log`, `undo`, `redo`, `checkpoint`, `restore`), the arguments of that command, and the common ones | JSON |
| `pixopher_autotile` | those of `tileset autotile`; `out` is needed | JSON: each tile's rect and neighbors; with `preview`, the map as an **image** before it |
| `pixopher_export` | those of `export`; an `out` ending in `.hex`, `.gpl`, `.pal` or `.ase` saves the palette, and takes no other field | JSON (the paths written) |

- **Fields** are the arguments of the command, generated from its spec, with
  `_` for `-` (`all_frames`). The common fields of a change are `message`,
  `as`, `expect_rev` and `dry_run`. A value has its JSON type or is the text
  the command line takes; a list of numbers works for a rect. An optional
  field that is `null` or `""` counts as not given. An unknown field is a
  `usage` error, and so is a field of another action in `pixopher_history`,
  unless it holds its default.
- **JSON results** are the line the command prints with `--json`, in one text
  block. A call that fails has the error envelope in the same place, and is
  marked as an error. `arg`, the message and the hint then name fields,
  except in a `script_error`, which is about the ops of the script.
- **`file` is always needed**, except by the guide and the list. `pxo use` and
  `PIXOPHER_FILE` don't apply.
- **`pixopher_list`** finds the documents in the root, or in `dir`, and in the
  directories below. It leaves out hidden directories and links that lead out
  of the root, and doesn't follow links to directories, unless `dir`
  is one. A directory that can't be read gives a warning. It stops, with a
  warning, at 500 documents or 100,000 files.
- **`pixopher_export` with a `.png`** always writes the drawing. The palette as
  a `.png` strip is for the command line only.
- **`pixopher_new` and `pixopher_import` make missing directories**, because the client may have
  no other way to.
- **`pixopher_look` writes no file** unless `out` names one. It remembers what
  it showed like `look` does, so the two share the "changes" tile.
- **The author** of changes is `PIXOPHER_AUTHOR`, or `mcp`. `undo` acts on one
  author's changes, so an agent doesn't undo what someone did by hand.
- Calls run one at a time, also when the client sends several at once.
- **A line that is not a message** is answered with a JSON-RPC error (-32700 when it is not JSON,
  else -32600) and the session goes on. Batches are refused the same way. When the input ends, the
  calls still running are finished and answered first.

Resources: `pixopher://guide` (the agent guide, after a table of how its
commands map to tools; the same text as `pixopher_guide`). Its page of a
command that is a tool lists the fields of the tool. The other resources are
`pixopher://schema` (what `pxo schema --json` prints) and
`pixopher://palettes` (the built-in palettes, each as `palette library <name>`
shows it). Many clients never show resources to the model, which is why the guide
is a tool too, and the server's instructions point at it.

**`--root`** is the only directory whose files may be opened or written, and
paths are relative to it. Answers write them with forward slashes on every OS.
A path that leads out of it is `outside_root`,
whether by `..`, as an absolute path or through a symbolic link. This also
covers the lock and the history log next to a document (or next to the file it
links to), the file `diff`
compares with, and export paths after their placeholders are filled in; when
one of several outputs is refused, none is written. The default is the
working directory, unless that is the root of the file system, where some
applications start their servers: `--root` must then be given. It limits what
an agent can name. It is not a wall against other programs that change links
while a call runs.

The MCP server uses the same engine as the CLI. When `serve` runs for a
document, changes are forwarded to it, so viewers update live during MCP
sessions.

## Ideas [idea]

- **Reference-guided drawing**: `layer import ref.png ref --reference`
  works today; `lint --compare ref` would be new, to report where the drawing differs
  from the reference silhouette.
- **Style presets**: `pxo new --style "1bit"`, `--style "16x16-icon"` set the
  palette, outline mode, light and lint limits in one go.
- **Sprite templates**: `pxo new --template humanoid-32` creates regions,
  anchors and a proportion guide layer. This is not finished art, just a
  scaffold.
