# Open questions

Questions that are not decided yet. When one is resolved, move the answer to
[decisions.md](decisions.md) and delete it here.

## Switching off one flag without deleting it

Should `--/flag value` act as if the flag wasn't given? It would help a person
trying variations of a long command, such as an image import or an export. The
flag and its value would still be checked, so a typo in a switched-off flag
stays an error.

- For: options go on and off in place, without cutting and retyping values.
- Against: agents write each command from scratch and gain little. It becomes
  part of the CLI grammar, so it is hard to take back. It likely needs a step
  before flag parsing that knows which flags take a value.
- To settle: whether it covers short flags (`-/m`), and whether batch scripts
  take it too.

**Agreed:** turn down (slice 3). It would be permanent grammar that agents gain
little from.

## Known weak spots

Found while building or trying things out, and not fixed yet. Delete a line
when it is fixed or turned down. **Agreed** is the verdict of 2026-12-23. The
work comes in slices: 1, export, import and MCP, and 2, palettes and ramps, are
done; 3 is the rest.

- `diff` doesn't take the name of a checkpoint, while `restore` does.
  **Agreed:** fix (slice 3): a checkpoint's name works as in `restore`.
- The changes tile of `look` marks the whole sprite for a frame that was just
  added; comparing with the frame it was copied from would show more.
  **Agreed:** fix (slice 3): compare a new frame with the one before it.
- `undo` with nothing by this author to undo doesn't say whose the latest
  change is.
  **Agreed:** fix (slice 3): name the author of the latest change in the hint.
- A misspelled flag or group command (`ramp gne`) gets no "did you mean".
  **Agreed:** fix (slice 3): suggest the closest flag or command.
- There is no `layer list`; `info` lists the layers.
  **Agreed:** turn down (slice 3). The error for `layer list` points at
  `info`.
- `lint fix` doesn't list what it changed, nor say that a finding it left is
  on another layer: `lint` reads all visible layers, `lint fix` one.
  **Agreed:** fix (slice 3): `"fixed":[{"rule":"orphan-pixel","count":3}]` in
  the JSON, the same in the text, and a warning for a finding that is on
  another layer.
- `lint` doesn't say that rules are switched off.
  **Agreed:** fix (slice 3): `"disabled":["banding"]` in the JSON, left out
  when empty, and a line in the text.
- A speck in empty space is never reported, only one inside a color.
  **Agreed:** turn down (slice 3). Stars and sparkles look the same.
- `highlight` and `outline --selective` ignore the region lights, so a glint
  can land on the wrong side of a part lit by a lamp.
  **Agreed:** fix (slice 3): both follow the region lights.
- A stored region light applies to every layer, so a face region that reaches
  into the hat cuts a hard line through it. For now the guide says to keep
  the region tight. Other ways: skip the stored lights for one `shade` call,
  or tie each light to a layer, which changes the file format.
  **Agreed:** fix (slice 3): a `--no-region-lights` flag for `shade`,
  `highlight` and `outline`. Turn down tying a light to a layer: older
  versions could not open the file.
- `lint config set allow_alpha` replaces the whole list; there is no way to
  add or remove one color.
  **Agreed:** turn down (slice 3). The list is short, and the hint of
  `stray-alpha` spells it out.
- `unused-color` repeats in every lint for the default palette, which nobody
  chose.
  **Agreed:** fix (slice 3): don't report colors that are as the default
  palette has them. The hint also names `lint fix --rule unused-color`, which
  removes nothing while the colors are ramp steps.
- `diff --grid --json` gives the changed cells twice, as cells and as rows.
  **Agreed:** turn down (slice 3). The cells have both keys, the rows only the
  new one.
- `run`, and so `pixopher_run` over MCP, doesn't report the ramps that its
  `ramp gen` lines make; `palette list` shows them. A list, such as
  `"ramps":{"gem":{"steps":["b","c"],"base":1}}`, would save that call.
