# Shading

How to give flat shapes volume with a light direction, by command and by hand.

Work in this order: flat colors, then outline, then shade, then small fixes by hand.

```sh
pxo new orb.pxo --size 16x16
pxo ramp gen moss '#5a9e3c' --steps 5
pxo circle 8,8 6 moss
pxo outline --selective --light top-left
pxo shade --light top-left
pxo highlight
pxo look --critique
```

- **One light for the whole sprite.** The document remembers the last `--light`, and `lint` reports `light-inconsistency` when pixels disagree with it. For a lamp or a glow, `shade --region-light %face=right` lights one region from its own side, and later `shade` calls remember that too (`--region-light none` forgets it). The light changes along a hard edge at the region's border, on every layer you shade, so keep the region tight around the part: a face region that reaches into the hat cuts a line through it. `highlight` and `outline --selective` follow these lights too, once they are stored: with a region light, run `shade --region-light` first and `outline --selective` after it. For a layer the lamp doesn't reach, such as that hat, add `--no-region-lights` to the call.
- **Shade a flat shape once.** `shade` moves each pixel along its ramp, so a second call moves it again. To try another look, `undo` first.
- `--style hard` (the default) gives three clean levels. `soft` gives five with a dithered border, for shapes over about 24 px. `rim` only lights the edge, for flat, graphic styles.
- `--strength` above 1 moves further along the ramp. A ramp of 3 steps has no room for it.
- **Shade each part on its own.** Put the head, body and arms on separate layers, or limit a call with `--mask %head`. A shape is inflated like a ball, so an arm that touches the body on the same layer is lit as one lump with it.
- `--occluder %brim --shadow 2` casts a shadow from a region, such as a hat over a face.
- `highlight` puts the lightest step on the few edge pixels that face the light most directly.
- `ink` pixels and dark outlines stay as they are.
- `aa`, run last, softens long curves, shallow lines and outlines with one in-between pixel per step, in colors the palette has. Steps shorter than 3 px and edges against transparent pixels stay as they are. It helps long shallow lines and large curves. At 16 to 32 px it changes little and can leave a lone dark pixel, so compare with `look` and `undo` it if it doesn't help. It works within one layer.

## Boxes and cylinders

`shade` makes a chest or a wall look like a pillow. Give each plane one flat step instead: with light from the top left, the top is lightest, the front is the base and the right side is darkest. Add a 1-px lighter line along the edge that faces the light.

```sh
pxo new crate.pxo --size 16x16
pxo run -f crate.pxo -m "a crate, by plane" <<'EOF'
ramp gen wood #a86838 --steps 4
rect 2,3 12,11 wood
rect 2,3 12,3 wood+1
rect 12,6 2,8 wood-1
outline --color ink
EOF
```

A cylinder gets vertical bands: light a third of the way in from the lit side, darker toward both edges, darkest on the far one.

## By hand

- Put shadows where the form turns away from the light: under a chin, below a belly, on the far side of a cylinder. Use `moss-1` and `moss+1` for one step darker and lighter.
- Keep each level one connected patch with a smooth border. Do not trace the outline inward ring by ring: that is pillow shading.
- Materials differ in contrast. Metal and glass jump from dark to light with a small hard glint. Cloth and skin use close steps and no glint.
- Dither sparingly (`dither`, `gradient --dither`). It suits large areas such as skies; on a small sprite it reads as noise.
- Under symmetry a light you draw by hand is mirrored too. Turn it off with `sym off` before shading by hand.

## A set in one style

Good sprites still look wrong together when one has an ink outline and the next a soft one. Decide these once per game, before the second sprite:

- **Outline**: ink all around, *or* `outline --selective`. Never both in one set.
- **Light**: one direction, and one `--style` of `shade`.
- **Ramps**: one per material, shared. The steel of the sword is the steel of the knight.
- **Scale**: one pixel size. Draw a big thing on a bigger canvas; don't enlarge a small one.

Keep the colors in a document that has no drawing in it:

```sh
pxo new style.pxo --size 32x32
pxo run -f style.pxo -m "the style of this game" <<'EOF'
ramp gen steel #8c9cb4 --steps 5
ramp gen wood #a0602c --steps 5
ramp gen gold #d8a038 --steps 3
EOF
```

Start each sprite as a copy of that file (`cp style.pxo sword.pxo`), and `resize` it if it needs another canvas. When a color changes in `style.pxo`, run `pxo palette sync sword.pxo style.pxo` for each sprite: colors are matched by name.

Draw what several sprites share, such as a door, once, as a part: `pxo stamp house.pxo:door 4,8` takes it from another document. `pxo part import house.pxo:door` keeps a copy, and `pxo part sync house.pxo` renews it. Read the warnings: they say which colors had no match.

If the project has sprites already, take the ramps, light and outline from them. Before you call a new sprite done, look at it next to an old one.

<!-- generated by pixopher, do not edit -->
