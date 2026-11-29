# Open questions

Questions that are not decided yet. When one is resolved, move the answer to
[decisions.md](decisions.md) and delete it here.

## How does an agent choose a palette from the library? [M10]

`palette library` shows swatches, which an agent can't read, and
`pixopher://palettes` and `guide palettes` don't say yet what they hold. With
names alone, an agent picks well only when the user names a style ("Game
Boy style" gives `gameboy`), and otherwise stays on `default`.

A proposal to settle:

- **Metadata per built-in palette**, stored next to its colors: the color
  count, tags (`warm`, `cool`, `muted`, `bright`, `high-contrast`,
  `retro-console`, `4-shade`, ...), a one-line "good for", and its ramps.
- **Readable by agents**: `palette library --json` and
  `pixopher://palettes` return that metadata, so an agent can filter by
  count and tags.
- **A rule in `guide palettes`**: use the palette the user names; else match
  the request's style words against the tags; else pick by sprite size
  (4-16 colors for small sprites, 32-64 for scenes); else `default`.
- **No `palette suggest`** that picks for the agent. Data plus a written rule
  keeps the choice visible and easy to change.

Open: the tag vocabulary, whether it is fixed or free, where the metadata
lives (the embedded `.pxo` files or `palettes/README.md`), and whether
`show`/`look` should warn when a document uses far more colors than its
size suggests.

## How is one frame's anchor position removed? [M4]

`anchor set --frame n` moves an anchor in one frame, but nothing removes
just that override: `anchor rm` drops the anchor from every frame. Options
are `anchor rm <name> --frame n`, or `anchor set <name> --frame n
--default` to fall back to the default position. Decide with the frame
commands.
