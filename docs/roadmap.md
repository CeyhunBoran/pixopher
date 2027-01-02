# Roadmap

Milestones are in **build order**. Each one is shippable on its own and has
acceptance criteria that define "done". Tick the boxes as they land.

Versioning: `0.x` until M11. Releases are tagged at the end of M3 (0.1), M5
(0.2), M7 (0.3), M8 (0.4), M9 (0.5) and M10 (0.6). M11 has five: 0.7 with
the packages, so that people can install it easily before anything is frozen,
0.8 with fixes and the last planned break, for the testers, 0.9 with what using it
for the art of a game showed was missing, 0.10 with packed sheets, data for the
game and parts shared between documents, and then **1.0**.

---

## M0: Bootstrap

Goal: an empty but correctly structured Go project with CI.

- [x] `go.mod` as `github.com/CeyhunBoran/pixopher`, Go 1.27 (toolchain 1.27.4)
- [x] `cmd/pixopher/main.go` with a cobra root, `version`, and `completion`
- [x] Package skeleton from [architecture.md](architecture.md#package-layout) (only the packages M1 needs)
- [x] CI (GitHub Actions): `go vet`, `golangci-lint`, `go test -race ./...` on linux, macOS and windows
- [x] `go install github.com/CeyhunBoran/pixopher/cmd/pixopher@latest` works
- [x] Root `README.md` with the pitch and status

**Done when** CI is green on all three OSes and `pixopher version` prints the
version, commit and date (set via ldflags).

## M1: Core document

Goal: create, draw basic shapes, read back, export PNG, undo. The data model
already includes layers and frames, but only one of each is exposed.

- [x] `internal/doc` model with palette, ramps, layers, frames, cels, regions and anchors (fields exist, most are unused yet)
- [x] `.pxo` parse + canonical serialize, grid + RLE cels ([file-format.md](file-format.md))
- [x] Color syntax: key, name, hex, ramp step, transparent ([palettes.md](palettes.md))
- [x] Engine direct mode: lock, atomic write, rev, `--expect-rev`, `--dry-run` (engine options; the flags come with cobra generation)
- [x] File resolution (`-f`, `PIXOPHER_FILE`, `use`, the only `*.pxo`)
- [x] History log JSONL: entries with tx ids and undo deltas, written and read
- [x] `undo`, `redo`, `log`
- [x] Op registry core types: spec, args, recording ctx, change, registry
- [x] Cobra generation from specs for mutating ops (arg parsing and canonical lines, common flags, `--json` and the error envelope); observation ops come with `info`
- [x] Ops: `new`, `use`, `clear`, `px`, `line` (pixel-perfect), `rect`, `fill`, `erase`, `replace`
- [x] Op: `info` (the first observation op)
- [x] `palette list/add/set/rename/rm`, `ramp add/rm`; built-in `default`; `new --palette`, with `default` when it is not given and `none` for an empty palette
- [x] Palette-aware undo: compare palette entries one by one instead of the whole header, so another author's new color doesn't block undo, and settle forced restores that reuse a palette index ([decisions.md](decisions.md))
- [x] Observation: `show --grid --rulers --legend`, `get`, `stats`
- [x] `export` PNG with `--scale`, indexed when ≤256 colors
- [x] `--json` output, error codes and exit codes from [cli.md](cli.md)
- [x] Golden tests, round-trip tests, and undo-identity tests for every op, and the 64x64 budget check

**Done when** an agent can run `new → px/line/rect/fill → show --grid →
export --scale 8` and `undo` back to an empty canvas, with every step's
`--json` matching the spec. A 64x64 single command runs in under 15 ms.

## M2: Batch, grids, structure helpers

Goal: agents can draw a lot per call and refer to things by name.

- [x] `run` with steps (`---`), `@set`, line-numbered errors, `--continue-on-error`, `--pace`
- [x] `grid` paint with `--legend`, `--opaque`, `_` erase, and inline grid blocks in `run` scripts
- [x] `ellipse`, `circle`, `poly`, `polyline`, `gradient`, `dither`
- [x] `sym` (x/y/xy, .0/.5 axes) and `mirror`
- [x] `part save/add/list/show/rm`, `stamp` with flip/rot/align
- [x] `region` / `anchor` commands and `%`/`@` references everywhere
- [x] `--mask` for the pixel-writing ops, with a `%region` or a layer

**Done when** a symmetric 32x32 character can be drawn in at most 5 `run`
calls, using only the left half, regions, anchors and stamped parts. A
golden test covers exactly that script. [done] `TestCharacter` runs the
four scripts in `internal/cli/testdata/character` and checks the result is
symmetric and that, with symmetry off, they paint only `x < 16`.

## M3: Live terminal viewer → release 0.1

Goal: the human can watch.

- [x] `watch` with halfblock + ascii renderers, auto-fit, zoom/pan, checkerboard
- [x] fsnotify-based updates, caption bar from the log, stroke flash
- [x] `show --ansi`: one frame of the document as truecolor halfblock text, for agents and logs
- [x] kitty graphics renderer with capability detection, and halfblock fallback; halfblock by default inside tmux
- [x] Viewer undo/redo (`--read-only` to disable)
- [x] `watch --poll <interval>`: re-read on a timer for file systems without change events, off by default
- [x] goreleaser config, GitHub release binaries (linux/macos/windows × amd64/arm64), `pxo` alias in archives
- [x] `cmd/pxo` for `go install` users, and both install commands in the README
- [x] Retry the save rename on Windows when another process holds the file
- [x] `docs` updated with real screenshots/GIFs

**Done when** `watch` in one pane updates within 100 ms of each command in
another pane, in alacritty (halfblock) and kitty (graphics), and the 0.1
release is downloadable.

## M4: Layers, frames, animation export

- [x] Slice 1: the active layer (`[meta] active_layer`, `ops.Target`) and the `layer` group: add, rm, rename, mv, dup, use, hide, show, lock, unlock, opacity, blend
- [x] Slice 2: `frame` group, the active frame, `tag`, `@set frame=tag:`, `--layer` and `--frame` flags on mutating ops
- [x] Slice 3: linked cels (`cel link`, `cel unlink`, kept in the undo record) and `layer merge`; `layer flatten` moved to slice 5, which has the compositing it needs
- [x] Slice 4: `--layer`, `--composite` and `--frame` for `show`, `get` and `stats`, with blended pixels as `+`, and `fill --sample`
- [x] Slice 5: compositing in `render`, with the blend modes, and `layer flatten`
- [x] Slice 6: `watch`: layer solo (`layer solo`), animation playback, onion skin
- [x] Slice 7: export: GIF, spritesheet + JSON atlas (incl. aseprite-compatible), SVG, JSON dump
- [x] Slice 7: output path placeholders and multi-input export

**Done when** a 4-frame idle animation with 3 layers exports to GIF, sheet +
atlas and SVG (per frame), all covered by golden tests.

## M5: Seeing and judging → release 0.2

- [x] Slice 1: `internal/lint`, the `lint` op (`--rule`, `--layer`/`--composite`, `--frame`, `--fail-on` with exit 5), and the rules `palette-overflow`, `off-palette`, `unused-color`, `orphan-pixel`
- [x] Slice 2: `[lint]` thresholds, `near-duplicate-color`, `low-contrast-ramp`, `doubled-line`, `jaggy-line`
- [x] Slice 3: `stray-alpha`, `symmetry-break`, `lint fix` for fixable rules, `--all-frames`, `--region`
- [x] Slice 4: the remaining rules in [lint.md](lint.md) that don't need later features: `outline-gap`, `banding`, `pillow-shading`, `silhouette-noise`, `empty-layer`, `empty-frame`, `frame-jitter`. `light-inconsistency` moved to M6 and `seam` stays in M10
- [x] Slice 5: `diff` (rev or file, `--grid`), and `history.At` to rebuild a rev
- [x] Slice 6: `look` preview sheet (zooms, backgrounds, silhouette, changes since last look, frames strip)
- [x] Slice 7: `look --critique`: the lint findings boxed on the grid tile and printed
- [x] The 0.2 release: tag `v0.2.0` and publish the binaries

**Done when** every lint rule that exists by the end of M5 has positive and
negative fixtures (`light-inconsistency` and `seam` come with their features,
M6 and M10), and `look` output for a fixture matches its golden PNG.

## M6: Style effects and transforms

Built in slices.

- [x] Slice 1: `[meta] light`, `outline` (outer/inner, corners, selective, to-layer, each)
- [x] Slice 1: `shade` (soft/hard/rim, per-region light and occluders) and `highlight`
- [x] Slice 1: `lint` rule `light-inconsistency`, which reads `[meta] light`
- [x] Slice 2: `ramp gen` (OKLCH, hue shift)
- [x] Slice 2: `variant` and `recolor`, `export --variants`, `look --variants`
- [x] Slice 3: transforms: `flip`, `rotate`, `shift --wrap`, `shear`, `scale`, `resize`, `crop`, `--move-markers`
- [x] Slice 3: `aa`, which softens jagged edges with one in-between pixel per step (built after 0.7)

**Done when** a flat-colored sprite goes through `outline --selective` +
`shade --light top-left` and produces the golden result, and `export
--variants all` writes one file per variant.

## M7: Server, web viewer, replay → release 0.3

- [x] `serve`: socket RPC (Unix sockets on every OS, TCP + token fallback), CLI auto-forwarding, write-through, external-edit reload
- [x] Direct-mode benchmark on a 1024x1024 document, about 100 ms per command
- [x] Event stream (SSE) and `--pace` live ops
- [x] Embedded web viewer: live canvas, timeline scrubber, animation player, side panels, multi-file tabs, one token to read the event stream and to write
- [x] Cap the total pacing of one `run` at about 2 minutes
- [x] `auto` keeps kitty older than 0.28 on halfblock
- [x] One manual pass on real terminals (kitty flicker, tmux, alacritty) before 0.3,
  following [terminal-pass.md](terminal-pass.md)
- [x] `look` labels its tiles and numbers its frames, with `--no-labels`
- [x] `checkpoint` / `restore`, `replay`, `export --timelapse` (captions in Spleen 5x8, per-entry, per-tx, per-pixel, duration target)
- [x] `watch` connects to the server when available
- [x] `undo`, `redo` and `diff` skip view-only transactions, and undo leaves view settings alone
- [x] Web viewer: the Record button, and a replay in an open viewer

**Done when** the CLI gives the same output with and without `serve` (one
test suite run in both modes), and a timelapse GIF of an M2 golden script
matches its golden file.

## M8: Agent integration → release 0.4

Built in slices.

- [x] Slice 1: `schema --json` from the registry, plus the commands that are not ops but have a spec: `undo`, `redo`, `log`, `checkpoint`, `restore`, `replay`, `run`, `export` and `look`
- [x] Slice 1: `guide` and topics, `guide --install`, craft notes; the guide covers `undo`, `redo` and `log` too
- [x] Slice 2: `mcp` stdio server with the tools and resources in [agent-workflow.md](agent-workflow.md#mcp-server-done), `--root` sandboxing
- [x] Slice 2: MCP `look` returns inline image content
- [x] Slice 1: `pxo help <op>`: one op's full reference with examples, from the registry
- [x] Slice 3: `lint config` (set a key, disable a rule), `[lint] allow_alpha`, and `lint fix --all-frames`
- [x] Slice 3: `[meta] region_lights`, read by `light-inconsistency`
- [x] Slice 1: `pxo docs --markdown <dir>`: one page per op, an index and `llms.txt` from the registry, committed in `docs/reference` and published with GitHub Pages, with a test that fails when they drift

**Done when** an MCP client can create, draw, look, lint and export a sprite
using only MCP tools, with viewers updating live.

## M9: More formats and import → release 0.5

- [x] JPEG (flatten + warning), WebP lossless via nativewebp, ICO multi-size
- [x] `import` PNG/GIF/JPEG/WebP with `keep` / `quantize` / `doc` (for `layer import`) palettes, `--pixelate`, `--detect-scale`, `--frames`
- [x] Reference layers (locked, excluded from export), `--ramps auto`
- [x] `palette load/save` for `.hex .gpl .pal .ase`
- [x] `palette tidy`, which also gives `off-palette` its fix
- [x] `palette widen`, and width-2 keys for new documents that need over 82 colors

## M10: Libraries and helpers → release 0.6

- [x] Slice 1: built-in palette library with suggested ramps and attributions, `palette library`, the rule for choosing one in `guide palettes`, and `lint many-colors`
- [x] Slice 2: animation helpers: `tween`, `anim breathe/bob/blink`, `frame shift-layer`, and `layer import --frames` for an animated reference, with a rule for frames the document lacks
- [x] Slice 3: tile mode: wrap drawing, 3x3 preview, `lint seam`, `tileset autotile`, and `guide tiles`

## M11: Distribution and 1.0

- [x] Homebrew tap, Docker image (headless, for CI agents): see [packaging](packaging.md)
- [x] `.deb` / `.rpm` packages (goreleaser nfpm)
- [x] apt and dnf repositories on the documentation site: see [packaging](packaging.md)
- [ ] AUR package `pixopher-bin`: built and checked; open until the AUR takes new accounts again
- [x] `completion --name`, and shell completion for both `pixopher` and `pxo`, installed by the packages above
- [ ] Tileset files that say which tile is for which neighbors, for the game editors that testers use (once they say which)
- [x] Format version frozen at `pixopher = 1`, with a stability promise for the CLI, error codes and atlas JSON: see [stability](stability.md). It binds from the 1.0 tag, which waits for testers but not for the two open items above
- [x] Full docs pass: every `[planned]` marker is `[done]` or moved to the post-1.0 list
- [ ] Tag 1.0, once testers have used it and what they trip over is fixed

## Post-1.0 ideas

A named style anchor stored in `[meta]`, asset library tags and projects, export of one asset in every format from one command, parts with color slots, style presets, sprite templates, `.aseprite` import,
animated WebP, several drawings in one ICO, RotSprite rotation, `lint --compare ref`, a plugin hook for
custom lint rules, more than one `fill` tile in an autotile sheet and animated ones,
`layer import --frames` from a frame other than the first or from a sprite sheet (if someone asks).

Moved here from the specs:

- **Drawing**: radial symmetry; parts whose colors are ramp steps bound at stamp time (`stamp hand --slots skin`), so that one hand works for every character.
- **History**: a full copy of the document in the log every 100 revs, and `log --compact`, which drops the
  steps before it. An older version would refuse the history of such a log.
- **`watch`**: `sixel` graphics, a side panel with the palette and layers, a minimap for large canvases, and
  toggles for a pixel grid and the regions and anchors, which the web viewer has. The symmetry axis, in both.
- **Export**: `--crop auto`, `--padding n` and `--size 128x128` for single images.
- **Starting points**: `new --style 16x16-icon` (palette, outline, light and lint limits in one go) and
  `new --template humanoid-32` (regions, anchors and a guide layer for proportions).
- **`migrate`**, for the day there is a `pixopher = 2`.
