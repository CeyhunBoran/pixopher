# Open questions

Questions that are not decided yet. When one is resolved, write the answer into
the spec doc it belongs to, or into [decisions.md](decisions.md) when it is hard
to reverse, and delete it here.

There are none right now.

## Known weak spots

Found while building or trying things out, and not fixed yet. Delete a line
when it is fixed or turned down.

- `lint` judges light by the stored lights, so `light-inconsistency` can report
  a layer that was lit with `--no-region-lights`.
- The changes tile of `look` pairs frames by number. After a frame was inserted
  in the middle, the ones behind it are compared with their neighbor.
- `look --json` doesn't say which frame a new one was compared with; only the
  label in the picture does (`vs frame 0`).
- `palette load --remap` goes by the closest color, one drawn ramp at a time. It
  ignores that the new palette has a ramp of the same name, so an orange can go to
  a brown and a near-white instead of along the new `fire`. Options: match a ramp
  to the new one of its name first (the best shading, but names don't always mean
  the same colors), a flag for that, or leave it and `recolor` by hand.
- `shade` prints `+0px` and no warning when none of the colors is in a ramp, which
  is what a flat drawing is after `palette load`. Only the load warns.
- `unused-color` counts the colors that someone added, and `lint fix --rule
  unused-color` also removes those of the built-in palette, so the two numbers
  differ.
- Over MCP the colors of one built-in palette are only in `pixopher://palettes`,
  which few clients show to the model. The guide's table is enough to choose, and
  `palette list` shows the colors once the document has them.
- Seven built-in palettes have no terms of their author's (`none stated` in
  `palettes/README.md`). Asking the authors would settle it.
- After `palette load <built-in>` a color can have another key than
  `palette library` lists, because a key that the old palette used is not given
  to a new color. A grid written from the library's listing then fails or draws
  in another color. The guide says to run `palette list` first.
- `palette load gameboy --remap` can leave several ramps with the same steps, one
  for each ramp of the drawing. They could be made one, but a script may name any.
- Two ramps with the same base: `shade` takes the first by name, so a `fur` that
  someone adds on a palette's `bone` color loses to `bone`.
- Some lights of the authors' colors are harsh as highlights (white on the blue of
  `pico8`, a greenish white on the skin of `db16`), and nothing in the palette is
  closer.
- `guide palettes` is at its limit of 8 KB. Tile mode and more palettes need
  another topic, or a shorter table.
