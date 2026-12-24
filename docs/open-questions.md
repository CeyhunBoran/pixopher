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
- `look` guesses which frame is which when some were added or removed. After
  `frame add --after 0 --dup` and a redraw of the copy, either of the two can be
  taken for the old one, and frames that only changed places are compared by
  number. Following the frame steps in the log would be exact, but has to follow
  undo, redo and tags too.
- `look` compares only the frame shown large. After `anim breathe` that is often
  frame 0, which didn't change, so nothing says that others did. Options: name the
  changed frames in `--json`, mark their numbers in the strip, or both.
- A frame added after an animated reference repeats the picture before it, and doesn't
  go on with the GIF. Options: go on when the picture repeats already, or leave it.
- `anim wave sword -f x.pxo`, a wrong second word with a flag, is reported as an
  unknown flag and not as an unknown command.
- The animation helpers don't move anchors, so a sword stamped at `@hand` after
  `anim bob` sits where the hand was. Options: `--move-markers` as the transforms
  have it (all anchors, whatever layer they belong to), a flag that names
  the anchors, or leave it to `anchor set --frame`.
- `anim breathe` loses a row of the body. On a sprite of few rows, or with a belt
  or a pattern at the waist, that shows. Options: `--row` to choose it, a rise
  or a wider pose as another style, or leave it.
- `layer import --frames` always starts at frame 0 and takes no sprite sheet.
  Options for the first: start at the active frame, or a `--from`.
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
- `guide palettes` is at its limit of 8 KB. More palettes need another topic, or a
  shorter table.
- In tile mode there is no way to keep one call from wrapping. Options: a
  `--no-wrap` flag like `--no-sym`, `--mask` with a region, or `tile off` before and
  `tile xy` after.
- `import` has no `--tile`, so an imported tile needs `tile xy` as a second step.
- `light-inconsistency`, `outline-gap`, `jaggy-line`, `silhouette-noise` and
  `pillow-shading` don't look across the seam of a tile, so they can miss or
  misjudge what is at its edge. Options: read the art repeated as `doubled-line`
  does, or skip findings at the edges.
- `seam` misses a line that jumps by one pixel at the edge, or ends one pixel
  short. Options: follow single lines over the edge (more false alarms on
  textures), or leave it to the `repeat` picture. It also misses one odd row or column
  at the edge. Options: report one whose colors are nowhere else in the tile, or leave it.
- `tileset autotile` doesn't check that the five tiles fit together at the middle and
  at the edges. Options: a warning that names the first pixel that differs, a lint
  rule for it, or leave it to the eye.
- Nothing shows an autotile sheet as a map. The sheet alone doesn't show whether the
  tiles fit. Options: a `--preview map.png` of a made-up map, a tile in `look`,
  or leave it to the game's editor.
- Editors want their own description of a tileset (which tile is for which
  neighbors), and `--json` is ours. Options: write the files of the editors people ask
  for, or leave it to a script.
- An autotile set has one tile for each case, so large areas of `fill` repeat. Options: more
  `fill` tiles to choose from at random, or animated ones, one sheet for each frame.
- A sheet that a `serve` holds can't be replaced by `tileset autotile --force`: it fails with
  `locked`. Options: send the finished document to the server, or leave it.
- `gradient --dither` and `dither` leave a seam when the canvas isn't a multiple of the pattern
  (8 pixels at most), and nothing warns.
- `wang16` breaks an outline on the inside of every bend and junction, because a
  corner between two sides is drawn from `fill`. Options: draw it from `cross` (paths
  one tile wide are clean, but wide areas get a notch where four tiles meet), a flag or a
  template for each, or leave it and point to `blob47`.
- `lint` on an autotile sheet can report a `silhouette-noise` hole where the notches of
  tiles that have nothing to do with each other meet. Options: judge each tile alone,
  leave gaps on the sheet, or switch the rule off in the document that is made.
- A region or a part can't reach over the edge of a tile, so a stone on the seam has to be
  moved with `shift --wrap` before `part save`. Options: let them wrap, or leave it.
- In tile mode a shape that reaches over 1024 pixels beyond the canvas is cut off without a
  warning.
- A script line `tileset autotile ...` is only an `unknown op`; the error doesn't name the
  command or the MCP tool. The same goes for `export` and `look`.
