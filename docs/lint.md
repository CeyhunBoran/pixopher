# Lint [done]

`pxo lint` checks a document for common pixel art mistakes and reports them
with coordinates. It gives agents an objective feedback loop: draw, lint,
fix. The rules that are built are marked **[done]** in the table below.

```
$ pxo lint
error palette-overflow  -     19 colors used, limit is 16
      hint: merge close colors with `palette rm <entry> --replace <color>`, or allow more with `lint config set max_colors <n>`
warn  orphan-pixel      12,7  single pixel of "skin_dark" surrounded by "skin"
      hint: paint it skin to clean it up, or leave it if it is a deliberate detail such as an eye or a highlight
2 findings (1 error, 1 warn)
```

A finding is one line, with its hint on the line below. A clean document
prints `no findings`. When `[lint] disable` lists rules, a last line names them:
`disabled: banding, orphan-pixel`. A document with nothing drawn, reference layers
aside, prints `nothing drawn yet` instead, so that it doesn't read as praise.

`--json` prints one object:

```json
{"ok":true,"frame":0,"findings":[{"rule":"orphan-pixel","severity":"warn","at":[12,7],"message":"...","hint":"..."}],"counts":{"error":1,"warn":1,"info":0}}
```

`"empty":true` is there only when nothing is drawn in the whole document, reference
layers aside; it is not a finding, so `--fail-on` ignores it.
`disabled` lists the rules that didn't run because the document
[switches them off](#config-done), such as `"disabled":["banding"]`. It is left
out when there are none, and with `--rule`, which runs just the rules it names.
`at` is the canvas position and is left out for a finding about the whole
document. `layer` (the layer's name) is there only with `--layer`. `region`
(`[x, y, w, h]`, clipped to the canvas) is there only with `--region`. With
`--all-frames` the object has `frames` (how many were linted) and no
`frame`, and a finding about pixels has `frame` (0 is written too). No
rule finds a region yet (each reports one position), so there is no `rect`;
the first rule that needs one will add it as `[x, y, w, h]`.

Flags [done]: `--rule a,b` (a comma-separated list; an unknown id is a
`usage` error), `--layer L` (that layer's cel) or `--composite` (the visible
layers without [references](export-import.md#reference-layers-done), the
default), `--frame n|tag:name` (default: the active frame),
`--fail-on error|warn|info`, and `--limit n`.

`--fail-on` has no default: lint exits 0 whatever it finds, unless you pass
it. With it, a finding of that severity or a more serious one makes the exit
code 5 and the error `lint_failed`. The findings still print (see
[cli.md](cli.md#exit-codes-done)).

- `--limit n` [done] lists at most `n` findings of each rule, 10 by default, so
  a large drawing doesn't fill an agent's context; `0` lists all. `counts` and
  `--fail-on` always cover every finding. What was left out is in `omitted`, by
  rule, such as `"omitted":{"orphan-pixel":32}`, which is missing when nothing was. The
  human form says `not listed: 32 orphan-pixel` below the summary. With `--all-frames`,
  a finding that comes back in other frames is listed once before any repeats are.
- `--all-frames` [done] lints every frame. The rules about the whole document
  (the palette rules) run once, so they are not repeated per frame; the
  human form shows a pixel finding's frame as `f1 12,7`. It can't be combined
  with `--frame`.
- `--region x,y,w,h|%r` [done] reports only findings about pixels inside the
  rect (clipped to the canvas; a rect entirely off it is `out_of_bounds`).
  The rules still look at the whole canvas, so a pixel at the edge of the
  region is judged by its real neighbors and not flagged for a ring that is
  cut off. A finding about the whole document, such as `palette-overflow`,
  is not about a place and is left out.

### Fixing [done]

`lint fix` is its own command, not a flag of `lint`, because `lint` only
reads and `lint fix` writes. It is one undoable step, with the usual
`-m`, `--dry-run` and `--expect-rev`. One fix can uncover the
next finding, such as the corner behind a corner, so it repeats until nothing is
left to fix: a second `lint fix` changes nothing and doesn't bump the rev. After
100 rounds it stops with a warning.

```
pxo lint fix [--rule r,r] [--layer L] [--frame n|tag:name|--all-frames] [--mask %r|layer]
```

It fixes the **target cel** (the active layer and frame, or `--layer` and
`--frame`), never the composite: a composite pixel can't be traced back to
one cel. `--all-frames` fixes every frame of that layer in the same step,
and can't be combined with `--frame` (`usage`). A linked cel shows another
frame's pixels, so it is fixed once, and a layer given as `--mask` is read in
each frame. `--mask` limits the pixel fixes to a region, and then the palette
fixes (which change the whole document) are skipped. The pass runs in a
fixed order:

1. `near-duplicate-color`: the later color is merged into the earlier one
   (`palette rm <later> --replace <earlier>`, for the whole document), one
   pair at a time. A pair whose later color is a ramp step or overridden by a
   variant is skipped, because `palette rm` refuses those.
2. `stray-alpha`: **snap** a half-see-through pixel. Under half opaque
   (alpha below 128) it is erased; from half up it is repainted with the
   fully opaque palette color that has the same RGB. With no such color it is
   left, because adding one would make `off-palette` ask for a name: add
   one with `palette add`, then run `lint fix` again. Colors that
   `allow_alpha` lists are left alone.
3. `orphan-pixel`: **absorb** the pixel, which takes the color of the ring
   around it.
4. `doubled-line`: the corner pixel is cleared, when the three pixels on the
   outside of its bend are transparent in the cel. Otherwise the corner is
   part of a shape, such as a band of shading, and is left for you to judge.
   It is also left when no other visible layer has a pixel there but drawing
   lies on all four sides, because clearing it would open a hole. For a cel
   that other frames link to, that holds for each of those frames.
5. `unused-color`: the ramps that neither the drawing nor a variant uses are
   removed, with a warning that names them, and then the palette entries nobody
   uses, except the steps of the ramps that are left and variant colors. It is
   what [`palette tidy --unused`](palettes.md) removes. This one runs **only when
   named** (`--rule unused-color`): a new document has a palette of colors nobody
   has used yet, and fixing it by default would throw it away. For the same
   reason it takes the unused colors of a built-in palette too, though the rule
   doesn't report those: naming it asks for all of them. So the two counts can
   differ, and that is on purpose.

With `--rule`, a named rule runs even if `[lint] disable` lists it; a rule
with no fix (`jaggy-line`, `off-palette`, ...) is a `usage` error, and for
`off-palette` the hint names `palette tidy`, which names the colors. Without
it, every fixable rule but `unused-color` runs, except the ones in
`[lint] disable`. On a locked layer with something to fix it fails with
`layer_locked`, like drawing does.

The result says what changed, by rule:
`"fixed":[{"rule":"orphan-pixel","count":3}]`, and `fixed orphan-pixel 3` in the
text. `count` is the number of **pixels** that changed for `stray-alpha`,
`orphan-pixel` and `doubled-line`, and of **colors** that are gone for
`near-duplicate-color` and `unused-color`. A rule that changed nothing is left
out.

`lint` reads all the visible layers, and `lint fix` one. So it warns about what
`lint` still finds for the pixels of another layer, for the rules it ran, in the
same frames and inside the mask:

```
warning: lint still finds orphan-pixel (1) on layer hat: lint fix repairs one layer, so run `lint fix --layer hat` too
```

The command in it looks in the same place: it repeats `--rule`, `--mask` and
`--all-frames`, and names the frame when it isn't the active one. In a script the
warnings are about the document at the end, so a layer that a later line repairs
gets none.

When `lint fix` could not repair it there either, the warning says that instead.
That is the case for an eye on a layer of its own: it is a single pixel in a face
only where the layers lie on each other.

### Config [done]

The settings live in the document's `[lint]` table
([file-format.md](file-format.md#lint-config)). `lint config` changes them,
as an undoable step like any other, and `info` shows the ones that are not at
their default.

```
pxo lint config set <key> <value>        a threshold, or allow_alpha
pxo lint config reset <key>              back to the default
pxo lint config disable <rule>[,<rule>]  skip rules in this document
pxo lint config enable <rule>[,<rule>]   run them again
```

- A disabled rule is skipped, unless `--rule` names it: asking for a rule is
  explicit. Disabling a rule twice, or enabling one that is on, changes
  nothing.
- `set` refuses 0, because 0 in the file means the default: use `reset`.
  A ΔE has at most 4 decimals.
- `set allow_alpha glass,smoke` takes palette entries by name or key and
  **replaces** the list, so name every color to allow. The hint of
  `stray-alpha` spells out the whole list with the new color added. There is no
  way to add or remove one color, because the list is short and that hint is
  ready to copy.
- An unknown key, rule or value is `usage`, and an unknown color
  `unknown_color`.

### Thresholds [done]

The rules that need a number read it from `[lint]`. A key that is
missing, or 0, means the default. Loosen a rule for a document whose style
needs it (`lint config set`), or switch the rule off (`lint config disable`).

| Key | Rule | Default | Unit |
| --- | --- | --- | --- |
| `max_colors` | `palette-overflow`; when set, `many-colors` is silent | no limit | colors |
| `near_duplicate_delta_e` | `near-duplicate-color` | 3 | ΔE: flags a pair closer than this |
| `low_contrast_delta_e` | `low-contrast-ramp` | 8 | ΔE: flags neighbor steps closer than this |
| `jaggy_tolerance` | `jaggy-line` | 1 | pixels: a step may differ from its neighbors by this much |
| `frame_jitter_px` | `frame-jitter` | 2 | pixels: a silhouette may sit this far from where its neighbors have it |

ΔE is the distance between two colors in OKLab, times 100, so black to
white is 100 and about 2 is the least difference the eye can see side by
side. For scale: the closest pair in pixopher's `default` palette is 5.1
apart, and its ramp neighbors are 12.9 or more apart.

Pixel art words used here: a **ramp** is a run of related colors from dark to
light; **dithering** is a pattern of two colors that fakes a third; an
**orphan** is a pixel that has no neighbor of its own color. A **step** of a
shallow line is one row of it: in `ooo / ...ooo`, two steps of 3 pixels.
A line looks **jaggy** when its steps are uneven (3, 3, 1, 3) and smooth
when they are equal, or differ by one (3, 3, 2, 3), or grow steadily on a
curve (1, 2, 3, 4). A **doubled** pixel is a corner that makes a 1-pixel line
two pixels thick, like the top right pixel of `oo. / .o.` (take it away and
the two pixels left still touch at their corners).

## Rules

| Rule | Default severity | Checks | Fixable |
| --- | --- | --- | --- |
| `palette-overflow` [done] | error | more colors used than `max_colors` | no |
| `many-colors` [done] | info | far more colors used than a canvas of this size needs | no |
| `off-palette` [done] | warn | auto entries from raw hex colors | `palette tidy` |
| `near-duplicate-color` [done] | warn | two palette colors with ΔE (OKLab) below threshold | merge |
| `low-contrast-ramp` [done] | warn | neighboring ramp steps too close to tell apart | no |
| `unused-color` [done] | info | palette entries with no pixels | yes (remove), only when named |
| `orphan-pixel` [done] | warn | a single pixel whose 8 neighbors are all one other color (noise), unless it is part of a dither pattern | yes (absorb) |
| `jaggy-line` [done] | warn | 1-px line runs with inconsistent step lengths | no (hint gives a pattern) |
| `doubled-line` [done] | warn | L-shaped corners in 1-px outlines that can be removed without breaking the outline: an L-corner pixel none of whose 4-neighbors is an L-corner too. Doubles that symmetry forces (a 2x2 block of mirror images) are not flagged, so pixopher's own shapes pass | yes (clear), unless it could make a hole |
| `outline-gap` [done] | warn | a short break (up to 3 pixels) in an outline that otherwise encloses the shape | no |
| `banding` [done] | info | three or more ramp layers that lie along an edge, one after another, without going around the shape | no |
| `pillow-shading` [done] | info | three or more ramp layers that each go all the way around the shape (no light direction) | no |
| `light-inconsistency` [done] | info | light pixels on the side facing away from `[meta] light`, or from their region's own light | no |
| `stray-alpha` [done] | warn | pixels of a palette color with alpha not 0 or 255, unless `allow_alpha` lists the color | yes (snap) |
| `silhouette-noise` [done] | info | the silhouette at 1x has single-pixel bumps on a flat edge or single-pixel holes | no |
| `symmetry-break` [done] | info | with symmetry on, pixels that differ from their mirror image other than by shading along one ramp | no |
| `empty-layer` [done] | info | a layer with no pixels in any frame | no |
| `empty-frame` [done] | info | a frame with no pixels in any layer | no |
| `seam` [done] | warn | in [tile mode](drawing.md#tile-mode-done), the edges that touch when the tile repeats don't match | no |
| `frame-jitter` [done] | info | a frame whose silhouette sits more than `frame_jitter_px` away from two neighbors that line up, at the same size | no |

Each rule is a small, separately tested function in `internal/lint`, with a
fixture that triggers it and one that doesn't. Fixtures are letter grids
drawn from scratch in the tests.

### How the finished rules read

- The **palette rules** (`palette-overflow`, `many-colors`, `off-palette`, `unused-color`)
  look at the whole document: every layer (hidden ones too), every frame and
  every part. `--layer` and `--frame` don't narrow them, so a color used
  only on a hidden layer is never reported as unused. Transparent is not a
  color. `off-palette` only reports auto entries (named `auto_<hex>`) that
  have pixels.
- `unused-color` is **one finding** that lists the first six names. It leaves out
  the colors that are as a [built-in palette](palettes.md#built-in-palette-library-done)
  has them (name and color), because nobody chose those one by one, so a
  fresh document has no finding. One that was
  renamed or recolored counts. When none of the colors can be removed, because
  they are steps of a ramp in use or colors of a variant, the hint says so.
- `many-colors` accepts one and a half times the side of a square canvas with as
  many pixels, and always 16: 24 colors at 16x16, 48 at 32x32, 96 at
  64x64. Colors of reference layers don't count. It has no key of its own: a
  document with `max_colors` has a limit that someone chose, so then only
  `palette-overflow` speaks. It can also be switched off.
- `orphan-pixel` looks at the pixels being linted (the composite by
  default). It needs all eight neighbors on the canvas, all one **opaque**
  color that differs from the pixel. So it never flags a pixel on the canvas
  edge, a lone pixel in transparent space, or a pixel
  next to a blended composite color. A speck in empty space is never reported,
  because a star or a sparkle looks the same. A deliberate one-pixel detail, an eye
  in a face, is flagged too: that is why the hint offers to leave it, and
  why `[lint] disable` exists.
  **Dithering** is not reported, so `lint fix` leaves it: a pixel is part of a
  pattern when it is one of three lone pixels of its color in a row or a column,
  or of four in a square, 2, 4 or 8 pixels apart, as `dither` and `gradient --dither`
  place them. A pair is still reported. So are the last one or two pixels of
  a pattern that something else covers.

### How the alpha and symmetry rules read

- `stray-alpha` looks at the pixels being linted and checks the **palette
  color** of each: alpha 0 (transparent) and 255 (solid) are fine, 1 to 254
  is a stray. It makes **one finding per color**, at its first pixel in
  reading order, with the number of pixels: a glass area is one line of
  advice and not two hundred. A composite pixel that is the result of
  blending (a layer's opacity or blend mode) is skipped; that is an effect
  on purpose. Glass and shadow colors that are meant to be see-through are
  allowed one by one with `lint config set allow_alpha <entries>`, so an
  accidental color is still found. The list follows an entry that is
  renamed. An entry that `palette rm` removes leaves it, and when its pixels
  go to another see-through color (`--replace`), that color takes its place.
- `symmetry-break` does nothing while the document's symmetry is off. With
  it on, it uses the same mirror maps drawing uses (`sym x`, `y`, `xy`, any
  axis), so shapes that pixopher draws with symmetry on never trigger it (a test
  draws them in every mode). Two steps of one ramp are no break, because
  `shade`, `highlight` and `outline --selective` light one half more than the
  other. So a pixel that is only a wrong step of the right ramp is not
  found. A pair is reported once, at the pixel that
  comes first in reading order, naming its mirror. A pixel on the axis, a
  pixel whose mirror falls off the canvas, and a blended pixel have nothing
  to compare. With `xy` one odd pixel is reported by each of the three that
  differ from it. At most 16 pixels get a finding; if there are more, a first
  finding without a position gives the total.

### How `seam` reads

It runs only in [tile mode](drawing.md#tile-mode-done), for the edges that repeat.
Neighboring pixels differ in good art too, so it compares the edge with the
borders between two columns (or rows) **inside** the tile:

- **The whole edge** is reported once when the colors on its two sides differ, in
  sum, by more than 1.5 times as much as at any border inside, and by a ΔE of at least 4
  on average. That is a gradient that doesn't come back to its start, or a
  shape cut off by the edge.
- Otherwise **a stretch** of the edge is reported when two colors meet along it that
  meet nowhere inside along a stretch of about that length (within a third), and
  something looks cut off there: both colors run on for 3 pixels away from
  the edge, or the stretch is at least 3 pixels long and a quarter of the
  edge. At most 16 are listed, with the total.

It can't tell a line that jumps by one pixel at the edge from one that is
drawn in steps, and it misses a line that ends one pixel short. A single odd row or
column at the edge isn't reported either, because a joint between bricks looks the
same. Following single lines over the edge would find these, and report many good
textures too. The `repeat` picture of `look` shows all three.

### Lint in tile mode [done]

In [tile mode](drawing.md#tile-mode-done) these rules read the art **repeated**, so
where the canvas is cut makes no difference (a test scrolls tiles to every
place and compares): `doubled-line`, `jaggy-line`, `outline-gap`,
`silhouette-noise`, `banding`, `pillow-shading` and `light-inconsistency`. A finding
is at a pixel of the canvas as always. In `x` or `y` mode that holds for the two
edges that repeat.

- A shape that lies over the edge is **one shape**, measured whole.
- A line that meets itself in the next copy has **no ends**, so each of its
  steps is judged.
- A shape with pixels in every column, such as a strip of ground, has **no left or
  right side**. For `light-inconsistency` the pixels of the ramp then say where
  to measure from, so a stone in the ground is still judged; when they are in every
  column too, only up and down counts. For `pillow-shading` the layers must then be
  above and below. The same holds for rows. A shape that has both never has
  `pillow-shading`, but it can have `banding`.

`orphan-pixel` and `symmetry-break` judge the canvas alone. The first skips the
pixels on its edge, so it misses a speck there.

### How the style rules read

- `near-duplicate-color` compares **used** colors only (a color nobody uses is
  `unused-color`'s business) and reads the whole document like the other
  palette rules. It makes one finding per pair, in palette order, with no
  position. A pair needs the same alpha to count as a duplicate. Two colors of one
  built-in palette, by name and color, are no pair, because its author wants both;
  `lint fix` leaves them too. The hint is
  `palette rm <b> --replace <a>`, or `palette set` when one of them is in a
  ramp, because `palette rm` refuses a ramp step (`in_use`).
- `low-contrast-ramp` checks every ramp, used or not, comparing each step to
  the next one only. A pair that is both close in a ramp and a near-duplicate
  is reported by both rules: they are independent, so disabling one never
  hides the problem.
- `doubled-line` flags an L-corner pixel: it has a horizontal and a vertical
  neighbor of its own color and no other, none of its four neighbors is an
  L-corner too, and its two arms don't both run straight on for another two
  pixels. That last condition keeps deliberate right angles, such as the
  corner of a box outline. Filled areas, T junctions, 2x2 blocks and
  staircases of paired corners are never flagged. A pixel next to or two
  away from a blended composite color is skipped, because that color could
  be hiding a straight arm.
- `jaggy-line` follows 1-px lines: a same-colored 8-connected shape in which
  every pixel has at most two neighbors of its color, and those two are not
  touching each other. Thick areas, junctions and lines with doubled corners
  are skipped (the last is `doubled-line`'s job). Along a line it measures
  the steps (rows of a
  shallow line, columns of a steep one) and flags a step that is shorter
  than **both** neighbors by more than `jaggy_tolerance`, or longer than
  both. A jump from 3s to 1s is a bend, a steady change is a curve, and a
  dent two steps wide is a shape, so none of those is flagged. The first and
  last step of a line, and steps next to a bend, are cut short by the end or
  the bend, so they count as at least their length: they can show that a
  step is too short, but never that it is too long. The hint names the
  step that would make the pattern regular. Lines drawn by `line`, `rect`,
  `ellipse` and `circle` never trigger either line rule (a test checks
  this); a hand-drawn line may.

### How the shape, shading and animation rules read

- `silhouette-noise` looks at coverage only (a pixel is there or it isn't),
  so a blended composite pixel counts as solid. A **bump** is a solid pixel
  with all five cells in front of and beside it empty and a solid row at
  least five wide behind it, so the end of a 1-px line, the tip of a narrow
  ellipse and a floating pixel such as a star are not bumps. A **hole** is
  an empty pixel with all eight neighbors solid and at least 18 of the 24
  pixels around it solid, so the inside of a small ring is not a hole.
  Pixels on a canvas edge that doesn't repeat are skipped, and a list is capped at 16 like
  `symmetry-break` (a first finding without a position gives the total).
  A deliberate horn or eyelet is why it is info.
- `outline-gap` takes the most common color among the **exposed** pixels (a
  solid pixel with an empty 4-neighbor on the canvas, so a shape cut by the
  canvas edge is not open there) as the outline when it is at least 80% of
  them, at least 8 pixels, and at least 70% of all that color's pixels are
  exposed (a fill that mostly touches the edge is no outline). A **gap** is
  a run of at most three exposed pixels of other colors, 8-connected, that
  has outline pixels near it on two sides that don't touch each other. So
  a rounded corner, where the outline stays diagonally connected, is not a
  gap, and neither is a longer open edge such as the bottom of a standing
  sprite. A sprite with no outline or a selective one (the edge is many
  colors) is not judged. A run next to a blended pixel is skipped, and so is
  a run in the outline's own ramp that has a lighter pixel of that ramp
  behind it: that is the lit side of a selective outline, not a hole.
- `banding` and `pillow-shading` share one analysis. In every shape (an
  8-connected area of at least 30 pixels) a **layer** is a color with at
  least 6 pixels there that lie at about the same distance from the edge
  (within 2.5 pixels, by the exact Euclidean distance to the nearest empty
  pixel). Layers are ordered by their average depth. A **run** is layers
  that touch each other, each deeper than the last by 0.75 to 3 pixels, with
  the lightness (OKLab) changing the same way every step. Three layers make
  a run. A run whose every layer has at least a tenth of its pixels in
  each of the four quadrants around the shape's center goes all the way
  round: that is `pillow-shading`. Any other run is `banding`. A shadow on
  one side and a highlight on the other lie at the same depth and don't
  touch, so ordinary cel shading is no run; `gradient` fills in straight
  bands, which are not thin in distance, so it is not one either. One
  finding per shape, at the first pixel of the outermost layer.
- `light-inconsistency` says nothing until the document has a light. In each
  8-connected shape it takes one ramp at a time, so a light material low on a
  sprite is no highlight, and compares the center of its pixels above the
  ramp's base step with the center of all its pixels there. It flags the
  shape when the light pixels' center is farther from the light by at least
  1 pixel and a tenth of the ramp's extent, and both groups have 3 pixels or
  more. One finding per shape and ramp, at the first light pixel. Pixels in
  a region that has its own light (`[meta] region_lights`, from
  `shade --region-light`) are judged apart from the rest of their shape, by
  that light, and the message names the region. So a face lit from the right
  on a body lit from the left is fine, and a face lit from the wrong side is
  still found. Pixels where two lights meet are not judged, because `shade`
  blends its levels there. Where regions overlap, the first one listed
  counts, as in `shade`. A layer that was lit with `--no-region-lights` is
  judged by the region's light as well, so it can be reported: ignore that, or
  lint the layers one by one.
- `empty-layer` and `empty-frame` follow linked cels to their source, count
  hidden layers, and say nothing for a document with nothing drawn, so a new
  document stays quiet. `empty-frame` also needs more than one frame. Each is
  one finding that lists up to six names.
- `frame-jitter` takes the bounding box of the **visible** layers' pixels in
  each frame (no compositing is needed). It flags frame *f* when its
  neighbors *f-1* and *f+1* line up (their centers are within
  `frame_jitter_px` of each other) but *f* sits farther than that from both,
  while its size stays within the same limit: the same silhouette, somewhere
  else. The two axes are judged on their own. A steady drift, a walk, a pose
  that changes the silhouette's extent, and the first and last frames are
  never flagged. A frame that shows nothing breaks the comparison.

## Design notes

- Lint is **advice, not law**. Pixel art breaks rules on purpose, so
  defaults lean toward `info`/`warn`. Only objective violations (like a
  palette over its limit) are errors.
- Messages always include a **hint** the agent can act on.
- Findings are stable (deterministic order: severity, rule, y, x; a finding
  without a position comes first among its rule's), so agents can diff lint
  output between iterations.
- `look --critique` [done] boxes the findings on the preview sheet
  ([agent-workflow.md](agent-workflow.md#look-letting-multimodal-agents-see-done)).
