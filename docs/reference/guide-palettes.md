# Palettes

How to choose colors, build ramps and make recolored variants.

A document starts with 16 named colors and the ramps `blue`, `gray`, `green` and `warm`, or with another built-in palette. `pxo palette list` prints what it has. Use the colors the user names; otherwise [choose a palette](#choosing-a-built-in-palette) and add ramps for the materials the sprite needs.

```sh
pxo new gem.pxo --size 16x16
pxo palette add k '#ffe0c0' cream
pxo ramp gen ruby '#c02840' --steps 4 --hue-shift 12
pxo ellipse 8,8 6,6 ruby
pxo shade --light top-left
pxo palette list
```

- **Plan by material.** One ramp each for skin, cloth, metal and so on, with 3 to 5 steps. Share the darkest color between ramps to save colors and tie the sprite together.
- `ramp gen` makes the entries `ruby_0` (darkest) to `ruby_3` and the ramp `ruby`. Default: 5. The result has the ramp's keys, also when a script made it. `ramp add` makes a ramp from entries you already have, dark to light: `pxo ramp add rust plum red coral`.
- A ramp's **base** is the step its bare name means. `palette list` shows it in brackets: `ramp warm p r [c] y`. Fill shapes with the base, so there is room to go darker and lighter. `ramp add --base` chooses it.
- **`shade`, `highlight` and `outline --selective` need ramps.** They move a pixel along its own ramp, and leave a color that is in no ramp alone. Put one into a ramp with `ramp gen cloth KEY`, then `palette tidy`.
- **Neighbors on a ramp must differ clearly.** `lint` reports `low-contrast-ramp` when two steps look the same at real size.
- Avoid raw hex while drawing. Each new hex adds an unnamed palette entry, and `lint` reports it as `off-palette`.
- `palette tidy` names those colors after how they look (`dark_red`) and merges equal ones, without changing the drawing. `--unused` also drops the ramps and colors you never drew with: leave it for the end.
- `palette set NAME COLOR` changes a color everywhere at once, also after drawing.
- Pure black and pure white are harsh; the default `ink` and `white` are tinted.

## Variants

A variant is the same sprite in other colors, such as a blue potion next to a green one. It stores only the colors that differ.

```sh
pxo variant add ice --swap ruby=blue
pxo look --variants
pxo export 'gem-{variant}.png' --variants all
```

`pxo recolor ruby=blue` repaints the pixels themselves. Both ways map step to step, so the two ramps need the same number of steps.

## Choosing a built-in palette

The first that fits:

1. The palette the user names.
2. One whose tags or "good for" match the user's words: "retro" is `retro-console`, "cozy" is `warm` or `muted`.
3. One of a fitting size: 4 to 16 colors for a sprite up to 32x32, 32 to 64 for a scene.
4. `default`.

When several fit, prefer the one whose "good for" is closest, then the smaller one.

| Name | Colors | Tags | Good for |
| --- | --- | --- | --- |
| `default` | 16 | bright, all-purpose | any sprite; the balanced set that new documents start with |
| `1bit` | 2 | 1-bit, high-contrast | icons, silhouettes and dithered art in two colors |
| `aap64` | 64 | earthy, all-purpose | scenes of natural materials: rock, sand, wood, skin, grass and water |
| `apollo` | 46 | muted, all-purpose | moody scenes and characters with smooth, natural ramps |
| `axulart32` | 32 | bright, retro-console, all-purpose | handheld-console style characters, magic and clear skies |
| `db16` | 16 | muted, earthy, all-purpose | natural game art, such as dirt, stone, plants and characters, in few colors |
| `db32` | 32 | muted, earthy, all-purpose | game sprites and tiles of many materials: wood, skin, plants, water and stone |
| `ember` | 8 | warm, high-contrast | fire, lava, autumn and sunset sprites |
| `endesga32` | 32 | bright, high-contrast, all-purpose | vivid characters, items and effects with strong outlines |
| `endesga64` | 64 | bright, high-contrast | large, saturated scenes with glow, magic and many materials |
| `frost` | 8 | cool | ice, water, night and winter sprites |
| `gameboy` | 4 | 4-shade, retro-console | sprites in the look of an early handheld console |
| `na16` | 16 | muted, warm | cozy scenes and characters with soft contrast in few colors |
| `pastel` | 8 | pastel, bright | cute, soft characters, sweets and flowers |
| `pico8` | 16 | bright, high-contrast, retro-console | small, loud game sprites and icons that must read at a glance |
| `resurrect64` | 64 | warm, all-purpose | rich scenes and characters, and painterly shading with long ramps |
```sh
pxo palette library na16
pxo new fox.pxo --palette na16
pxo ellipse 16,16 9,7 fire -f fox.pxo
pxo palette load db16 --remap -f fox.pxo
```

- Each has ramps, so `shade` works at once. From 16 colors up most are materials, such as `skin`, `leaf`, `water` and `fire`. `palette library NAME` shows them.
- The dark color for outlines is `ink` in all of them.
- **A color can be in several ramps.** `shade` uses the one it is the base of, else the first by name. So fill with a ramp's name (`skin`), and white fur or cloth with `bone` where there is one.
- When you change palettes, a ramp of the drawing that stays keeps its name, and the new palette's comes as `fire_db16`. `--remap --match-ramps` repaints `fire` in the new `fire`. Keys can differ from the library's: run `palette list` before you draw on.
- **Stay in one palette**, so that everything looks lit by the same light. Use 3 to 5 steps for each material. `lint` reports `many-colors` when a small canvas has too many.

## Palettes from elsewhere

```sh
pxo palette save gem.gpl -f gem.pxo
pxo new hero.pxo --palette gem.gpl
pxo ellipse 8,8 6,6 cream -f hero.pxo
pxo palette load '#1a1c2c=ink,#b13e53=red,#ffcd75=gold' --remap -f hero.pxo
```

- Files can be `.hex`, `.gpl`, `.pal`, `.ase`, or a `.png` with one pixel per color. A list of hex colors works in their place, with a name after `=` when you want to choose it.
- `palette load` keeps the colors you have already drawn with, so the sprite looks the same. `--remap` repaints it with the closest new colors, and keeps the steps of a ramp apart where it can. Look at it, and read the warnings: close shades can become one.
- A palette file holds no ramps. An old ramp stays when you drew with two or more of its steps; a warning names each one that goes though you had drawn with it. With `--remap` it stays when its new colors still go from dark to light. Add `--ramps auto` to have the colors grouped by hue (`blues`, `browns`), then run `palette list` for the new keys and ramps. It is a guess: where it is off, `ramp add` your own.
- `palette save` is a command of its own, not a script line; over MCP it is `pixopher_export` with such a file name, where a `.png` is the drawing. `.gpl` and `.ase` keep the names; `.hex`, `.pal` and `.png` hold just the colors.
- Over 82 colors need two-character keys: `palette widen` doubles every key (`o` becomes `oo`).

## Images

```sh
pxo import photo.jpg photo.pxo --pixelate 48x48 --palette quantize:16 --ramps auto
pxo import knight@4x.png knight.pxo --detect-scale
pxo layer import sketch.png sketch --reference --pixelate 16x16 -f hero.pxo
```

- Pixel art keeps its own colors by default. It is often saved enlarged: `--detect-scale` brings it back to its real size. Give a JPEG `--palette quantize:N` too, because saving it made many near-equal colors. For a photo or a painting use `--pixelate` and `--palette quantize:N` together.
- `import` makes a document, from an animation with `--frames` or a sprite sheet with `--sheet 8x1`. `layer import` adds a layer to one, in the document's own colors unless you pass `--palette keep`, and works in a script.
- `--reference` makes it a picture to draw over: faint, locked, below everything. You see it in `look`, and it stays out of `export`, `lint` and `show --composite`. `show --layer sketch` reads its pixels. When you are done, leave it, or `layer unlock sketch` and `layer rm sketch`.
- An import is a start, not a finished sprite. Lines thinner than half a new pixel are lost, so redraw them. Automatic ramps can join two materials: check `palette list` before you `shade`. Clean it up: `look`, then `lint`, then fix stray pixels and outlines by hand.

<!-- generated by pixopher, do not edit -->
