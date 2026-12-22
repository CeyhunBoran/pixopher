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
- `ramp gen` makes the entries `ruby_0` (darkest) to `ruby_3` and the ramp `ruby`. `ramp add` makes a ramp from entries you already have, dark to light: `pxo ramp add gold plum coral yellow`.
- A ramp's **base** is the step its bare name means. `palette list` shows it in brackets: `ramp warm p r [c] y`. Fill shapes with the base, so there is room to go darker and lighter. `ramp add --base` chooses it.
- **`shade`, `highlight` and `outline --selective` need ramps.** They move a pixel along its own ramp, and leave a color that is in no ramp alone.
- **Neighbors on a ramp must differ clearly.** `lint` reports `low-contrast-ramp` when two steps look the same at real size.
- Avoid raw hex while drawing. Each new hex adds an unnamed palette entry, and `lint` reports it as `off-palette`.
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
