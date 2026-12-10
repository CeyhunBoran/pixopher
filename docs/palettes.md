# Palettes and color

pixopher is **palette-first**. Every document has a palette of named entries,
and entries can be grouped into **ramps**: ordered shades from dark to light.
Raw hex colors are allowed but discouraged (see
[file-format.md](file-format.md#palette-keys)).

There are three reasons for this design:

1. **Consistent style.** Agents that pick random hex values produce muddy
   art. A small palette forces coherence.
2. **Smart operations.** Shading, outlining (selective outline), recoloring
   and variants all work by moving along or swapping ramps.
3. **Readable grids.** One key per color makes `show --grid` and the `.pxo`
   format readable.

## Color syntax (everywhere a color is accepted) [done]

| Form | Example | Meaning |
| --- | --- | --- |
| Palette key | `o` | entry with key `o` |
| Palette name | `ink` | entry named `ink` |
| Ramp name | `skin` | the ramp's base step (`--base`, default: middle step) |
| Ramp step | `skin:0`, `skin:-1` | ramp `skin`, index from dark (0) or from light (-1) |
| Ramp relative | `skin+1`, `skin-1` | one step lighter/darker than the ramp's *base* step |
| Hex | `#f80`, `#ff8800`, `#ff880080` | raw color (creates an auto palette entry) |
| Transparent | `.`, `transparent`, `none` | alpha 0 |

Ambiguity rule: a single character (two with `key_width = 2`) is a key
first. A word is a palette entry name first, then a ramp name.
A hex color that exactly matches an entry resolves to it, and any hex with
alpha 0 is transparent. Ramp steps out of range fail with `invalid_color`,
and unknown names fail with `unknown_color`.
`key:` and `name:` prefixes (`key:o`, `name:o`) force one interpretation.
Errors suggest the closest name in their hint (message `unknown color "inc"`,
hint `did you mean "ink"?`).

Shell note: `#` starts a comment in shells, so quote hex colors in shell
commands (`'#ff8800'`). Batch scripts don't need quotes.

## Palette commands

```
pxo palette list                       # keys, names, hex, ramps; --json   [done]
pxo palette add k '#ffcc99' skin       # key, color, name   [done]
pxo palette set skin '#ffd0a0'         # change a color (all pixels using it change)   [done]
pxo palette rename skin flesh          # [done]
pxo palette rm k [--replace o]         # remove; pixels using it are remapped or the command fails   [done]
pxo palette load endesga32             # built-in or file (.hex .gpl .pal .ase .png strip)
pxo palette save my.gpl
pxo palette tidy                       # merge duplicates, name auto entries, drop unused (with --unused)
pxo palette widen                      # key width 1 → 2, doubling every key (o → oo), D56   [M9]
pxo ramp add skin S s t [--base s]     # [done]
pxo ramp gen skin '#e0a070' --steps 4 --hue-shift 12 --keys "S s t T"   # [done]
pxo ramp rm skin                       # [done]
```

Entries are picked by key or name (`key:` and `name:` force one); ramp steps
and hex colors don't pick an entry. `add` and `set` take `#hex` colors.
Removing an entry renumbers the entries after it on every cel and part. It
fails with `in_use` while the entry is a ramp step or a variant override, or
while pixels use it and no `--replace` is given. A taken key or name is
`already_exists` (D53).

`palette list --json` is one line (wrapped here):

```json
{"ok": true, "key_width": 1,
 "entries": [{"key": "o", "name": "ink", "color": "#1a1c2c"}, {"key": "g", "name": "glass", "color": "#38b764"}],
 "ramps": {"glass": {"steps": ["o", "g"], "base": 0}}}
```

Without `--json` it prints one line per entry, then one per ramp with the
base step in brackets:

```
o  #1a1c2c  ink
g  #38b764  glass
ramp glass  [o] g
```

Writers quote palette keys that are not bare TOML keys. Bare keys are
`A-Za-z0-9_-`. Every other key, `.` included, is quoted.

## Ramp generation [done]

`ramp gen skin <base> --steps n --keys "..."` creates n palette entries named
`skin_0` (darkest) to `skin_<n-1>`, using the given keys or free ones, plus a
ramp `skin` over them. It builds a pixel-art-style ramp from a single base
color in OKLCH space (D120):

- **The base color is one of the steps**, unchanged, and is the ramp's base,
  so `skin` and `skin+1` mean what you expect. It takes the middle step,
  unless it is too dark or light for even steps on both sides, and then it
  moves toward that end.
- **Lightness** steps are even, about 11 on the 0 to 100 OKLab scale.
- **Hue shifting**: each step darker turns `--hue-shift` degrees (default 10,
  0 to 60) toward blue-purple, and each step lighter toward yellow, by the
  shorter way and never past it. A gray base stays gray.
- **Chroma** drops a tenth of the base's per step away from it, so shadows and
  highlights don't get over-saturated.
- **Minimum ΔE** between neighbors: at least the document's `[lint]`
  `low_contrast_delta_e`, else 8 (`lint.DefaultLowContrastDE`; D112). The
  steps move apart or closer to keep it. When `--steps` colors can't, it is a
  `usage` error that says how many fit.

`<base>` is any color: `'#e0a070'`, or a palette color such as `green`, which
the new entries copy. `--steps` is 2 to 16 and defaults to the number of
`--keys`, else 4. A ramp or entry name that is taken is `already_exists`, and
so is a taken key.

## Variants [done]

A variant is a named set of palette overrides. Pixels are never duplicated.

```
pxo variant add night --ramp glass='#29366f,#3b5dc9,#41a6f6' --set shine='#94b0c2'
pxo variant add winter --swap leaves=snow            # give ramp leaves the colors snow has
pxo variant list
pxo variant rm winter
pxo export out/potion-{variant}.png --variants all
pxo look --variants
```

- A flag can't be given twice, so each takes several pairs separated by
  spaces inside quotes: `--ramp 'glass=#111,#222,#333 liquid=#444,#555,#666'`,
  `--set 'shine=#fff ink=#000'`, `--swap 'leaves=snow bark=stone'`.
- `--ramp` takes one `#hex` color per step, darkest first. `--set` takes a
  palette entry (key or name) and a `#hex` color. `--swap` takes two ramps of
  one length and copies the second's colors as they are now: a later change
  to that ramp doesn't change the variant.
- An entry overridden by `--set` takes that color even when an overridden
  ramp holds it too (D121).
- One variant can't override a ramp and an entry of the **same name** (the
  default palette's `blue` and `green` are both): they would be one key of
  the file's table. Give the color in the ramp's list instead. `variant add`
  says `usage`, and `palette rename` into such a pair `in_use`.
- `default` and `all` can't name a variant: `default` is the document's own
  palette, and `all` every variant.
- `variant list` prints one line per variant, such as `night  ramp
  glass=#29366f,#3b5dc9,#41a6f6  set shine=#94b0c2`. `--json` is one line
  (wrapped here):

```json
{"ok": true, "variants": {"night": {"ramps": {"glass": ["#29366f", "#3b5dc9", "#41a6f6"]},
 "set": {"shine": "#94b0c2"}}}}
```

`ramp rm` and `palette rm` fail with `in_use` while a variant overrides what
they would remove; `variant rm` frees it. A missing variant is
`unknown_variant`.

[`export`](export-import.md#variants-done) and [`look
--variants`](agent-workflow.md#look-letting-multimodal-agents-see-done) render variants.

## Recolor [done]

`pxo recolor` is the destructive cousin. It repaints pixels, or changes the
base palette:

```
pxo recolor glass=liquid            # every pixel using ramp glass now uses ramp liquid, step by step
pxo recolor R=o --region %flask     # remap a single key inside a region
pxo recolor ink=navy navy=ink       # all pairs apply at once, so this swaps
pxo recolor --variant night         # the palette takes night's colors
```

- Pairs repaint **every cel** of every layer and frame, hidden ones too, and
  the parts. With `--region`, only that area of every cel, and no parts.
  (`replace` is the one-cel command.)
- Two ramp names map step by step and need one length. Anything else is two
  colors in [color syntax](#color-syntax-everywhere-a-color-is-accepted-done);
  a key comes before a ramp of the same name, and a ramp on one side only is
  `invalid_color` unless an entry has that name. When two names are both
  ramps and entries, as `green` and `blue` are in the default palette, the
  ramps win: write `name:green=name:blue` for the entries. A `#hex` target
  that matches no entry adds one. Transparent can be a target (it erases) but not a source.
- A locked layer with pixels to repaint is `layer_locked`, and nothing is
  changed.
- `--variant` only changes palette colors, so it takes no pairs and no
  `--region`. The variant stays.

## Built-in palette library [wip]

`default` is **[done]** (D53): the 16 colors of Sweetie 16 by GrafxKid, with
the ramps `warm`, `green`, `blue` and `gray`, and keys that recall the names
(`o` ink, `r` red, `c` coral, `y` yellow, `l` lime, `g` green, `t` teal, `n`
navy, `b` blue, `s` sky, `i` ice, `w` white, `f` fog, `a` ash, `d` dusk, `p`
plum). `pxo new` starts from `default`; `--palette none` gives an empty
palette.

The rest is **[planned]**: ship a set of well-known, freely licensed palettes embedded in the binary.
Only palettes whose authors allow redistribution get included, and the
attribution goes in `palettes/README.md`. Candidates:

- `endesga32`, `endesga64`, `resurrect64`, `apollo`, `na16`,
  `db16`, `db32`, `pico8`, `gameboy` (4-shade green), `1bit`.
- Each built-in palette ships with **suggested ramps**, so shading works
  right away.

`pxo palette library` lists them with swatches (rendered in the terminal).
Each palette also carries metadata for agents (D87) **[planned, M10]**: its
color count, tags such as `warm`, `muted`, `retro-console` or `4-shade`, a
one-line "good for", and its ramps. `palette library --json` and
`pixopher://palettes` return it, and `guide palettes` gives the rule for
choosing: the palette the user names, else tags matching the request's style
words, else a size that fits the sprite (4-16 colors for small sprites,
32-64 for scenes), else `default`. There is no `palette suggest`. Tags come from a fixed list kept in this doc and checked by a test, and the metadata lives in each palette's own file (D88). A [lint](lint.md) rule flags a document that uses far more colors than its size suggests (D88).

Import formats: `.hex` (one hex per line), `.gpl` (GIMP), `.pal` (JASC),
`.ase`/`.aseprite` palette chunk, and a PNG strip (one pixel per color).
