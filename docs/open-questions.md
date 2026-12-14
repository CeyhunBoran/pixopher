# Open questions

Questions that are not decided yet. When one is resolved, move the answer to
[decisions.md](decisions.md) and delete it here.

## Ideas for agent-facing tooling

Each is a candidate, not a decision. See the roadmap milestone it would join.

- A help-on-demand command: `pxo help <op|question>` returning one op's
  full reference with examples (M8, next to `guide`).
- Operation receipts: say what a call changed in numbers and a one-line
  description, so an agent need not call `show` (partly there: `+24px bbox`).
- A named style anchor reused across calls, so a set of sprites keeps one
  look: palette plus ramps plus outline rule stored in `[meta]` (M5, lint).
- Asset library concepts: tags, projects and states for parts and sprites
  (M10, libraries).
- Export of one asset as zip, spritesheet, Aseprite and GIF from one command
  (M4, M9).

## Setting `[lint]` from the command line

The `[lint]` table (`max_colors`, `disable` and the thresholds of D112) can only
be edited by hand in the `.pxo` file, and `lint` can't tell an agent how to
change a threshold other than "raise X in the [lint] table". Options: a
`lint config` op (an undoable, mutating one, since the table is in the
history header), or flags on `new`. Decide with M8, when `schema` and the
MCP tools make "an agent can't edit the file" matter.

## Allowing see-through colors in `stray-alpha`

`stray-alpha` is silenced for a whole document with `[lint] disable` (D113).
A glass or shadow color that is deliberate in a document that also has
accidental ones can't be allowed alone. Options: an `allow_alpha = ["glass"]`
list in `[lint]` (a file-format change), or a name convention. Decide when
`lint config` (above) is decided, since both change the `[lint]` table.

## `lint fix` over every frame, and `off-palette`

`lint fix` repairs one cel (D113). Fixing a whole animation needs an
`--all-frames` (and `--all-layers`?) that walks every cel in one step. And
`off-palette` has no fix until `palette tidy` exists (M10 or earlier, as
palette work needs it). Decide with M10.

## Text labels on the `look` sheet

The tiles of the preview sheet have no text, so an agent that doesn't use
`--json` has to know their order from the guide. M7 vendors Spleen 5x8 for
timelapse captions (D80); decide then whether `look` labels its tiles and
numbers its frames with it, and puts rulers on the grid tile.

## Shell completion for `pxo`

`pxo completion bash` prints a script registered for `pixopher`, because the
root command name doesn't follow argv[0] (D73). So tab completion doesn't
work for `pxo` yet. Options: the M11 packages ship a second completion file
generated for `pxo`, or `completion` takes a `--name` flag. Decide with the
M11 packaging items (D101).

## Kitty checks on a real terminal

Not decisions, things to try before the 0.1 release (D95, D98): whether kitty
flickers when an image is re-sent under the same id (D95 expects it not to),
how tmux 3.4 and later treat the placeholder cells with `--mode kitty` and
`allow-passthrough on`, and that alacritty prints no stray characters from the
`auto` probe. What does `auto` do on kitty 0.21 (the Ubuntu package), which has
graphics but no placeholders? Once checked, delete this entry.

## Region lights and `light-inconsistency`

`shade --region-light %r=L` lights a region from another side, and only the
document's one light is stored. The lint rule therefore flags a separate
shape lit that way, which is art `shade` itself made. Options: store region
lights in `[meta]` and have the rule use them, or have `shade` remember only
the regions the rule should skip. Both add a file-format key.

## Whole-canvas commands on large documents

On a full 1024x1024 layer `clear` takes about 1.2 s and undoing it 2 s,
against D79's budget of about 100 ms, which small edits meet (D135). Most of
the time goes into the maps that hold one entry per changed pixel (`Ctx`,
`ops.NetPixels`, the undo merge) and into writing a million deltas to the
log. Options: leave it, because such commands are rare on large canvases;
skip the second map in `NetPixels` when there is one change; or keep dense
arrays for large change sets. Decide before 1.0.

## Who may read the event stream

The stream of `serve` takes no token (D136), so another user on the same
machine who finds the port can follow the drawing. The web viewer of M7 will
print a token for writes (D14). Options: keep reads open, or ask for the same
token on reads too, which makes the viewer's address the only way in.

## Commands queued behind a long paced run

A paced run holds its document until it ends (D137). A command waiting behind
it gives up after 10 minutes with `server_unavailable`, and the server still
applies its change later. That takes a run like 61 calls at `--pace 10s`.
Options: tell the waiting client how long the run is, drop a request whose
client has gone, or cap the total pacing of a run.
