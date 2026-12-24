# Open questions

Questions that are not decided yet. When one is resolved, write the answer into
the spec doc it belongs to, or into [decisions.md](decisions.md) when it is hard
to reverse, and delete it here.

There are none right now.

## Known weak spots

Found while building or trying things out, and not fixed yet. Delete a line
when it is fixed or turned down.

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
