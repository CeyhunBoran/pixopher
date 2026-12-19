# Roadmap

Milestones are in **build order**. Each one is shippable on its own and has
acceptance criteria that define "done". Tick the boxes as they land.

Versioning: `0.x` until M11. Releases are tagged at the end of M3 (0.1), M5
(0.2), M7 (0.3), M8 (0.4), M9 (0.5) and M10 (0.6). M11 ships **1.0**.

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
- [x] `undo`, `redo`, `log` (D49, D50)
- [x] Op registry core types: spec, args, recording ctx, change, registry
- [x] Cobra generation from specs for mutating ops (arg parsing and canonical lines, common flags, `--json` and the error envelope); observation ops come with `info`
- [x] Ops: `new`, `use`, `clear`, `px`, `line` (pixel-perfect), `rect`, `fill`, `erase`, `replace`
- [x] Op: `info` (the first observation op, D38, D52)
- [x] `palette list/add/set/rename/rm`, `ramp add/rm`; built-in `default`; `new --palette`, with `default` when it is not given and `none` for an empty palette (D46)
- [x] Palette-aware undo: compare palette entries one by one instead of the whole header (D31, D49), so another author's new color doesn't block undo, and settle forced restores that reuse a palette index (D54, [decisions.md](decisions.md))
- [x] Observation: `show --grid --rulers --legend`, `get`, `stats` (D55)
- [x] `export` PNG with `--scale`, indexed when ≤256 colors (D58)
- [x] `--json` output, error codes and exit codes from [cli.md](cli.md) (D59)
- [x] Golden tests, round-trip tests, and undo-identity tests for every op, and the 64x64 budget check (D60, D61)

**Done when** an agent can run `new → px/line/rect/fill → show --grid →
export --scale 8` and `undo` back to an empty canvas, with every step's
`--json` matching the spec. A 64x64 single command runs in under 15 ms.

## M2: Batch, grids, structure helpers

Goal: agents can draw a lot per call and refer to things by name.

- [x] `run` with steps (`---`), `@set`, line-numbered errors, `--continue-on-error`, `--pace` (D62, D63)
- [x] `grid` paint with `--legend`, `--opaque`, `_` erase, and inline grid blocks in `run` scripts (D64)
- [x] `ellipse`, `circle`, `poly`, `polyline`, `gradient`, `dither` (D65–D68)
- [x] `sym` (x/y/xy, .0/.5 axes) and `mirror` (D70, D71)
- [x] `part save/add/list/show/rm`, `stamp` with flip/rot/align (D84)
- [x] `region` / `anchor` commands and `%`/`@` references everywhere (D85)
- [x] `--mask` for the pixel-writing ops, with a `%region` or a layer (D89)

**Done when** a symmetric 32x32 character can be drawn in at most 5 `run`
calls, using only the left half, regions, anchors and stamped parts. A
golden test covers exactly that script. [done] `TestCharacter` runs the
four scripts in `internal/cli/testdata/character` and checks the result is
symmetric and that, with symmetry off, they paint only `x < 16`.

## M3: Live terminal viewer → release 0.1

Goal: the human can watch.

- [x] `watch` with halfblock + ascii renderers, auto-fit, zoom/pan, checkerboard (D90)
- [x] fsnotify-based updates, caption bar from the log, stroke flash (D92)
- [x] `show --ansi`: one frame of the document as truecolor halfblock text, for agents and logs (D91, D93)
- [x] kitty graphics renderer with capability detection, and halfblock fallback; halfblock by default inside tmux (D74, D95)
- [x] Viewer undo/redo (`--read-only` to disable) (D99)
- [x] `watch --poll <interval>`: re-read on a timer for file systems without change events, off by default (D97, D100)
- [x] goreleaser config, GitHub release binaries (linux/macos/windows × amd64/arm64), `pxo` alias in archives (D101)
- [x] `cmd/pxo` for `go install` users, and both install commands in the README (D73)
- [x] Retry the save rename on Windows when another process holds the file (D75, D102)
- [x] `docs` updated with real screenshots/GIFs (D103)

**Done when** `watch` in one pane updates within 100 ms of each command in
another pane, in alacritty (halfblock) and kitty (graphics), and the 0.1
release is downloadable.

## M4: Layers, frames, animation export

- [x] Slice 1: the active layer (`[meta] active_layer`, `ops.Target`) and the `layer` group: add, rm, rename, mv, dup, use, hide, show, lock, unlock, opacity, blend (D104)
- [x] Slice 2: `frame` group, the active frame, `tag`, `@set frame=tag:`, `--layer` and `--frame` flags on mutating ops (D105)
- [x] Slice 3: linked cels (`cel link`, `cel unlink`, kept in the undo record) and `layer merge` (D106); `layer flatten` moved to slice 5, which has the compositing it needs
- [x] Slice 4: `--layer`, `--composite` and `--frame` for `show`, `get` and `stats`, with blended pixels as `+` (D57), and `fill --sample` (D108)
- [x] Slice 5: compositing in `render`, with the blend modes, and `layer flatten` (D107)
- [x] Slice 6: `watch`: layer solo (`layer solo`), animation playback, onion skin (D109)
- [x] Slice 7: export: GIF, spritesheet + JSON atlas (incl. aseprite-compatible), SVG, JSON dump (D110)
- [x] Slice 7: output path placeholders and multi-input export (D110)

**Done when** a 4-frame idle animation with 3 layers exports to GIF, sheet +
atlas and SVG (per frame), all covered by golden tests.

## M5: Seeing and judging → release 0.2

- [x] Slice 1: `internal/lint`, the `lint` op (`--rule`, `--layer`/`--composite`, `--frame`, `--fail-on` with exit 5), and the rules `palette-overflow`, `off-palette`, `unused-color`, `orphan-pixel` (D111)
- [x] Slice 2: `[lint]` thresholds (D77, D112), `near-duplicate-color`, `low-contrast-ramp`, `doubled-line`, `jaggy-line`
- [x] Slice 3: `stray-alpha`, `symmetry-break`, `lint fix` for fixable rules (D113), `--all-frames`, `--region`
- [x] Slice 4: the remaining rules in [lint.md](lint.md) that don't need later features: `outline-gap`, `banding`, `pillow-shading`, `silhouette-noise`, `empty-layer`, `empty-frame`, `frame-jitter` (D114). `light-inconsistency` moved to M6 and `seam` stays in M10
- [x] Slice 5: `diff` (rev or file, `--grid`), and `history.At` to rebuild a rev (D115)
- [x] Slice 6: `look` preview sheet (zooms, backgrounds, silhouette, changes since last look, frames strip) (D116)
- [x] Slice 7: `look --critique`: the lint findings boxed on the grid tile and printed (D117)
- [x] The 0.2 release: tag `v0.2.0` and publish the binaries

**Done when** every lint rule that exists by the end of M5 has positive and
negative fixtures (`light-inconsistency` and `seam` come with their features,
M6 and M10), and `look` output for a fixture matches its golden PNG.

## M6: Style effects and transforms

Built in slices (D118).

- [x] Slice 1: `[meta] light`, `outline` (outer/inner, corners, selective, to-layer, each)
- [x] Slice 1: `shade` (soft/hard/rim, per-region light and occluders, D78) and `highlight`
- [x] Slice 1: `lint` rule `light-inconsistency`, which reads `[meta] light` (D114)
- [x] Slice 2: `ramp gen` (OKLCH, hue shift) (D120)
- [x] Slice 2: `variant` and `recolor`, `export --variants`, `look --variants` (D121, D122)
- [x] Slice 3: transforms: `flip`, `rotate`, `shift --wrap`, `shear`, `scale`, `resize`, `crop`, `--move-markers` (D123 to D125)
- [ ] Slice 3: `aa` pass (optional, slipped to later, D126)

**Done when** a flat-colored sprite goes through `outline --selective` +
`shade --light top-left` and produces the golden result, and `export
--variants all` writes one file per variant.

## M7: Server, web viewer, replay → release 0.3

- [x] `serve`: socket RPC (Unix sockets on every OS, TCP + token fallback, D75), CLI auto-forwarding, write-through, external-edit reload
- [x] Direct-mode benchmark on a 1024x1024 document, about 100 ms per command (D79)
- [x] Event stream (SSE) and `--pace` live ops (D136-D138)
- [x] Embedded web viewer: live canvas, timeline scrubber, animation player, side panels, multi-file tabs, one token to read the event stream and to write (D139, D148)
- [ ] Cap the total pacing of one `run` at about 2 minutes (D139)
- [x] `auto` keeps kitty older than 0.28 on halfblock (D140)
- [ ] One manual pass on real terminals (kitty flicker, tmux, alacritty) before 0.3 (D140)
- [ ] `look` labels its tiles and numbers its frames, with `--no-labels` (D141)
- [x] `checkpoint` / `restore`, `replay`, `export --timelapse` (captions in Spleen 5x8 (D80), per-entry, per-tx, per-pixel, duration target) (D154-D156)
- [ ] Web viewer: the Record button, and a replay streamed to an open viewer (D156)
- [ ] `watch` connects to the server when available
- [x] `undo`, `redo` and `diff` skip view-only transactions, and undo leaves view settings alone (D150)

**Done when** the CLI gives the same output with and without `serve` (one
test suite run in both modes), and a timelapse GIF of an M2 golden script
matches its golden file.

## M8: Agent integration → release 0.4

- [ ] `schema --json` from the registry, plus the engine commands `undo`, `redo`, `log`, `export` and `look`, which are not ops (D50, D58, D116)
- [ ] `guide` and topics, `guide --install`, craft notes; the guide covers `undo`, `redo` and `log` too (D50)
- [ ] `mcp` stdio server with the tools and resources in [agent-workflow.md](agent-workflow.md#mcp-server), `--root` sandboxing
- [ ] MCP `look` returns inline image content
- [ ] `pxo help <op>`: one op's full reference with examples, from the registry (D142)
- [ ] `lint config` (set a key, disable a rule), `[lint] allow_alpha`, and `lint fix --all-frames` (D143, D144)
- [ ] `[meta] region_lights`, read by `light-inconsistency` (D145)
- [ ] `pxo docs --markdown`: one page per op, an index and `llms.txt` from the registry, published with GitHub Pages, with a test that fails when the output drifts (D96)

**Done when** an MCP client can create, draw, look, lint and export a sprite
using only MCP tools, with viewers updating live.

## M9: More formats and import → release 0.5

- [ ] JPEG (flatten + warning), WebP lossless via nativewebp (D83), ICO multi-size
- [ ] `import` PNG/GIF/JPEG/WebP with `keep` / `quantize` / `doc` palettes, `--pixelate`, `--detect-scale`, `--frames`
- [ ] Reference layers (locked, excluded from export), `--ramps auto`
- [ ] `palette load/save` for `.hex .gpl .pal .ase`
- [ ] `palette tidy`, which also gives `off-palette` its fix (D144)
- [ ] `palette widen`, and width-2 keys for new documents that need over 82 colors (D56)

## M10: Libraries and helpers → release 0.6

- [ ] Built-in palette library with suggested ramps and attributions
- [ ] Animation helpers: `tween`, `anim breathe/bob/blink`, `frame shift-layer`
- [ ] Tile mode: wrap drawing, 3x3 preview, `lint seam`, `tileset autotile`

## M11: Distribution and 1.0

- [ ] Homebrew tap (goreleaser), Docker image (headless, for CI agents)
- [ ] `.deb` / `.rpm` (goreleaser nfpm) and AUR package
- [ ] `completion --name`, and shell completion for both `pixopher` and `pxo`, installed by the packages above (D101, D146)
- [ ] Format version frozen at `pixopher = 1`, with a stability promise for the CLI, error codes and atlas JSON
- [ ] Full docs pass: every `[planned]` marker is `[done]` or moved to a post-1.0 list

## Post-1.0 ideas

A named style anchor stored in `[meta]`, asset library tags and projects, export of one asset in every format from one command (D142), parts with color slots, style presets, sprite templates, `.aseprite` import,
animated WebP, RotSprite rotation, `lint --compare ref`, a plugin hook for
custom lint rules.
