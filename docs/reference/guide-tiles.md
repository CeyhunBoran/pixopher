# Tiles

How to draw a tile that repeats without a visible edge, and all the tiles a terrain needs in a game.

## A tile that repeats

`--tile` says where the canvas repeats: `xy` for a floor or a wall, `x` for a strip of ground seen from the side, `y` for a rope or a ladder. Drawing then goes on at the opposite edge, so **draw over the edge on purpose**: what crosses it hides the seam.

```sh
pxo new wall.pxo --size 16x16 --tile xy
pxo run -f wall.pxo -m "bricks" <<'EOF'
ramp gen brick #b0553c --steps 5
rect 0,0 16,16 brick-2
rect 0,0 15,7 brick
line 0,0 14,0 brick+1
line 0,6 14,6 brick-1
--- this brick runs over the right edge
rect 8,8 15,7 brick
line 8,8 22,8 brick+1
line 8,14 22,14 brick-1
EOF
pxo look -f wall.pxo
pxo lint -f wall.pxo
```

- `look` adds a `repeat 3x3` picture. **Judge the tile there**, not alone. The key `t` shows the same in `watch` and in the browser.
- Shapes, lines, `erase`, `grid`, `fill`, `stamp`, `gradient`, `dither`, `outline`, `shade` and `highlight` wrap. `px`, the start of a `fill`, `--mask` and regions stay on the canvas. `shift 8,8 --wrap --all` moves the seam to the middle, where you can see it and draw over it.
- **No landmark.** One bright stone in a tile makes a dotted grid of bright stones. Spread the detail evenly, keep its contrast low, and leave the strong colors to the characters.
- **No long straight lines** in grass, sand or stone, because they join up into stripes. Bricks and planks want them.
- `shade` needs shapes with empty pixels around them. On a full tile nothing sticks out, so it changes nothing: shade the stones on a layer of their own, above the ground. Leave a gap between stones over the edge too, or two are shaded as one lump.
- `lint` has a rule for it: `seam` finds an edge where the colors jump more than they do inside the tile. It can't see everything, so look too. The rules about lines, outlines and shading read the tile repeated.
- A `dither` over the edge needs a tile that is a multiple of its pattern: 8x8 and 16x16 always fit. A warning says when it doesn't.
- `tile xy` turns it on for a document that exists, and `tile off` turns it off.

## A terrain that ends

Where grass meets dirt, each tile depends on which neighbors are grass too: 47 tiles with the inner corners. Draw five, side by side, and `tileset autotile` puts the others together from their quarters.

| Tile | Shows the terrain |
| --- | --- |
| island | alone, with an edge on all four sides |
| column | going on above and below, edges left and right |
| row | going on left and right, edges above and below |
| cross | going on at all four sides, with a notch in each corner |
| fill | everywhere, no edge |

For 16x16 tiles that is an 80x16 canvas, **without** `--tile`.

```sh
pxo new grass.pxo --size 80x16
pxo run -f grass.pxo -m "five grass tiles" <<'EOF'
layer rename main grass
--- the dark edge: island, column, row, then cross and fill
rect 2,2 12,12 teal
rect 18,0 12,16 teal
rect 32,2 16,12 teal
rect 48,0 32,16 green
--- the grass inside it, up to the border where the terrain goes on
rect 3,3 10,10 green
rect 19,0 10,16 green
rect 32,3 16,10 green
--- round corners for the island
px 2,2 . 13,2 . 2,13 . 13,13 .
px 3,3 teal 12,3 teal 3,12 teal 12,12 teal
--- a notch in each corner of the cross
rect 48,0 3,3 teal
rect 61,0 3,3 teal
rect 48,13 3,3 teal
rect 61,13 3,3 teal
erase 48,0 2,2
erase 62,0 2,2
erase 48,14 2,2
erase 62,14 2,2
--- light on the edges that face up
line 4,3 11,3 lime
line 32,3 50,3 lime
line 61,3 63,3 lime
--- the same blades at the same place in every tile
part add blade l,l
stamp blade 5,6
stamp blade 21,6
stamp blade 37,6
stamp blade 53,6
stamp blade 69,6
stamp blade 10,9
stamp blade 26,9
stamp blade 42,9
stamp blade 58,9
stamp blade 74,9
EOF
pxo look -f grass.pxo
pxo tileset autotile grass -f grass.pxo -o grass-tiles.pxo --preview grass-map.png --json
pxo export grass-tiles.png -f grass-tiles.pxo
```

- **Edges must line up.** Keep the same distance from the border in all five tiles, here 2 px, and the notch as deep as the edge is.
- **The middle must match.** A tile is cut at its middle, 8 px here, and its quarters come from different tiles. What touches the two middle lines must be the same in all five.
- **A warning names the first pixel** where two tiles don't fit, in both of them. Repair it in the five tiles, not on the sheet. One or two rows in a texture such as speckled grass can be harmless: the map shows it.
- **Look at the map** that `--preview` draws: a wide area, holes, bends and paths one tile wide, with every tile. The sheet alone doesn't show whether they fit.
- Draw the edges yourself, as here. `outline` and `shade` see the five tiles as one picture and would put an edge where the terrain should go on.
- `--json` gives each tile's `rect` on the sheet and the `neighbors` it is for: `n`, `ne`, `e` and so on clockwise. A diagonal counts only when both sides next to it are there. `mask` is the same as a number: bit 0 is `n`, bit 7 is `nw`.
- `--template wang16` makes 16 tiles from the four sides only, for paths, pipes and fences one tile wide, or a game that knows only the sides. It draws every inner corner, so a wide area gets a notch where four tiles meet: take `blob47` there. The fill tile isn't used, but its place has to be there.
- The sheet is a new document. Touch up single tiles there; running the command again needs `--force` and replaces them.
- Leave the ground under the terrain empty, or draw it on another layer: only the layer you name is used.

<!-- generated by pixopher, do not edit -->
