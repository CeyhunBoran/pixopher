# Lint [wip]

`pxo lint` checks a document for common pixel art mistakes and reports them
with coordinates. It gives agents an objective feedback loop: draw, lint,
fix. Slice 1 of M5 built the runner and four rules (marked **[done]** in the
table below); the rest are **[planned]**.

```
$ pxo lint
error palette-overflow  -     19 colors used, limit is 16
      hint: merge close colors with `palette rm <entry> --replace <color>`, or raise max_colors in the [lint] table
warn  orphan-pixel      12,7  single pixel of "skin_dark" surrounded by "skin"
      hint: paint it skin to clean it up, or leave it if it is a deliberate detail such as an eye or a highlight
2 findings (1 error, 1 warn)
```

A finding is one line, with its hint on the line below. A clean document
prints `no findings`.

`--json` prints one object (D111):

```json
{"ok":true,"frame":0,"findings":[{"rule":"orphan-pixel","severity":"warn","at":[12,7],"message":"...","hint":"..."}],"counts":{"error":1,"warn":1,"info":0}}
```

`at` is the canvas position and is left out for a finding about the whole
document. `layer` (the layer's name) is there only with `--layer`. A rule
that finds a region will add `rect` as `[x, y, w, h]` when the first such
rule lands.

Flags [done]: `--rule a,b` (a comma-separated list; an unknown id is a
`usage` error), `--layer L` (that layer's cel) or `--composite` (the visible
layers, the default), `--frame n|tag:name` (default: the active frame), and
`--fail-on error|warn|info`.

`--fail-on` has no default: lint exits 0 whatever it finds, unless you pass
it. With it, a finding of that severity or a more serious one makes the exit
code 5 and the error `lint_failed`. The findings still print (see
[cli.md](cli.md#exit-codes-done)).

Flags [planned]: `--region %r`, `--all-frames`, `--fix` (applies only rules
marked fixable).

Config lives in the document's `[lint]` table. `max_colors` and `disable`
work now; per-rule thresholds arrive with the rules that have them (D77). A
rule in `disable` is skipped, unless `--rule` names it: asking for a rule
is explicit.

Pixel art words used here: a **ramp** is a run of related colors from dark to
light; **dithering** is a pattern of two colors that fakes a third; an
**orphan** is a pixel that has no neighbor of its own color.

## Rules

| Rule | Default severity | Checks | Fixable |
| --- | --- | --- | --- |
| `palette-overflow` [done] | error | more colors used than `max_colors` | no |
| `off-palette` [done] | warn | auto entries from raw hex colors | `palette tidy` |
| `near-duplicate-color` | warn | two palette colors with ΔE (OKLab) below threshold | merge |
| `low-contrast-ramp` | warn | neighboring ramp steps too close to tell apart | no |
| `unused-color` [done] | info | palette entries with no pixels | yes (remove) |
| `orphan-pixel` [done] | warn | a single pixel whose 8 neighbors are all one other color (noise) | yes (absorb) |
| `jaggy-line` | warn | 1-px line runs with inconsistent step lengths | no (hint gives a pattern) |
| `doubled-line` | warn | L-shaped corners and 2-px-thick spots in 1-px outlines that can be removed without breaking the outline: an L-corner pixel none of whose 4-neighbors is an L-corner too. Doubles that symmetry forces (a 2x2 block of mirror images) are not flagged, so pixopher's own shapes pass (D69) | yes |
| `outline-gap` | warn | a break in an outline that otherwise encloses the shape | no |
| `banding` | info | parallel color bands that line up stair-step with the edge | no |
| `pillow-shading` | info | shading levels concentric with the silhouette (no light direction) | no |
| `light-inconsistency` | info | highlights on the side facing away from `[meta] light` | no |
| `stray-alpha` | warn | partially transparent pixels (alpha not 0 or 255) unless allowed | yes (snap) |
| `silhouette-noise` | info | the silhouette at 1x has single-pixel protrusions or holes | no |
| `symmetry-break` | info | with symmetry on, pixels that differ between the halves | no |
| `empty-layer` / `empty-frame` | info | nothing drawn | no |
| `seam` (tile mode) | warn | left/right or top/bottom edges don't match | no |
| `frame-jitter` (animation) | info | the silhouette's bbox shifts more than N px between frames without intent | no |

Each rule is a small, separately tested function in `internal/lint`, with a
fixture that triggers it and one that doesn't. Fixtures are letter grids
drawn from scratch in the tests.

### How the finished rules read (D111)

- The **palette rules** (`palette-overflow`, `off-palette`, `unused-color`)
  look at the whole document: every layer (hidden ones too), every frame and
  every part. `--layer` and `--frame` don't narrow them, so a color used
  only on a hidden layer is never reported as unused. Transparent is not a
  color. `off-palette` only reports auto entries (named `auto_<hex>`) that
  have pixels.
- `unused-color` is **one finding** that lists the first six names, so a
  fresh document with an untouched palette gets one line and not fifteen.
- `orphan-pixel` looks at the pixels being linted (the composite by
  default). It needs all eight neighbors on the canvas, all one **opaque**
  color that differs from the pixel. So it never flags a pixel on the canvas
  edge, a lone pixel in transparent space (stars and sparkles), or a pixel
  next to a blended composite color. A deliberate one-pixel detail, an eye
  in a face, is flagged too: that is why the hint offers to leave it, and
  why `[lint] disable` exists.

## Design notes

- Lint is **advice, not law**. Pixel art breaks rules on purpose, so
  defaults lean toward `info`/`warn`. Only objective violations (like a
  palette over its limit) are errors.
- Messages always include a **hint** the agent can act on.
- Findings are stable (deterministic order: severity, rule, y, x; a finding
  without a position comes first among its rule's), so agents can diff lint
  output between iterations.
- `look --critique` draws the findings onto the preview sheet.
