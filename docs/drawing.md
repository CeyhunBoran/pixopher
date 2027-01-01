# Drawing features

This doc specifies the behavior of the drawing ops. The command syntax is in
[cli.md](cli.md).

## Primitives

| Op | Behavior notes |
| --- | --- |
| `px` [done] | Sets one or more pixels, each with its own color. Out of bounds is an error (unlike shapes). |
| `line` [done] | Bresenham, and **pixel-perfect by construction**: every step moves one pixel along the major axis, so a single line never has the "L-corner" doubles that make 1-px lines look thick. `line a b` and `line b a` give the same pixels. `--width n` (1..64) stamps an n x n square brush. |
| `polyline` [done] | Joined lines with shared endpoints drawn once. Pixel-perfect mode (default) removes the L-corners that joints can make; `--raw` keeps them. A joint between two horizontal or vertical segments keeps its square corner, so `polyline 1,1 6,1 6,6 1,6 --closed` is `rect 1,1 6,6 --outline`. |
| `rect` [done] | Filled by default. `--outline` draws a 1-px border. |
| `ellipse` / `circle` [done] | Midpoint algorithm, symmetric for both odd and even sizes, filled unless `--outline`. Coordinates name pixel edges: a whole center (`16,12`) sits between pixels and gives an even width of `2*rx`; a `.5` center (`16.5,12`) is a pixel's center and gives an odd width of `2*rx+1`. The shape always reaches all four sides of that box. Outlines are pixel-perfect: the L-corners (doubled pixels) the midpoint curve makes are left out, unless symmetry needs them, like the 2x2 cap of a thin even-height ellipse. The fill ends at the outline, so a filled shape and its outline line up. |
| `poly` [done] | Filled polygon, even-odd rule, pixel-center sampling; a center exactly on an edge is inside. Vertices are whole or `.5`: whole numbers are pixel corners, so `poly 0,0 4,0 4,4 0,4` is `rect 0,0 4,4`, and `.5` puts a vertex on a pixel's center. |
| `fill` [done] | 4-connected flood fill by default (`--8` for 8-connected). `--contiguous=false` recolors every pixel of the seed's color instead. Filling with the seed's own color changes nothing. `--sample composite` [done] decides the boundary from all visible layers but paints on the target layer. |
| `erase` [done] | Makes a rect or one pixel transparent, clipped to the canvas. |
| `replace` [done] | Replaces one palette entry with another on the target cel. `--region` (a rect or `%r`) limits it to that rect, clipped to the canvas. |
| `gradient` [done] | Fills a rect by walking a ramp from its darkest step to its lightest along `--dir` (default `down`), in bands of nearly equal width. With `--dither` (default `none`), each pixel between two band centers dithers between their steps, so the whole ramp blends. |
| `dither` [done] | Ordered dither of two colors at a level (the second color's share, 0..1, default 0.5), for textures and transitions. At 0.5 every pattern is a checkerboard. Patterns are anchored at the canvas origin, so neighboring fills tile without seams. |
| `grid` [done] | Paints a letter grid at an offset. See [agent-workflow.md](agent-workflow.md#grid-paint-done). |

All shapes clip to the canvas, or wrap around it in [tile mode](#tile-mode-done), and respect `--mask`, layer lock and symmetry
(layer lock is checked from M1; symmetry and `--mask` from M2, see
[cli.md](cli.md#masks-done)). A raw hex color adds its auto entry only when a pixel on the canvas is painted.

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
  in row-major order wins.
- The draw ops that take symmetry are `px`, `line`, `rect`, `fill`,
  `erase`, `grid`, `ellipse`, `circle`, `poly`, `polyline`, `gradient`,
  `dither` and `stamp`. `replace`, `fill --contiguous=false` and `clear`
  recolor by color or the whole cel and have no geometry to mirror. A contiguous `fill`
  mirrors the area it painted; it does not flood again from the mirrored
  seed (the two agree on symmetric art).
- `stamp` is mirrored like the other draw ops, `--flip` and `--rot`
  included: stamping an eye on the left half also puts its mirror image on
  the right. Ops that already carry their own geometry (`mirror`,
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
it to a rect and mirrors across the rect's center instead.

## Parts (stamps) [done]

A part is a small named grid stored in the document (`[parts.<name>]`) that
uses the document palette.

- `part save eye 4,6 3,2` captures the pixels of a rect of the target cel
  (or `--layer L`), transparent ones included, at the rect's size. The rect
  must lie on the canvas. `part save eye %eye_l` takes a region.
- `part add bubble <<EOF ... EOF` defines a part from a grid of palette keys
  and `.` for transparent. A part has no erase marker, so `_` is refused.
- `part list`, `part show <name>` and `part rm <name>` list, print and remove
  parts. `part list` also says which part of another document one is a copy of. Removing a part leaves the pixels stamped with it. A taken name is
  `already_exists`; remove the part first to replace it.
- `stamp eye 21,8 --flip h` pastes it. Transparent pixels in a part don't
  overwrite (use `--opaque` to make them clear the target). The part may
  reach off the canvas; those pixels are clipped. `stamp eye
  @eye_r` takes an anchor.
- `--flip h|v` mirrors the part, then `--rot 90|180|270` turns it
  clockwise.
- Alignment: `--align tl` (default) puts the part's top-left at the point.
  `c` centers it, and `bc` puts its bottom-center at the point (good for
  standing objects). Alignment uses the part's size after `--rot`. On an
  even side there is no middle pixel, so the point lands on the pixel just
  right of or below the middle.
- `anchor set flame 3,1 --part lamp` gives a part an anchor of its own, for the
  program that gets it in a [packed sheet](export-import.md#packed-sheets-done). It counts from the part's top-left pixel
  and may lie outside the part, up to 1024 pixels away. Stamping leaves it out, and `@flame` doesn't find it.
- Parts compose: an agent builds a face from `eye`, `mouth_smile`, `brow`,
  then swaps `mouth_smile` for `mouth_o` on the next frame.

### Parts of another document [done]

Sprites that share a door keep it in one document, and the others take it from there:

```
pxo stamp house.pxo:door 4,8                 # draw it, and store nothing else
pxo part import house.pxo:door [--name gate] # copy it into this document, with its anchors and data
pxo part sync house.pxo                      # copy again every part that came from house.pxo
```

- **A part of another document is written `file.pxo:part`.** The path may have folders, and the file is only
  read. What counts is the file on disk: in a `run` on `house.pxo` itself, lines above don't show in it yet.
  A missing file is `io`, a missing part `unknown_part`, and a file that is no document `parse_error`.
- **The copy is complete.** The document opens, exports and undoes without the other file, also when that
  changes or goes. Pixels that are stamped already never change by themselves: stamp again after a sync.
- **The copy remembers where it is from**, as `from = "house.pxo:door"`, and `part list` shows it. Only the file's
  name is stored, not its folder, because people share their files. So `part sync ../shared/house.pxo` finds the parts
  wherever the file is now, and two files of one name in two folders count as the same.
- **`part sync`** replaces the pixels, anchors and data of each such part, under the name it has here. One
  that is no longer in the file stays, with a warning. Parts that only the file has are not added.
- `part import --replace` takes the place of a part that has the name. Like `part sync` it also replaces the anchors and the
  data, and a warning lists what the document had on the part and the other doesn't. So
  set the data of a shared part in the shared document.

**Colors** go, in this order, to

1. the entry of the same name. An `auto_` name doesn't count.
2. the same step of the ramp of the same name. In a ramp with another number of steps, that is the step as far from the base.
3. an entry of the same color.
4. the closest color, with a warning. The steps of one ramp are matched together and stay apart where they can, as in
   `palette load --remap`. With `--add-colors` the color is added instead, with its name and, if it is free, its key.
   An empty palette has no closest color, which is `unknown_color` without the flag.

Another warning names the colors of steps 1 and 2 that look different here: [`palette
sync`](palettes.md#sync-done) takes them over. A part drawn in a style's names thus fits each document's palette and its
variants. `--add-colors` adds no ramps: `ramp add` one to shade with the new colors.

## Regions and anchors [done]

Regions are named rectangles. Anchors are named points. They exist so agents
can **refer to anatomy by name instead of recomputing coordinates** on every
call.

- [done] `region set head 8,2 16,14`, `anchor set eye_l 12,8`. `set` adds
  the marker or moves it; regions and anchors lie on the canvas.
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
  is centered on an even or odd region alike.
- [done] Logged lines keep references as written (`stamp eye @eye_l`); each
  call resolves them against the document as it is when the call runs.
- [done] Anchors can be overridden per frame (`anchor set hand_r 20,18
  --frame 1`). A reference reads the target frame's position, so during
  animation `@hand_r` moves and `stamp sword @hand_r` follows it.
- [done] Regions are also masks: `rect 0,0 32,32 skin --mask %head` paints
  only inside the head. Layers work too (`--mask body`).
- [done] `lint --region %head` limits lint to the region, and `shade --mask
  %head`, `--region-light` and `--occluder` use the same regions.
- [done] [Transforms](#transforms-done) (`shift`, `flip` of a layer, ...)
  move the regions and anchors inside the affected area with
  `--move-markers`.

## Data for the game [done]

`data set` keeps values for the program that uses the art: how far a lamp
shines, which animation starts at a point, whether something is solid. pixopher
does nothing with them but pass them on in the atlas of a
[packed sheet](export-import.md#packed-sheets-done).

```sh
pxo data set anchor:flame radius=24 anim=flicker
pxo data set part:lamp solid=true
pxo data rm anchor:flame anim
pxo data list
```

- Data is on `doc` (the document), `part:<name>`, `region:<name>`,
  `anchor:<name>` or `part:<name>/<anchor>`, an anchor of a part. It goes when that is removed.
- `data set` adds values or replaces those with the same key. Keys are letters, digits and `_`.
- `true`, `false` and numbers as JSON writes them are kept as such. Anything else is text, and so is
  a value in double quotes: `'id="24"'`. Whole numbers go up to 2^53 - 1, which every JSON
  reader keeps exactly; text is one line of at most 1000 characters. Lists and objects are `usage`.
- `data rm` without keys removes all of them.
- An anchor has one set of values for all frames.

## Light [done]

A light direction is the side the light comes from: `top`, `top-right`,
`right`, `bottom-right`, `bottom`, `bottom-left`, `left`, `top-left`, or
whole degrees `0`..`359` clockwise from the top (`90` is `right`; degrees on
a multiple of 45 are stored as the name).

`shade`, `highlight` and `outline --selective` take `--light`. Without it they
use the document's `[meta] light`, and `top-left` when there is none. They
store the light they used in `[meta] light`, so later calls and the
[`light-inconsistency`](lint.md) lint rule agree with the pixels. The
change is part of the call's undo step, and `info` shows it.

`shade --region-light %face=right` lights a region from its own side, and
`[meta] region_lights` remembers that by the region's name. A later `shade`
without the flag, say of the hat's layer, still lights what lies in that
region from the right, and the lint rule judges it by that light. With the
flag, the regions it names are set, winning where regions overlap, and those
of earlier calls stay; `--region-light none` forgets them all. `region rm`
forgets that region's, and a flip or rotation with `--all` turns them like
the document's light. `highlight` and `outline --selective` follow the stored
region lights too. The light changes along a hard edge at the region's border, on
every layer, so a region should fit the part it lights.

`--no-region-lights`, on `shade`, `highlight` and `outline --selective`, uses the
one light everywhere for that call, and the region lights stay stored. It is for
a layer that reaches into a region but isn't lit by its lamp, such as a hat over
a lit face. The lint rule doesn't know about it, and can report
`light-inconsistency` for such a layer. The document doesn't remember which layers
were lit that way: a light belongs to a region and never to a layer. The file would
need a new form for it that older versions couldn't open, to silence one finding.

The style effects take no symmetry, so mirroring never turns a lit side
around. They take `--layer`, `--frame` and `--mask`.

## Outline [done]

`pxo outline [--color ink|auto] [--outer|--inner] [--corners] [--selective] [--light L] [--no-region-lights] [--layer L] [--to-layer L2] [--each]`

- `--outer` (default) adds a 1-px line on transparent pixels next to the
  layer's content. `--inner` recolors the content's border pixels instead
  (the size stays the same); the edge of the canvas is a border there.
- `--corners` includes diagonal neighbors (an 8-connected outline). Without
  it, the outline is 4-connected, which reads cleaner at small sizes.
- `--color` is the line color. The default, `auto`, is the palette entry
  named `ink`, or else the darkest entry.
- `--selective` ("selout"): instead of one color, each outline pixel takes
  the darkest step of the ramp of the pixel it borders. On the side facing
  the light it takes one step lighter, as long as that stays darker than the
  pixel. Between several bordered colors the darkest result wins. A color in
  no ramp gets `--color`. This is the classic look of polished sprites. The light
  is that of the pixel it borders, so a region that fits a part also lights
  the outer line around it, which lies just outside the region.
- `--to-layer L2` writes the outline into a separate layer, so redrawing the
  body and re-outlining stays non-destructive. `L2` is added just above the
  source layer when it doesn't exist. Its pixels in the frame are
  **replaced** by the new outline.
- `--each` outlines every visible layer on its own, in its own cel, so
  overlapping parts keep a line between them. A locked visible layer is
  `layer_locked`. It excludes `--layer` and `--to-layer`.

## Shading [done]

`pxo shade [--light L] [--style hard|soft|rim] [--strength 1] [--region-light %r=L,...|--no-region-lights] [--occluder %r,...] [--shadow 2]`

A deterministic, explainable algorithm, not magic:

1. The **form** is the cel's silhouette without its outline (see below).
   Every 8-connected shape in it is inflated like a ball: the height of a
   pixel follows from its distance to the edge, with the shape's largest
   distance as the radius, then the height field is smoothed a little. A
   circle becomes a sphere, a box a rounded slab.
2. The surface normal of that height field, dotted with a light standing 45°
   over the canvas, gives a brightness per pixel.
3. The brightness picks a level. `hard` (default) has three: shadow, base
   and light, with clean borders. `soft` has five (`-2..+2`) and softens each
   border with one band of checkerboard. `rim` only brightens the edge pixels
   that face the light and darkens those that face away (good on flat,
   cel-shaded styles). Single pixels of a level are merged into their
   neighbors.
4. Each pixel moves along **its own color's ramp** by level × `--strength`
   (up to 4), stopping at the ends. A color in several ramps uses the one
   whose base it is, else the first by name.
5. `--region-light %face=top,%hat=left` lights regions from another side, now
   and in later calls ([Light](#light-done)).
   `--occluder %brim` makes the pixels in a region, on any visible layer,
   cast a shadow `--shadow` pixels long away from the light, one level darker,
   onto the pixels outside the region (a hat brim).

What `shade` leaves alone:

- colors that are in no ramp,
- the entry named `ink`, so eyes and drawn lines stay,
- **line pixels**, which also don't count as part of the form: an edge pixel
  with the ink color, a ramp's darkest step, or a darker step than the same
  ramp inside, that touches a lighter pixel. This keeps an outline drawn
  before shading. A flat shape has no line pixels, whatever its color.

`shade`, `highlight`, `outline` and `aa` warn when the layer has no pixels in the frame: the
active layer is likely not the one that was meant.

When `shade` or `highlight` changes nothing and most of what is drawn there, `ink` aside,
has colors in no ramp, it warns. With `--mask` only what is inside counts. To light such
a drawing, make a ramp around its color and let `palette tidy` put the pixels into it:

```sh
pxo ramp gen cloth auto_cc6633
pxo palette tidy
pxo shade
```

When a variant recolors that color, `palette tidy` keeps it apart. `ramp add` a ramp around it
instead.

Shade a flat-colored sprite once: a second call moves the colors again.
Outlining first (`outline --selective`, then `shade`) and shading first both
work. With a region light, shade first: `shade --region-light` stores the light
that `outline --selective` then follows.

`pxo highlight [--light L] [--no-region-lights]` adds specular highlights: in each shape, the edge
pixels that face the light most directly take the lightest step of their
ramp, often one or two pixels. Each light is judged over the whole shape and then
lights only its own pixels: a region's light changes nothing outside the region,
and gives no glint when the edge that faces it lies elsewhere. A warning says
when that leaves no highlight at all.

Lint catches "pillow shading" (shading that follows the outline evenly on all
sides) and "banding"; `shade` produces neither, which its tests check over
many shapes, styles and lights.

`pxo aa` [done] softens jagged edges between two colors of a layer: slanted lines, curves, and outlines against
the fill inside them. In the notch of each step, one pixel takes a color between the two:

```
wkkkwwwwwww      wkkk3wwwwww
wwwwkkkwwww  ->  www3kkk3www      k dark, w light, 3 in between
wwwwwwwkkkw      wwwwww3kkkw
```

- **Which steps**: where the edge moves over by one pixel after running straight for three or more. Steeper
  lines, square corners, the end of a T and small shapes, such as an eye, stay as they are: with steps of two, small dots
  would dissolve and thin lines would look like ropes.
- **Which side**: the lighter color gives up the pixel, so a dark outline keeps its weight. When the lighter one is
  a 1-px line, the ground beside it does. A line never loses a pixel.
- **Which color**: the middle step of a ramp that holds both colors; else a darker step from the
  ramp of the lighter one, in the middle half of the way by lightness (red between ink and coral) and not far
  from it in hue; else the palette color
  closest to the middle of the two, at most 1/8 of their distance away from it. Two neighbors in a ramp need none. `aa` never
  adds a color. When it leaves steps because none fits, it warns and gives a color to add.
- **What it leaves alone**: the edge against transparent pixels, which would get a halo on another background, and
  steps where a third color comes in, such as an outline just where a shadow begins.
- **One layer**: it doesn't see an edge between two layers, so a line made by
  `outline --to-layer` is not softened against its fill.

Run it last, after shading. A second call finds nothing more to do on lines and shapes. It takes no symmetry, but does the same on
both halves of a mirrored drawing.

## Transforms [done]

`flip`, `rotate` (90° steps only, so pixels stay exact), `shift` (with
optional `--wrap` for tiles), `shear` (lean by whole pixels per step), and
`scale` (integer nearest-neighbor). They apply to the target cel (`--layer`,
`--frame`), a rect of it (`--region`), or the whole document (`--all`, all
layers and frames).

```sh
pxo flip h --all                 # the sprite faces the other way
pxo shift 0,-1 --region %head    # nudge the head up
pxo shift 8,0 --wrap             # scroll a tile
pxo shear h 1 --step 4           # lean right, 1 px every 4 rows
pxo scale 2 --all                # a 16x16 sprite becomes 32x32
```

- A transform picks up the opaque pixels of its area, clears it and puts
  them down at their new places. They may land outside the area, over what
  is there; what lands off the canvas is lost. Without `--region` the area
  is the canvas, so `flip h` mirrors across the canvas center.
- `rotate` turns an area about its center. `rotate 90 --all` turns the
  canvas too, so a 32x16 document becomes 16x32.
- `shift --wrap` wraps inside the area.
- `shear h` keeps the area's bottom row and moves the rows above it right
  (negative `k`: left); `shear v` keeps the left column and moves the ones
  right of it down (negative: up). `--step` is the number of rows or columns
  that move together. To plant a lean on a sprite's feet, give a `--region`
  that ends at them.
- `scale` grows an area around its center. `--all` multiplies the canvas
  size.
- `--move-markers` moves the regions and anchors that lie in the area. When
  only some frames' pixels move, anchors get a position for those frames and
  regions stay, as they have no per-frame position. A canvas that changes
  size (`scale --all`) and a quarter turn of the document (`rotate 90 --all`,
  `rotate 270 --all`) always take the markers along.
- `--all` also moves the symmetry axes with the document, except for
  `shear` and `shift --wrap`. A flip or rotation turns its lights too.
- `resize` and `crop` change the canvas of every layer and frame, and the
  regions, anchors and symmetry axes move with the content.

There is no rotation by other angles. It is rarely worth it at small sizes.

## Recolor and variants

See [palettes.md](palettes.md#variants-done) [done].

## Animation helpers [done]

They change layers in several frames at once. The frames must exist:
`frame add --dup` copies the last one.

| Op | What each frame gets |
| --- | --- |
| `frame shift-layer <layer>... <dx,dy>` | what it has, moved by `dx,dy` |
| `tween <layer>... <dx,dy>` | the **first** frame's picture of the layer, moved along the way: not at all in the first frame, by all of `dx,dy` in the last |
| `anim bob <layer>... [--by 0,-1]` | what it has, moved up and back down |
| `anim breathe <layer>... [--split-row 18]` | what it has, with the upper part a pixel lower in half of the frames |
| `anim blink <part> <at>...` | the part of a closed eye over each eye |

- **`--frames`** is a frame, a range `0-3`, `tag:<name>` for every frame of a
  tag, or `all`, which is the default. For `anim blink` the default is the last
  frame, because eyes that are closed in all of them don't blink. A frame that
  the document lacks is `unknown_frame`, with a hint that says how many to add,
  and a motion over one frame is `usage`.
- **Only these frames change.** `shift --frame 2` moves every frame that
  shares a cel with frame 2. The helpers give a frame that changes pixels of
  its own, and the frames that aren't named keep their look. When all frames
  that share a cel are to look the same afterwards, they keep sharing it.
- **They add up**, except `tween`: a bob after a blink moves the closed eyes
  too. `tween` starts from the first frame each time, so running it again with
  other numbers replaces the motion. It warns when a frame had another picture
  than the first one. An empty first frame is `usage`.
- **Whole pixels.** A half goes to the farther pixel, or to the nearer one when a bob
  or a breath comes back. `--ease` is `linear`
  (default), `in` (starts slow), `out` (ends slow) or `in-out`.
- **`anim bob`** starts and ends slowly. Over 4 frames it is rest, up, up, rest,
  and over 8 it is up in the middle 4. The first frame is always at rest.
- **`anim breathe`** has the rhythm of a bob of one pixel. One row disappears,
  everything above it sinks by a pixel, and the feet stay. The row is the one
  most like the row above it, from the middle of the figure to three quarters
  down; of equal ones, the one nearest to the waist. It is one row for all the
  layers and frames of the call, so **name every layer of the figure**: a head
  that is left out comes apart from the body. A figure under 4 rows is `usage`.
  **`--split-row 18`** names the canvas row that disappears, for a figure where the rule takes a
  belt or a pattern. It can be any row of the figure but its first, of a small figure
  too; another row is `usage`.
- **`anim blink`** puts the part on the active layer, or on `--layer`.
  `--align` is that of `stamp`. An anchor is read in each frame, so it can
  follow a head that moves. Clear pixels of the part leave what is there, and
  symmetry doesn't mirror it: name both eyes. Blink before you bob or breathe,
  or give those `--move-markers`.
- **`--move-markers`**, on `frame shift-layer`, `tween`, `anim bob` and `anim breathe`,
  moves the anchors along, so that a sword stamped at `@hand` follows. It means what it
  does for the [transforms](#transforms-done): all anchors in the area that moves,
  whatever layer they are for, get a position in the frames that move. The area is the
  canvas, and for `anim breathe` the rows above the one that goes. Regions move only
  with a `frame shift-layer` of every frame. An anchor that would leave the canvas is
  `out_of_bounds`. A `tween` gives the anchors their place in the first frame, moved, so
  running it again replaces it.
  When several calls move one figure, such as a body that breathes and a sword that bobs
  along, give the flag to **one** of them, or the anchors move twice.
- **Without the flag, an anchor that stays behind is a warning**: one on or next to a pixel
  of the layers that move, unless a layer above them, which stays, has one there too. An anchor
  that has a place of its own in that frame, from `anchor set --frame` or from another call,
  gives no warning. The warning can't know what the anchor is for, such as a hand
  below the row that goes in a breath: `anchor set hand 9,12 --frame 1` places a single one.
  A `tween` with the flag warns when it replaces such places of anchors that aren't on its picture.
- A layer that is empty in a frame that should move, and pixels that leave the
  canvas, are warnings. A locked layer is `layer_locked`. No helper changes how
  long a frame shows.

Viewers show the frames before and after as ghosts with `onion` [done].

## Tile mode [done]

A tile is drawn once and laid side by side, so its left edge touches its own
right edge. Tile mode makes the canvas behave like that while you draw.

`pxo new wall.pxo --size 16x16 --tile xy`, or `pxo tile xy` in a document that
exists, says where the canvas repeats: `x` (left to right), `y` (top to
bottom) or `xy`. `pxo tile off` ends it. It is stored in the document
(`[meta] tile`), so it holds for every later command, and it changes no pixel.

- **Shapes go on at the opposite edge**: `line`, `polyline`, `rect`, `ellipse`,
  `circle`, `poly`, `gradient`, `dither`, `erase`, `grid` and `stamp`, and the areas
  that `fill` floods. In `x` or `y` mode the other two edges clip as always.
- **`outline`, `shade` and `highlight` see the art repeated**: no edge and no shadow is
  drawn where a shape goes on across the seam. A tile without an empty pixel
  sticks out nowhere, so `shade` and `outline --inner` change nothing on it.
- **`aa` softens steps across the seam** like any other.
- **Mirrored pixels wrap too**, when symmetry is on.
- **Where a shape overlaps itself**, the part that is on the canvas wins, and
  then what was drawn first. A shape can reach 1024 pixels beyond the canvas;
  what is farther out is cut off.
- **These stay on the canvas**: `px` and the start of a `fill`, where
  a point outside is still `out_of_bounds`, and regions, masks and
  anchors.
- **Patterns of `dither` and `gradient --dither`** continue across the seam only when the
  canvas is a multiple of the pattern (2, 4 or 8 pixels). A call that draws on both
  sides of an edge where that shows gets a **warning** with the number and, when there is
  one, a pattern that fits. What counts is what was drawn there: half and half is a
  checkerboard with every pattern, which fits every even size. Along its
  direction a gradient that ends at the edge starts over there anyway, so that edge
  gets no warning. Two calls that meet at the edge get none either.
- **A region or a part never reaches over the edge**, because it is one rectangle on the
  canvas. For a stone that lies on the seam, `shift 8,0 --wrap` it to the middle, `part
  save` it, and shift back.
- **To keep one call from wrapping**, run `tile off` before it and `tile xy` after it. There
  is no flag for that. An imported tile isn't in tile mode either: run `tile xy` once.
- **Transforms don't wrap** by themselves: `shift` still needs `--wrap`.
  `rotate 90 --all` turns `x` into `y`.
- `look` adds a `repeat 3x3` picture, and `watch` and the web viewer show the
  tile nine times with `t` ([live-view.md](live-view.md)).
- The lint rule [`seam`](lint.md#how-seam-reads) looks for edges that don't meet, and
  the rules about shapes and lines [read the tile repeated](lint.md#lint-in-tile-mode-done).

### Autotile [done]

A terrain such as grass needs another tile for each set of neighbors that are
grass too. `pxo tileset autotile <layer> -o <out.pxo>` makes them from five
tiles drawn in a row, so for 16x16 tiles from an 80x16 canvas:

| Tile | The terrain |
| --- | --- |
| island | has an edge on all four sides |
| column | goes on above and below |
| row | goes on left and right |
| cross | goes on at all four sides, but not diagonally: a notch in each corner |
| fill | goes on everywhere |

- Each tile of the sheet is put together from four **quarters**, cut at half
  the width and height (rounded down). A quarter looks at the three neighbors
  at its corner: both sides and the diagonal give `fill`, both sides `cross`,
  only the one above or below `column`, only the one beside `row`, none `island`.
- **`blob47`** (default) looks at all 8 neighbors. A diagonal one matters
  only when both sides next to it have the terrain, which leaves 47 tiles, in 8
  columns and 6 rows with the last cell empty. **`wang16`** looks at the 4 sides
  only: 16 tiles, 4x4. Two sides next to each other always give `cross`, so
  `fill` isn't used. Bends and junctions of a path one tile wide are then closed,
  and a wide area gets a notch where four tiles meet, which `blob47` doesn't.
- A tile's **mask** has a bit for each neighbor, clockwise from the top: `n`=1,
  `ne`=2, `e`=4, `se`=8, `s`=16, `sw`=32, `w`=64, `nw`=128 for `blob47`, and
  `n`=1, `e`=2, `s`=4, `w`=8 for `wang16`. The tiles are in the order of their
  masks. `--json` lists them ([cli.md](cli.md#tilesets-done)).
- The sheet is a **new document** with one layer, named like the terrain's, and
  the palette, ramps, variants, light and lint settings of the first. The rule
  `silhouette-noise` is off in it, because the notches of tiles that have nothing to do
  with each other meet on the sheet and look like holes. It isn't in tile mode. Touch up single tiles there, and `export` it. Running
  the command again needs `--force`, which replaces what was touched up.
- Only the named layer is read, in the active frame or `--frame`. An
  empty tile that the template needs is a warning.
- **Tiles that don't fit together are a warning** too, with how many rows or
  columns differ and the first pixel that does, in both tiles. Only the tiles that the
  template puts together are compared:

  | Place | Compared with each other |
  | --- | --- |
  | the middle, between left and right halves | island and row; column, cross and fill |
  | the middle, between upper and lower halves | island and column; row, cross and fill |
  | the left and the right edge | row and cross |
  | the top and the bottom edge | column and cross |

  In the middle a row or column fits when one of the two pixels at the cut is the same in both
  tiles, because the halves then meet as they do in one of them. It doesn't when the pixel
  across the cut differs in the next row or column: that is a diagonal line. At an edge the
  pixels must be the same. A column, a row or a fill that doesn't fit beside **itself** is found as
  [`seam`](lint.md#how-seam-reads) does it. An empty tile isn't compared, and `wang16`
  leaves out the fill.
- **`--preview map.png`** also draws a made-up map with every tile of the sheet, on
  the gray of `look` and enlarged up to 8 times while it fits 1024 pixels (the map of large tiles is larger than that): a wide area,
  holes, bends and paths one tile wide. The map is always the same. It replaces the file
  that is there, and `--dry-run` writes neither file.
