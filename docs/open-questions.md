# Open questions

Questions that are not decided yet. When one is resolved, move the answer to
[decisions.md](decisions.md) and delete it here.

None open.

## Known weak spots

Found while building or trying things out, and not fixed yet. Delete a line
when it is fixed or turned down.

Bugs:

- `export a.pxo b.pxo --format png` overwrites the document `b.pxo`, and so
  can `--atlas b.pxo`; undo can't bring it back. The MCP tool refuses both.
- `export --timelapse 'out/{name}.gif'` writes a file called `{name}.gif`:
  placeholders are not filled in for a timelapse.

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
- `lint fix` doesn't list what it changed.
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
