# Palettes

How to choose colors, build ramps and make recolored variants.

A document starts with 16 named colors and the ramps `blue`, `gray`, `green` and `warm`. `pxo palette list` prints them. Use the colors the user names; otherwise start from these and add ramps for the materials the sprite needs.

```sh
pxo new gem.pxo --size 16x16
pxo palette add k '#ffe0c0' cream
pxo ramp gen ruby '#c02840' --steps 4 --hue-shift 12
pxo ellipse 8,8 6,6 ruby
pxo shade --light top-left
pxo palette list
```

- **Plan by material.** One ramp each for skin, cloth, metal and so on, with 3 or 4 steps. Share the darkest color between ramps to save colors and tie the sprite together.
- `ramp gen` makes the entries `ruby_0` (darkest) to `ruby_3` and the ramp `ruby`. The result has the ramp's keys, also when a script made it. `ramp add` makes a ramp from entries you already have, dark to light: `pxo ramp add gold plum coral yellow`.
- A ramp's **base** is the step its bare name means. `palette list` shows it in brackets: `ramp warm p r [c] y`. Fill shapes with the base, so there is room to go darker and lighter. `ramp add --base` chooses it.
- **`shade`, `highlight` and `outline --selective` need ramps.** They move a pixel along its own ramp, and leave a color that is in no ramp alone.
- **Neighbors on a ramp must differ clearly.** `lint` reports `low-contrast-ramp` when two steps look the same at real size.
- Avoid raw hex while drawing. Each new hex adds an unnamed palette entry, and `lint` reports it as `off-palette`.
- `palette tidy` names those colors after how they look (`dark_red`) and merges equal ones, without changing the drawing. `--unused` also drops the ramps and colors you never drew with: leave it for the end.
- `palette set NAME COLOR` changes a color everywhere at once, so you can tune colors after drawing.
- Pure black and pure white are harsh. The default `ink` and `white` are slightly tinted for that reason.

## Variants

A variant is the same sprite in other colors, such as a blue potion next to a green one. It stores only the colors that differ.

```sh
pxo variant add ice --swap ruby=blue
pxo look --variants
pxo export 'gem-{variant}.png' --variants all
```

`pxo recolor ruby=blue` repaints the pixels themselves. Both ways map step to step, so the two ramps need the same number of steps.

## Palettes from elsewhere

```sh
pxo palette save gem.gpl
pxo new hero.pxo --palette gem.gpl
pxo ellipse 8,8 6,6 cream -f hero.pxo
pxo palette load '#1a1c2c=ink,#b13e53=red,#ffcd75=gold' --remap -f hero.pxo
```

- Files can be `.hex`, `.gpl`, `.pal`, `.ase`, or a `.png` with one pixel per color. A list of hex colors works in their place, with a name after `=` when you want to choose it.
- `palette load` keeps the colors you have already drawn with, so the sprite looks the same. `--remap` repaints it with the closest new colors, and keeps the steps of a ramp apart where it can. Look at it afterwards, and read the warnings: close shades can become one.
- A palette file holds no ramps. An old ramp stays when you drew with two or more of its steps; a warning names each one that goes though you had drawn with it. With `--remap` it stays when its new colors still go from dark to light. Add `--ramps auto` to have the colors grouped by hue (`blues`, `browns`), then run `palette list` for the new keys and ramps. It is a guess: `ramp add` your own for each material, dark to light, where it is off.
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
