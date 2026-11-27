# Open questions

Questions that are not decided yet. When one is resolved, move the answer to
[decisions.md](decisions.md) and delete it here.

## Engine

- **Windows**: are locking and atomic rename reliable enough? Should the
  Windows server use named pipes or localhost TCP + token?
- **Performance budget for 1024x1024**: is parse+serialize per command
  acceptable in direct mode (RLE helps), or should large docs recommend
  `serve`?

## Rendering

- **WebP encoder**: which pure Go lossless encoder is maintained and
  MIT-compatible? Verify before M9.
- **kitty graphics inside tmux**: is passthrough detection reliable enough, or
  should tmux sessions default to halfblock?
- **Caption font for timelapse**: ship a small free bitmap font. Which one,
  and what license?

## Art features

- **Shading algorithm**: is a distance-field pseudo-normal good enough, or do
  we need per-region light overrides (e.g. a hat casting a shadow)? Prototype
  in M6 and compare against hand-shaded fixtures.
- **`doubled-line` and shape outlines**: lint.md has `doubled-line` flag
  L-shaped corners in 1-px outlines, but `circle --outline` draws the
  classic midpoint circle, which has an L at some 45° steps (the 9-px
  circle's `.oo...oo.` over `.o.....o.`), and an even-height ellipse needs
  a 2x2 block at each flat end to stay symmetric (D67). As written, the
  tool's own shapes would fail its lint in M5. Exempt L's that midpoint
  curves make, only flag L's that a pixel-perfect redraw would remove
  without breaking symmetry, or change the outlines? Decide before
  `doubled-line` lands.
- **Lint thresholds**: ΔE limits for `near-duplicate-color` and
  `low-contrast-ramp`, and the step-pattern tolerance for `jaggy-line`. Tune
  them with real sprites.
- **Built-in palettes**: confirm the redistribution license for every
  candidate before shipping. `default` uses the Sweetie 16 colors with
  credit to GrafxKid in `palettes/README.md`, but their lospec page states
  no license; confirm with the author's own terms.

## Product

- **Telemetry**: none planned. Keep it that way?
- **`pxo` alias for `go install` users**: M3 puts the alias only in
  release archives, but error hints and docs name `pxo` (`pxo new ...`,
  `pxo use ...`). Someone who installed with `go install` has only
  `pixopher`, so a copied hint fails with "command not found". Add a
  `cmd/pxo` main so `go install .../cmd/pxo@latest` works, tell README
  readers to add the alias themselves, or make hints name `pixopher`?
  Decide by M3.

## Batch scripts

- **`run --step-messages`**: cli.md lists it, but nothing says what it
  does. Print one result line per step? Take each step's caption from
  its first op? Define it or drop it before M2 ends.
