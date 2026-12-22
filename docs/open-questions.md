# Open questions

Questions that are not decided yet. When one is resolved, move the answer to
[decisions.md](decisions.md) and delete it here.

None open.

## Known weak spots

Found while building or trying things out, and not fixed yet. Delete a line
when it is fixed or turned down.

Commands:

- `diff` doesn't take the name of a checkpoint, while `restore` does.
- `ramp gen` doesn't say which step is the base, so `gold+2` can be off the
  ramp.
- The changes tile of `look` marks the whole sprite for a frame that was just
  added; comparing with the frame it was copied from would show more.
- `undo` with nothing by this author to undo doesn't say whose the latest
  change is.
- A misspelled flag or group command (`ramp gne`) gets no "did you mean".
- There is no `layer list`; `info` lists the layers.
- `lint fix` doesn't list what it changed, nor say that a finding it left is
  on another layer: `lint` reads all visible layers, `lint fix` one.
- `palette rm` counts every pixel whose index moved as changed, so its
  result, and that of undoing it, is larger than what `diff` shows. `diff` in turn calls the ramps
  after it changed.
- `lint` doesn't say that rules are switched off.
- A speck in empty space is never reported, only one inside a color.
- `highlight` and `outline --selective` ignore the region lights, so a glint
  can land on the wrong side of a part lit by a lamp.
- A stored region light applies to every layer, so a face region that reaches
  into the hat cuts a hard line through it. For now the guide says to keep
  the region tight. Other ways: skip the stored lights for one `shade` call,
  or tie each light to a layer, which changes the file format.
- `lint config set allow_alpha` replaces the whole list; there is no way to
  add or remove one color.
- `unused-color` repeats in every lint for the default palette, which nobody
  chose.
- `diff --grid --json` gives the changed cells twice, as cells and as rows.

MCP:

- An agent can't list the documents in the root.
- The guide shows shell commands after a table that maps them to tools, and
  command pages list flags that only the command line has. Hiding those
  flags is the first step; a guide of its own is the larger one.
- `pixopher_export` has about 28 fields, the most of any tool. Splitting off
  the timelapse would make it smaller.
