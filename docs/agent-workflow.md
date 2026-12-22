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
  the like are errors.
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
  says why; `look` still succeeds.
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
- `--variants` adds one tile per variant below the sheet, in name order, with
  the frame shown large in that variant's colors on mid gray. The tiles are
  named `variant:<name>`. They use the large zoom, lowered as far as needed
  to keep the sheet within 1024 px, down to 1. A document without variants
  gets no tile and a warning.
- The MCP `look` tool returns this image inline. [M8]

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

`pxo guide <topic>` (`scripts`, `palettes`, `shading`, `animation`) prints
deeper sections. `tiles` comes with tile mode [M10], and `palettes` gets the
rule for choosing a built-in palette with the palette library [M10].

A test runs every command in the `sh` blocks of the guide and its topics.

`pxo guide --install <dir>` writes the guide as a markdown file
(`pixopher.md`) into a project, so an agent's instruction file can
reference it. `pxo help <command>` and `pxo schema` give one command's full
reference ([cli.md](cli.md#describing-itself-done)).

## MCP server

`pxo mcp [--root <dir>]` runs a Model Context Protocol server over stdio, so
agent applications can call pixopher as native tools. `--root` restricts which
files may be opened or written (default: the current directory).

Keep the tool list **small**. Many tiny tools waste the model's context, so
the batch script language does the heavy lifting:

| Tool | Input | Output |
| --- | --- | --- |
| `pixopher_new` | file, size, palette | info |
| `pixopher_run` | file, script, message | result JSON (rev, changed, bbox, warnings) |
| `pixopher_show` | file, region?, layer?, frame? | grid text + legend |
| `pixopher_look` | file, options | **image** content (the preview sheet) + short text |
| `pixopher_lint` | file, rules? | findings JSON |
| `pixopher_info` | file | doc info |
| `pixopher_history` | file, action (log/undo/redo/checkpoint/restore), n? | result |
| `pixopher_export` | file, out, options | written paths |

Resources: `pixopher://guide` (the agent guide), `pixopher://schema` (op
specs), `pixopher://palettes` (library list).

The MCP server uses the same engine as the CLI. If `serve` is running, it
forwards ops there too, so viewers update live during MCP sessions.

## Ideas [idea]

- **Reference-guided drawing**: `import ref.png --as-layer ref --locked
  --opacity 64`, then `lint --compare ref` reports where the drawing differs
  from the reference silhouette.
- **Style presets**: `pxo new --style "1bit"`, `--style "16x16-icon"` set the
  palette, outline mode, light and lint limits in one go.
- **Sprite templates**: `pxo new --template humanoid-32` creates regions,
  anchors and a proportion guide layer. This is not finished art, just a
  scaffold.
