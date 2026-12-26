# pixopher docs

These documents are the **source of truth** for what pixopher is and how it is
built. Code follows the docs. When a design changes, change the doc in the same
commit as the code.

pixopher is a pixel art CLI written in Go. It is built so that AI coding agents
can draw with it efficiently, and so that a human can watch the drawing happen
live in a terminal or browser.

## Reading order

| Doc | What it answers |
| --- | --- |
| [vision.md](vision.md) | Why pixopher exists, goals, non-goals, prior art |
| [architecture.md](architecture.md) | Hybrid file/daemon state model, packages, the op registry, concurrency |
| [file-format.md](file-format.md) | The `.pxo` document format and its history sidecar |
| [palettes.md](palettes.md) | Palette-first color model, ramps, color syntax, palette library |
| [stability.md](stability.md) | What stays the same in every 1.x, and what may change |
| [cli.md](cli.md) | Full command surface, addressing, output, error codes |
| [drawing.md](drawing.md) | Primitives, symmetry, parts, regions and anchors, outline, shading, recolor |
| [agent-workflow.md](agent-workflow.md) | Batch scripts, grid paint/read, `look`, `guide`, MCP server |
| [live-view.md](live-view.md) | `watch` terminal viewer, `serve` web viewer, captions, replay and timelapse |
| [lint.md](lint.md) | Pixel art lint rules |
| [reference/](reference/README.md) | One generated page per command; don't edit, run `go test ./internal/cli -update` |
| [export-import.md](export-import.md) | PNG, SVG, GIF, spritesheet, JPEG, WebP, ICO, and imports |
| [packaging.md](packaging.md) | What a release publishes, how to check it, and the one-time setup |
| [terminal-pass.md](terminal-pass.md) | The manual pass on real terminals before a release, with its script |
| [roadmap.md](roadmap.md) | Milestones with acceptance criteria, in build order |
| [decisions.md](decisions.md) | Decision log (why things are the way they are) |
| [open-questions.md](open-questions.md) | Things not decided yet |

## How to work from these docs (for agents and humans)

1. Read `vision.md` and `architecture.md` once.
2. Pick the first unfinished milestone in `roadmap.md`. Its acceptance criteria
   are the definition of done.
3. Read the docs that milestone links to. Do not implement features from later
   milestones "while you are there".
4. If you hit a question the docs don't answer, add it to `open-questions.md`
   instead of silently deciding. If you must decide to make progress, write
   the rule into the spec doc it belongs to, and add a `decisions.md` entry
   only for hard-to-reverse choices. Specs state current rules; `decisions.md`
   is the history of why, and its IDs are not cited anywhere else.
5. When a milestone is done, tick its checkboxes in `roadmap.md` in the same
   commit.

## Status markers

The specs describe what exists. **[done]** marks what is built and tested, and
text without a marker is built too. Something designed but not built is
**[planned]**, and something built in part is **[wip]**; a spec keeps those only while
a milestone is being worked on. Ideas for later are in the
[roadmap](roadmap.md#post-10-ideas), not in the specs.
