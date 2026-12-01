# Open questions

Questions that are not decided yet. When one is resolved, move the answer to
[decisions.md](decisions.md) and delete it here.

## Published reference docs and `llms.txt`

pixopher's docs are written for contributors. Users and agents need a
reference generated from the op registry: a machine-readable spec as the
source of truth, a rendered reference, `llms.txt` and short guides. Options,
cheapest first:

1. `pxo docs --markdown` writes one page per op plus an index and an
   `llms.txt`, from the same specs as `schema` and `guide` (M8). Published
   with GitHub Pages from CI, checked in a test so it never drifts.
2. Add a rendered site (a static generator) on top of those pages, with an
   example gallery built from the golden transcripts (the knight in
   `internal/cli/testdata/character` is the first example).
3. Both, with the gallery images coming from `export png` (M4).

Decide before M8, since the generator should share the guide's source.

## Which milestone ships `show --ansi`?

`cli.md` lists `show --ansi` as `[M3]`, but no M3 roadmap item covers it. It
would be a thin wrapper over `render.Halfblock` (the same encoder `watch`
uses): print one frame of the document as ANSI text and exit, for an agent or
a CI log that cannot run the interactive viewer. Options: add it as an M3
roadmap item (one more slice), or move its marker to M5 next to `look`.
Decide before the last M3 slice.

## Ideas for agent-facing tooling

Each is a candidate, not a decision. See the roadmap milestone it would join.

- A help-on-demand command: `pxo help <op|question>` returning one op's
  full reference with examples (M8, next to `guide`).
- Operation receipts: say what a call changed in numbers and a one-line
  description, so an agent need not call `show` (partly there: `+24px bbox`).
- A named style anchor reused across calls, so a set of sprites keeps one
  look: palette plus ramps plus outline rule stored in `[meta]` (M5, lint).
- Asset library concepts: tags, projects and states for parts and sprites
  (M10, libraries).
- Export of one asset as zip, spritesheet, Aseprite and GIF from one command
  (M4, M9).
- A pixel-art workbench command (`inspect`, `lint`, `shade`, flood-fill) as
  one entry point for review (M5, M6).
