# Open questions

Questions that are not decided yet. When one is resolved, write the answer into
the spec doc it belongs to, or into [decisions.md](decisions.md) when it is hard
to reverse, and delete it here.

There are none right now.

## Known weak spots

Found while building or trying things out, and not fixed yet. Delete a line
when it is fixed or turned down.

- `look` compares only the frame shown large. After `anim breathe` that is often
  frame 0, which didn't change, so nothing says that others did. Options: name the
  changed frames in `--json`, mark their numbers in the strip, or both.
- `anim wave sword -f x.pxo`, a wrong second word with a flag, is reported as an
  unknown flag and not as an unknown command.
- The animation helpers don't move anchors, so a sword stamped at `@hand` after
  `anim bob` sits where the hand was. Options: `--move-markers` as the transforms
  have it (all anchors, whatever layer they belong to), a flag that names
  the anchors, or leave it to `anchor set --frame`.
- `anim breathe` loses a row of the body. On a sprite of few rows, or with a belt
  or a pattern at the waist, that shows. Options: `--row` to choose it, a rise
  or a wider pose as another style, or leave it.
- `palette load --remap` goes by the closest color, one drawn ramp at a time. It
  ignores that the new palette has a ramp of the same name, so an orange can go to
  a brown and a near-white instead of along the new `fire`. Options: match a ramp
  to the new one of its name first (the best shading, but names don't always mean
  the same colors), a flag for that, or leave it and `recolor` by hand.
- `shade` prints `+0px` and no warning when none of the colors is in a ramp, which
  is what a flat drawing is after `palette load`. Only the load warns.
- After `palette load <built-in>` a color can have another key than
  `palette library` lists, because a key that the old palette used is not given
  to a new color. A grid written from the library's listing then fails or draws
  in another color. The guide says to run `palette list` first.
- Two ramps with the same base: `shade` takes the first by name, so a `fur` that
  someone adds on a palette's `bone` color loses to `bone`.
- `light-inconsistency`, `outline-gap`, `jaggy-line`, `silhouette-noise` and
  `pillow-shading` don't look across the seam of a tile, so they can miss or
  misjudge what is at its edge. Options: read the art repeated as `doubled-line`
  does, or skip findings at the edges.
- `tileset autotile` doesn't check that the five tiles fit together at the middle and
  at the edges. Options: a warning that names the first pixel that differs, a lint
  rule for it, or leave it to the eye.
- Nothing shows an autotile sheet as a map. The sheet alone doesn't show whether the
  tiles fit. Options: a `--preview map.png` of a made-up map, a tile in `look`,
  or leave it to the game's editor.
- `gradient --dither` and `dither` leave a seam when the canvas isn't a multiple of the pattern
  (8 pixels at most), and nothing warns.
- `lint` on an autotile sheet can report a `silhouette-noise` hole where the notches of
  tiles that have nothing to do with each other meet. Options: judge each tile alone,
  leave gaps on the sheet, or switch the rule off in the document that is made.
- A script line `tileset autotile ...` is only an `unknown op`; the error doesn't name the
  command or the MCP tool. The same goes for `export` and `look`.
