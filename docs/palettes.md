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
pxo palette library [name]             # the built-in palettes   [done]
pxo palette list                       # keys, names, hex, ramps; --json   [done]
pxo palette add k '#ffcc99' skin       # key, color, name   [done]
pxo palette set skin '#ffd0a0'         # change a color (all pixels using it change)   [done]
pxo palette rename skin flesh          # [done]
pxo palette rm k [--replace o]         # remove; pixels using it are remapped or the command fails   [done]
pxo palette load pico-8.hex [--remap]  # replace the palette: a file, a built-in or a list of colors   [done]
pxo palette sync style.pxo             # take over the colors of a shared document, by name   [done]
pxo palette save my.gpl                # .hex, .gpl, .pal, .ase or .png   [done]
pxo palette tidy [--unused]            # merge equal colors, name auto_ ones, drop unused with --unused   [done]
pxo palette widen                      # key width 1 → 2, doubling every key (o → oo)   [done]
pxo ramp add skin S s t [--base s]     # [done]
pxo ramp gen skin '#e0a070' --steps 4 --hue-shift 12 --keys "S s t T"   # [done]
pxo ramp rm skin                       # [done]
```

A key is one character, or two after [`palette widen`](#widen-done): a letter, a digit or a
sign, but not a space or any of `" ' \ # @ % : + - , . _`. That leaves 82 keys of one
character.

Entries are picked by key or name (`key:` and `name:` force one); ramp steps
and hex colors don't pick an entry. `add` and `set` take `#hex` colors.
Removing an entry renumbers the entries after it on every cel and part, which
doesn't count as changed pixels. It
fails with `in_use` while the entry is a ramp step or a variant override, or
while pixels use it and no `--replace` is given. A taken key or name is
`already_exists`.

`ramp add` takes its steps in the order given, and warns when they don't go
from dark to light, because `shade` would then light the wrong side. The
warning gives the order that does. It also warns when another ramp has the same base,
and says which of them [`shade`](drawing.md#shading-done) uses: the first by name, so a
`fur` around the base of `bone` is never used for that color. `ramp gen` makes colors of its own, so
its ramps can't share a base.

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

### Tidy [done]

`palette tidy` never changes how the drawing looks. It works in this order:

1. With **`--unused`**, a ramp goes when no pixel or part has a color of it and
   no variant recolors it or one of its steps.
2. **Equal colors are merged**: the same color with the same alpha, in the
   document's palette and in every variant. Two blacks of which `night`
   recolors one are two colors. The entry that stays is the one that is a
   ramp step or a variant color, else the one with a real name, else the
   earlier one; when both are steps or variant colors, both stay. A ramp step
   whose name was generated, by `ramp gen` (`gem_1`) or as an `auto_` one, takes
   the name of the entry that goes, if someone chose that (`ruby`). Colors
   that are only close are `lint fix`'s business (`near-duplicate-color`).
3. With **`--unused`**, entries that no pixel or part uses go, except ramp
   steps and variant colors. With nothing drawn that can be every color, and a
   warning says so.
4. **Every `auto_` entry gets a name** made from its color, used or not. That
   is what `off-palette` in [lint](lint.md) asks for.

### Generated names [done]

A color without a name is named after how it looks: `red`, `dark_red`,
`light_blue`, `brown`, `gray`. A see-through one starts with `clear_`
(`clear_red`), and a name that an entry or a ramp has gets a number
(`dark_red_2`), because a color argument finds an entry before a ramp.

- The words are `pink`, `red`, `orange`, `yellow`, `lime`, `green`, `teal`,
  `blue` and `purple` by hue, `brown` and `olive` for dark orange and dark
  yellow, and `black`, `gray` and `white` for colors with next to no hue.
- A light red is `pink`, and grays are also `dark_gray` and `light_gray`.
- `dark_` and `light_` are measured against the plain color of that word, so
  a plain yellow is `yellow` though it is lighter than a light blue.
- The limits are part of the behavior: a test holds a table of colors and
  their names.
- The number only keeps names apart: `dark_green_2` can be the darker or the
  lighter one, and a file without names can give `blue` in one document and
  `blue_2` in another. Names must be unique in a document, and numbering by
  lightness would rename colors that scripts already use when one is added. A
  ramp shows the order.

### Load [done]

```
pxo palette load <file|built-in|list> [--remap [--match-ramps]] [--ramps auto]
```

The new palette is the source's colors, in its order, with the source's
names. A color the document has already keeps its key, and its name if the
source has none for it. When an old color that stays has a name the source
gives to another color, the old one gets a number (`red_2`).
A color keeps its old name, too, when a variant recolors both it and a ramp
called like the new name, because a variant can't hold one name twice.

- **Without `--remap` the drawing looks the same.** Old colors that a pixel, a
  part or a variant uses stay, after the new ones. A ramp stays whole when at
  least two of its steps are drawn, so its other steps stay too, unless the
  palette would be full. The other colors go, and so does a ramp that loses a
  step; a warning names it when the drawing has a color of it.
- **With `--remap` no old color is left.** Every pixel and part takes a close
  new color, by OKLab with lightness counting half: a blue goes to a
  lighter blue rather than to a gray that is as dark. Alpha counts too. A color
  the new palette has goes to it. The steps of a ramp the drawing uses are
  matched together, the drawn ones first: they keep their order from dark to light and stay
  different colors, unless one would have to go to a color that is much further
  off, such as another hue. Any other color goes to the closest one. The ramp goes
  along when its steps are still different colors from dark to light, and
  goes otherwise, with a warning. A ramp the drawing doesn't use stays only if
  none of its colors change. In a small palette several ramps can end up with the same
  steps. They are not made one, because a script may name any of them. Another warning lists the drawn colors that became
  one. A variant that recolors something that would go is
  `in_use`. Locked layers are repainted too, as `palette rm --replace` does.
- **`--match-ramps`**, with `--remap` and a built-in palette, repaints a ramp with the
  palette's ramp of the **same name**, even when other colors are closer: a `fire` stays
  a fire, where the closest colors of its orange and yellow can be a brown and a
  near-white. It is not the default, because one name doesn't always mean the
  same colors.
  - The drawn steps go to the steps of the new ramp that look most like them, in order
    from dark to light. Two become one only when the new ramp has fewer steps than are
    drawn. The new ramp then takes the old one's place, whole and with its own base.
  - A color of several ramps goes with the one that has the most drawn steps. The one named
    `ink` and the colors of all other ramps go as without the flag, and where the drawing has
    ink, no shade goes to the new palette's `ink`, or it would melt into the outline.
  - A variant that recolors such a ramp is `in_use`. Without `--remap`, or with a file or a list,
    which have no ramps, the flag is `usage`. When no name matches, a warning lists the
    palette's ramps.
- `--remap` takes no pairs of colors. To choose where one goes, `recolor` it
  after a load without `--remap`.
- New entries get free keys. The key of a color that goes is only used again
  when no other is left, so an old script that says `r` fails instead of
  drawing in another color. So a color of a built-in palette can have another key than
  `palette library` lists. A warning counts them and names the first four: run `palette
  list` before you write a grid.
- More colors than there are keys is `palette_full`: `palette widen` first.
- A **list** is `#hex` colors with commas, each with an optional name:
  `'#1a1c2c=ink,#b13e53'`. A name may also be a ramp's, as `green` is in the
  default palette; a color argument then means the entry. Colors that repeat an earlier one and fully
  transparent ones are left out.
- A **file** is read by the command, once, and the op gets it as a list. That
  is what `log` shows. So the history doesn't depend on the file, and a server
  or a script runs the same change wherever it is. The file's name, without its
  folder, is the step's caption, unless `-m` or a `---` line gives one or the
  step does more than this load. The names of the file that
  can be entry names are kept, in lowercase with `_`; the rest are generated.
- A **built-in** palette brings its ramps. A ramp of the drawing that stays keeps
  its name, and the palette's ramp of that name is called after the palette
  (`fire_db16`), with a warning that names `--match-ramps` unless a variant is in its way.

`new --palette` takes the same three, or `none`. A list or file of more than
82 colors starts the new document at key width 2.

### Sync [done]

```
pxo palette sync <file.pxo>
```

A game that keeps its colors in one document, such as `style.pxo`, changes one there and brings it to every sprite
with this. Each entry takes the color of the entry that has its name in the other document, else of the same step of the
ramp of the same name, as [parts of another document](drawing.md#parts-of-another-document-done) are matched.

- Nothing is added, removed or renamed, ramps keep their steps, and entries without a match keep their color.
- A warning names the colors of the other document that have no match here, such as one that was renamed there.
  `palette add` adds them. When nothing matches at all, a warning says that nothing changed.
- Variants keep their colors, in both documents: run the `variant add` lines again when the base colors changed.
- `pxo palette sync style.pxo` changes the current document. To name that too, write it first: `pxo palette sync
  hero.pxo style.pxo`.
- The names decide, so numbered ones that were made for a file without names (`blue_2`) can mean two different colors. Give
  shared colors names of their own.

### Automatic ramps [done]

`--ramps auto`, for `palette load`, `new` and `import`, groups the colors that
are in no ramp into ramps, so that they can be shaded at once.

- A ramp goes from dark to light through colors of a similar hue, which may
  drift as they get lighter, as drawn ramps do, but by less than a right angle. Grays make ramps of their own.
- A color is in one ramp at most. One with no fitting neighbor is in none, so a
  small palette of far apart colors gets few ramps. Steps that are too close to
  tell apart (`low_contrast_de` of [lint](lint.md)) are not put in one ramp.
- A ramp is called after the hue of its base step, in the plural: `blues`,
  `browns_2`. It is a guess to start from: `palette list` shows it, and
  `ramp add` and `ramp rm` change it. It sees the colors alone, not the
  drawing, so it can join two materials of one hue and leave out a color with
  no neighbor. That is on purpose: a wrong guess is quick to correct, and
  reading the drawing would only make another guess.

### Palette files [done]

| Extension | Format | Read | Written |
| --- | --- | --- | --- |
| `.hex` | one `rrggbb` per line | also `#rrggbb`, `rrggbbaa` and `;` comments | no names |
| `.gpl` | GIMP | also with `Channels: RGBA` | names |
| `.pal` | JASC | also with a fourth number, alpha; a Microsoft RIFF `.pal` is `unsupported_format` | no names, Windows line ends |
| `.ase` | Adobe Swatch Exchange, or an Aseprite sprite; the first bytes tell | RGB and Gray swatches; the palette of the first frame of a sprite | Adobe swatches, names |
| `.aseprite` | Aseprite | the same as `.ase` | not written |
| `.png` | a strip, one pixel per color | the image's colors in reading order, each once, so squares of color work too; over 256 is `too_large` | one row, one pixel per color, alpha too; over 256 is `too_large` |

`palette save` writes the entries in palette order, without the transparent
one. Only `.png` has a place for alpha that other programs read, so elsewhere a
see-through color is written as solid, with a warning. A fully clear color is
left out of a `.png`, with a warning. Any other extension is
`unsupported_format` for both, and an empty palette is `usage`. `--json` is that of
`export`: `{"ok": true, "written": ["my.gpl"], "warnings": []}`. A file that
can't be read as its format is `parse_error`, and one over 32 MB `too_large`.

### Widen [done]

One-character keys name 82 colors. `palette widen` doubles every key (`o` →
`oo`, `.` → `..`), which makes room for 6724, at the cost of grids twice as
wide. It is a step like any other: `undo` takes it back while nothing in the
[whole header](cli.md#undo-and-the-header) has changed since. What was done before it,
by anyone, can still be undone and redone; `diff` reports the key width and
not every color. On a document that has two-character keys it changes nothing.
A color argument that is the old key fails with a hint.

## Ramp generation [done]

`ramp gen skin <base> --steps n --keys "..."` creates n palette entries named
`skin_0` (darkest) to `skin_<n-1>`, using the given keys or free ones, plus a
ramp `skin` over them. It builds a pixel-art-style ramp from a single base
color in OKLCH space:

- **The base color is one of the steps**, unchanged, and is the ramp's base,
  so `skin` and `skin+1` mean what you expect. It takes the middle step,
  unless it is too dark or light for even steps on both sides, and then it
  moves toward that end. A step beyond the end is an error whose hint says so.
- **Lightness** steps are even, about 11 on the 0 to 100 OKLab scale.
- **Hue shifting**: each step darker turns `--hue-shift` degrees (default 10,
  0 to 60) toward blue-purple, and each step lighter toward yellow, by the
  shorter way and never past it. A gray base stays gray.
- **Chroma** drops a tenth of the base's per step away from it, so shadows and
  highlights don't get over-saturated.
- **Minimum ΔE** between neighbors: at least the document's `[lint]`
  `low_contrast_delta_e`, else 8 (`lint.DefaultLowContrastDE`). The
  steps move apart or closer to keep it. When `--steps` colors can't, it is a
  `usage` error that says how many fit.

`--if-missing` keeps a ramp that already has the name and changes nothing, so a
script also works with a palette that has, say, its own `steel`. The output shows the ramp
that is there. A warning says when its number of steps or its keys are not the ones asked
for (5 steps when neither flag is given). In such a script write `steel`, `steel+1` or
`steel:0`, not `steel_0`: the entries of the kept ramp can have other names. Without the
flag an existing ramp is `already_exists`.

`<base>` is any color: `'#e0a070'`, or a palette color such as `green`, which
the new entries copy. `--steps` is 2 to 16 and defaults to the number of
`--keys`, else 5: two steps below the base, so that a selective outline stays
darker than the shadow that `shade` draws. A ramp or entry name that is taken is `already_exists`, and
so is a taken key.

The result shows the ramp with its base, as `palette list` does: `ramp skin  S
[s] t T`, and `"ramp"` in [the JSON](cli.md#output-done). When the palette has an
entry with the base color already, a warning names it. The two look the same, so
grids and `lint` name the first for both, and `palette tidy` merges them unless
each is in a ramp or a variant.

## Variants [done]

A variant is a named set of palette overrides. Pixels are never duplicated.

```
pxo variant add night --ramp glass='#29366f,#3b5dc9,#41a6f6' --set shine='#94b0c2'
pxo variant add winter --swap leaves=snow            # give ramp leaves the colors snow has
pxo variant add night --tint '#2a3f7a' --darken 0.25 --keep lantern,window   # every other color by a rule
pxo variant add autumn --hue-shift -50 --only leaf,grass
pxo variant add autumn_night --from autumn --tint '#2a3f7a' --darken 0.25 --keep lantern,window
pxo variant list
pxo variant rm winter
pxo export out/potion-{variant}.png --variants all
pxo look --variants
```

- A flag can't be given twice (the error's hint shows how to write several), so each takes several pairs separated by
  spaces inside quotes: `--ramp 'glass=#111,#222,#333 liquid=#444,#555,#666'`,
  `--set 'shine=#fff ink=#000'`, `--swap 'leaves=snow bark=stone'`.
- `--ramp` takes one `#hex` color per step, darkest first. `--set` takes a
  palette entry (key or name) and a `#hex` color. `--swap` takes two ramps of
  one length and copies the second's colors as they are now: a later change
  to that ramp doesn't change the variant.
- An entry overridden by `--set` takes that color even when an overridden
  ramp holds it too.
- One variant can't override a ramp and an entry of the **same name** (the
  default palette's `blue` and `green` are both): they would be one key of
  the file's table. Give the color in the ramp's list instead. `variant add`
  says `usage`, and `palette rename` into such a pair `in_use`.
- **Adjustments** change the whole palette by a rule, in this order, each in OKLab:
  `--hue-shift` turns the hue by -180 to 180 degrees (up from red to yellow, green and blue, so green leaves
  turn orange at about -50), keeping the lightness; `--tint` mixes in a solid color, `--amount` of it
  (0 to 1, default 0.5); `--darken` mixes in black (0 to 1). Each color keeps its alpha.
  - `--keep` and `--only` take ramps and palette entries, separated by commas; a ramp comes before an
    entry of its name (`name:blue` is the entry). `--keep` wins. Entries can be in several ramps, so a warning
    names the other ramps whose steps are kept or changed as well. To keep only the lit part of a
    shared ramp, name its entries.
  - `--swap` is done first and its colors are adjusted too. `--ramp` and `--set` are exact.
  - A warning names the ramps with neighboring steps that look the same in the variant and didn't before: closer
    than `near_duplicate_delta_e` (default 3). That is less than `low-contrast-ramp` asks for, because
    a night has less contrast than the day on purpose.
- `--from` starts with the colors of another variant, so a season and a time of day can be combined. What it
  takes are the colors of now: a later change to that variant doesn't reach this one.
- With an adjustment or `--from`, the variant is stored as one color per palette entry that differs from the document's, so
  `palette rm` refuses those entries. Colors added to the palette later are not in the variant: add variants last,
  or remove the variant and run the line again. A variant without any other color is a `usage` error.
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

## Built-in palette library [done]

```
pxo palette library                    # every built-in palette in short
pxo palette library db16               # one, with its colors and ramps
pxo new hero.pxo --palette db16        # start with it
pxo palette load db16 [--remap]        # change to it
```

`palettes/README.md` lists the palettes with their authors, the authors' terms
and where they published them. `default` is what `pxo new` starts from: the 16
colors of Sweetie 16 by GrafxKid, with the ramps `warm`, `green`, `blue` and
`gray`, and keys that recall the names (`o` ink, `r` red, `c` coral, `y` yellow,
`l` lime, `g` green, `t` teal, `n` navy, `b` blue, `s` sky, `i` ice, `w` white,
`f` fog, `a` ash, `d` dusk, `p` plum). `--palette none` gives an empty palette.

- **Colors** are the author's, unchanged and in the author's order. So a ramp's
  lightest step can look harsh as a highlight, such as the white over the blue of
  `pico8`, when the palette has nothing closer. A palette
  whose author has published no terms is included with credit, and its license
  reads `none stated`. It is removed if the author objects.
- **Ramps** are pixopher's suggestion, so that shading works right away. They
  are named after materials, and common ones have the same name in most palettes
  (`skin`, `leaf`, `water`, `stone`, `fire`, `wood`). Neighbors are at least the
  default `low_contrast_delta_e` apart. A color can be in more than one ramp, mostly
  at the dark or light end. No two have the same base, because `shade` goes by
  that. `bone` is there to shade something white.
- **Names**: every palette has an `ink`, a dark color for outlines. Up to 16
  colors, each has a word (`navy`). In the larger palettes a
  color is named after its first ramp and its place there, dark to light
  (`water_2`), as `ramp gen` does, and one in no ramp has a word. No name is also
  a ramp's, except in `default`.
- **Tags** are a fixed list: `warm`, `cool`, `muted`, `bright`, `pastel`,
  `earthy`, `high-contrast`, `retro-console`, `4-shade`, `1-bit`, `all-purpose`.
  A test compares it with the palettes.
- The description is in the comment that each palette's own file starts with,
  because a document has no such fields.

`palette library` reads no document, so it takes no `-f` and is no script line.
In a terminal it also shows the colors, unless `NO_COLOR` is set. `--json` is one
line (wrapped here), `default` first and then by name:

```json
{"ok": true, "palettes": [{"name": "db16", "title": "DB16", "colors": 16,
 "tags": ["muted", "earthy", "all-purpose"], "good_for": "natural game art, ...",
 "by": "DawnBringer", "source": "https://...", "license": "free to use",
 "ramp_names": ["fire", "leaf", "skin", "stone", "water"]}]}
```

With a name it is that palette alone: the same fields, but `key_width`, `entries`
and `ramps` as in [`palette list`](#palette-commands) instead of `ramp_names`:

```json
{"ok": true, "name": "db16", "title": "DB16", "colors": 16, "tags": [...], "good_for": "...",
 "by": "DawnBringer", "source": "https://...", "license": "free to use", "key_width": 1,
 "entries": [{"key": "k", "name": "black", "color": "#140c1c"}],
 "ramps": {"leaf": {"steps": ["f", "g", "y"], "base": 1}}}
```

A name that is no built-in palette is `usage`. The hint also knows them by title
and without regard to case (`NA16`, `sweetie 16`). The MCP resource
`pixopher://palettes` has every palette in the second form. No tool gives a model the
colors of one palette before it is loaded: the table in `guide palettes` is enough to
choose, and `palette list` shows them once the document has them.

**Choosing one** is a written rule in `guide palettes`, next to a table of the
palettes, and not a command: the palette the user names, else one whose tags or
"good for" match the request's words, else a size that fits (4 to 16 colors for a
sprite up to 32x32, 32 to 64 for a scene), else `default`. [Lint](lint.md)
reports `many-colors` when a drawing uses far more colors than its size needs. The page
is close to the 8 KB that a topic may have, so more palettes need a topic of their own
or a shorter table.

A palette that isn't built in loads from a [file](#palette-files-done).
