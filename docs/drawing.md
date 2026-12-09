# Drawing features

This doc specifies the behavior of the drawing ops. The command syntax is in
[cli.md](cli.md).

## Primitives

| Op | Behavior notes |
| --- | --- |
| `px` [done] | Sets one or more pixels, each with its own color. Out of bounds is an error (unlike shapes). |
| `line` [done] | Bresenham, and **pixel-perfect by construction**: every step moves one pixel along the major axis, so a single line never has the "L-corner" doubles that make 1-px lines look thick. `line a b` and `line b a` give the same pixels (D45). `--width n` (1..64) stamps an n x n square brush. |
| `polyline` [done] | Joined lines with shared endpoints drawn once. Pixel-perfect mode (default) removes the L-corners that joints can make; `--raw` keeps them. A joint between two horizontal or vertical segments keeps its square corner, so `polyline 1,1 6,1 6,6 1,6 --closed` is `rect 1,1 6,6 --outline` (D67). |
| `rect` [done] | Filled by default. `--outline` draws a 1-px border. |
| `ellipse` / `circle` [done] | Midpoint algorithm, symmetric for both odd and even sizes, filled unless `--outline`. Coordinates name pixel edges (D66): a whole center (`16,12`) sits between pixels and gives an even width of `2*rx`; a `.5` center (`16.5,12`) is a pixel's center and gives an odd width of `2*rx+1`. The shape always reaches all four sides of that box. Outlines are pixel-perfect: the L-corners (doubled pixels) the midpoint curve makes are left out, unless symmetry needs them, like the 2x2 cap of a thin even-height ellipse. The fill ends at the outline, so a filled shape and its outline line up (D67, D69). |
| `poly` [done] | Filled polygon, even-odd rule, pixel-center sampling; a center exactly on an edge is inside. Vertices are whole or `.5`: whole numbers are pixel corners, so `poly 0,0 4,0 4,4 0,4` is `rect 0,0 4,4`, and `.5` puts a vertex on a pixel's center (D66, D67). |
| `fill` [done] | 4-connected flood fill by default (`--8` for 8-connected). `--contiguous=false` recolors every pixel of the seed's color instead. Filling with the seed's own color changes nothing. `--sample composite` [done] decides the boundary from all visible layers but paints on the target layer. |
| `erase` [done] | Makes a rect or one pixel transparent, clipped to the canvas. |
| `replace` [done] | Replaces one palette entry with another on the target cel. `--region` (a rect or `%r`) limits it to that rect, clipped to the canvas. |
| `gradient` [done] | Fills a rect by walking a ramp from its darkest step to its lightest along `--dir` (default `down`), in bands of nearly equal width. With `--dither` (default `none`), each pixel between two band centers dithers between their steps, so the whole ramp blends (D68). |
| `dither` [done] | Ordered dither of two colors at a level (the second color's share, 0..1, default 0.5), for textures and transitions. At 0.5 every pattern is a checkerboard. Patterns are anchored at the canvas origin, so neighboring fills tile without seams (D68). |
| `grid` [done] | Paints a letter grid at an offset. See [agent-workflow.md](agent-workflow.md#grid-paint). |

All shapes clip to the canvas and respect `--mask`, layer lock and symmetry
(layer lock is checked from M1; symmetry and `--mask` from M2, see
[cli.md](cli.md#masks-done)). A raw hex color adds its auto entry only when a pixel on the canvas is painted (D48).

## Symmetry [done]

`pxo sym x --axis-x 16` turns on mirroring for the document. It is stored
in the document's `[symmetry]`, so it holds for every later command until
`pxo sym off`; `info` shows it.

- Every mutating draw op is applied, then the pixels it wrote are mirrored
  across the axis with the colors it left there. The mirrored half is part
  of the same transaction (one undo step). Mirrored pixels off the canvas
  are clipped.
- An axis on a `.0` value mirrors pixel *edges* (even-width sprites). An axis
  on `.5` mirrors around a center column (odd-width sprites). Pixel `x`
  lands on `2*axis - 1 - x`: across 16 pixel 0 lands on 31, across 8.5
  pixel 8 stays. An axis left out of `sym` keeps its value; a new
  document's axes are the canvas center.
- `xy` mirrors into all four quadrants.
- What the op itself drew wins: a mirrored pixel never overwrites one the
  op wrote, so a shape that crosses the axis keeps both its sides. When two
  mirrored pixels land on the same spot (only with `xy`), the first source
  in row-major order wins (D70).
- The draw ops that take symmetry are `px`, `line`, `rect`, `fill`,
  `erase`, `grid`, `ellipse`, `circle`, `poly`, `polyline`, `gradient`,
  `dither` and `stamp`. `replace`, `fill --contiguous=false` and `clear`
  recolor by color or the whole cel and have no geometry to mirror. A contiguous `fill`
  mirrors the area it painted; it does not flood again from the mirrored
  seed (the two agree on symmetric art).
- `stamp` is mirrored like the other draw ops, `--flip` and `--rot`
  included: stamping an eye on the left half also puts its mirror image on
  the right (D84). Ops that already carry their own geometry (`mirror`,
  transforms) are not mirrored again.
- `--no-sym` skips mirroring for one call, which is useful for asymmetric
  details like a scar or a held item. It is part of the call's logged line.
- **Asymmetric shading**: when lighting comes from one side, the mirrored half
  must not be shaded like the original. `shade` ignores symmetry.

`pxo mirror h --from left` is the one-shot version. It copies the left half
onto the right half once, transparent pixels included, so the right half
becomes an exact mirror image. `h` takes `--from left` (default) or
`right`, `v` takes `top` (default) or `bottom`. The axis is the document's
symmetry axis (`axis_x` for `h`, `axis_y` for `v`, the canvas center unless
`sym` moved it), whether symmetry is on or off. `--region x,y,w,h` limits
it to a rect and mirrors across the rect's center instead (D71).

## Parts (stamps) [done]

A part is a small named grid stored in the document (`[parts.<name>]`) that
uses the document palette.

- `part save eye 4,6 3,2` captures the pixels of a rect of the target cel
  (or `--layer L`), transparent ones included, at the rect's size. The rect
  must lie on the canvas. `[planned]` `part save eye %eye_l` takes a region.
- `part add bubble <<EOF ... EOF` defines a part from a grid of palette keys
  and `.` for transparent. A part has no erase marker, so `_` is refused.
- `part list`, `part show <name>` and `part rm <name>` list, print and remove
  parts. Removing a part leaves the pixels stamped with it. A taken name is
  `already_exists`; remove the part first to replace it.
- `stamp eye 21,8 --flip h` pastes it. Transparent pixels in a part don't
  overwrite (use `--opaque` to make them clear the target). The part may
  reach off the canvas; those pixels are clipped. `[planned]` `stamp eye
  @eye_r` takes an anchor.
- `--flip h|v` mirrors the part, then `--rot 90|180|270` turns it
  clockwise (D84).
- Alignment: `--align tl` (default) puts the part's top-left at the point.
  `c` centers it, and `bc` puts its bottom-center at the point (good for
  standing objects). Alignment uses the part's size after `--rot`. On an
  even side there is no middle pixel, so the point lands on the pixel just
  right of or below the middle (D84).
- Parts compose: an agent builds a face from `eye`, `mouth_smile`, `brow`,
  then swaps `mouth_smile` for `mouth_o` on the next frame.
- `[idea]` Parts with color slots: a part can reference *ramp steps* instead
  of fixed keys (`$1`, `$2`, `$3`), which are bound at stamp time
  (`--slots skin`). One "hand" part then works for every character.

## Regions and anchors [wip]

Regions are named rectangles. Anchors are named points. They exist so agents
can **refer to anatomy by name instead of recomputing coordinates** on every
call.

- [done] `region set head 8,2 16,14`, `anchor set eye_l 12,8`. `set` adds
  the marker or moves it; regions and anchors lie on the canvas (D85).
- [done] References are `%head`, `@eye_l`, `@eye_l+1,0`, `@eye_l-1,0`,
  `%head.center`, `%head.tl`/`tr`/`bl`/`br`/`top`/`bottom`/`left`/`right`,
  and a named point takes an offset too (`%head.tl+2,3`). Every point,
  rect, area and half-point argument takes them, flags included. A rect
  takes `%head`, or a point reference and a size (`rect @eye 2,2 ink`).
- [done] Named points are pixels inside the region: `tl` is its first
  pixel, `br` its last, and `center` (like `top`, `bottom`, `left` and
  `right` on their axis) is the pixel right of or below the middle on an
  even side, as `stamp --align c` uses. In a half-point argument (`circle`,
  `ellipse`, `poly`), a reference is its pixel's center, except that the
  middle ones are the region's exact middle, so `ellipse %head.center ...`
  is centered on an even or odd region alike (D85).
- [done] Logged lines keep references as written (`stamp eye @eye_l`); each
  call resolves them against the document as it is when the call runs.
- [done] Anchors can be overridden per frame (`anchor set hand_r 20,18
  --frame 1`). A reference reads the target frame's position, so during
  animation `@hand_r` moves and `stamp sword @hand_r` follows it.
- [done] Regions are also masks: `rect 0,0 32,32 skin --mask %head` paints
  only inside the head (D89). Layers work too (`--mask body`).
- [done] `lint --region %head` limits lint to the region; [planned] `shade --mask %head` (M6) uses
  the same regions.
- [planned] Viewers can show regions and anchors as overlays (toggle in
  `watch` and the web viewer).
- [planned] `transform`-style ops that move pixels (`shift`, `flip` of a
  layer) can move the regions/anchors inside the affected area with
  `--move-markers`.

## Outline

`pxo outline [--layer L] [--color ink|auto] [--outer|--inner] [--corners] [--selective]`

- `--outer` (default) adds a 1-px line on transparent pixels next to the
  layer's content. `--inner` recolors the content's border pixels instead
  (the size stays the same).
- `--corners` includes diagonal neighbors (an 8-connected outline). Without
  it, the outline is 4-connected, which reads cleaner at small sizes.
- `--selective` ("selout"): instead of one ink color, each outline pixel
  takes the darkest step of the ramp of the pixel it borders. On the lit
  side (see `--light`), it takes one step lighter. This is the classic look of
  polished sprites.
- `--to-layer L2` writes the outline into a separate layer, so redrawing the
  body and re-outlining stays non-destructive.
- Outlining a *stack* of layers (`--each`) outlines each layer before
  compositing, so overlapping parts keep an ink line between them.

## Shading

`pxo shade [--light top-left] [--layer L] [--strength 1] [--style soft|hard|rim]`

A deterministic, explainable algorithm, not magic:

1. For each opaque pixel of the target layer, compute a pseudo-normal from
   the layer's alpha shape: distance to the edge plus the gradient of a
   distance field (a "pillow-free" bevel).
2. Dot it with the light direction to get a lighting value per pixel.
3. Quantize that value into ramp-step offsets (`-2..+2` × `--strength`).
4. Move each pixel along **its own color's ramp** by that offset. Colors
   that are not in a ramp are left alone (`--ramp-only` is the default).
5. Per-region light overrides and occluders (a region such as a hat brim
   that casts a shadow on the pixels below it) adjust the result, using
   regions as masks. The flags are named in M6 (D78).
6. `--style hard` uses fewer bands with clean borders. `soft` adds a
   dithered transition band. `rim` only brightens the lit edge and darkens
   the far edge (good on flat, cel-shaded styles).

The light direction is also stored in the document (`[meta] light =
"top-left"`) so `outline --selective`, `highlight` and `lint` agree on it.

`pxo highlight` adds single-pixel specular highlights on the most lit edge
pixels using the lightest ramp step.

Lint catches "pillow shading" (shading that follows the outline evenly on all
sides), so agents learn not to fake shading by concentric rings.

## Transforms

`flip`, `rotate` (90° steps only, so pixels stay exact), `shift` (with
optional `--wrap` for tiles), `shear` (lean by whole pixels per step), and
`scale` (integer nearest-neighbor). They apply to the target layer, a region
(`--region`), or the whole document (`--all`, all layers and frames).

Arbitrary rotation is **[idea]** (RotSprite-style). It is rarely worth it at
small sizes.

## Recolor and variants

See [palettes.md](palettes.md#variants).

## Animation helpers [planned, M10]

- `frame add --dup` copies the current frame. `frame shift-layer body 0,-1
  --frames 2-3` creates a bob.
- `tween <layer> --from 0 --to 4 --move 0,-3 [--ease in-out]` interpolates a
  layer's offset across frames, in whole pixels.
- Presets: `anim breathe --layer body --frames 4` (1-px squash and stretch),
  `anim bob`, `anim blink --part eye_closed --at @eye_l`.
- Onion skin in viewers (previous/next frame tinted at low alpha).

## Tile mode [planned, M10]

- `pxo new tile.pxo --size 16x16 --tile` sets `[meta] tile = true`.
- In tile mode, shapes and fills wrap around the edges.
- Viewers render a 3x3 repeat so seams are visible.
- `lint seam` checks whether edges match.
- `pxo tileset autotile <terrain-layer> --template blob47|wang16` generates
  the standard autotile sheet from a few hand-drawn corner and edge pieces.
