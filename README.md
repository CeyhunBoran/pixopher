# pixopher

A pixel art CLI that AI agents can draw with, while you watch the drawing
come together live in your terminal or browser.

![An agent draws a character with pxo run in the left pane while pxo watch updates in the right pane](docs/media/watch-live.gif)

*Left: an agent runs batch scripts. Right: `pxo watch`, in the same terminal
under tmux, follows the document and shows the step's caption. Recorded from a
real terminal by [`docs/media/record.sh`](docs/media/record.sh).*

> **Status: 0.1 released.** You can create a document, draw with primitives,
> symmetry, regions, anchors and parts, read it back with `show`, `get` and
> `stats`, export PNG, undo and redo, and watch it all live with `watch` in
> the terminal. Layers, frames, animation, `look`, `lint`, the web viewer and
> the MCP server are still to come. The design lives in
> [`docs/`](docs/README.md), and the build order is in
> [`docs/roadmap.md`](docs/roadmap.md).

## Install

Prebuilt binaries for linux, macOS and Windows (amd64 and arm64) are on the
[releases page](https://github.com/CeyhunBoran/pixopher/releases). Each
archive holds both `pxo` and `pixopher`. With Go installed:

```sh
go install github.com/CeyhunBoran/pixopher/cmd/pxo@latest
pxo version        # or: pxo --version
```

`pxo` is the short name that hints and docs use. The same program is also
available under its full name, and you can install both:

```sh
go install github.com/CeyhunBoran/pixopher/cmd/pixopher@latest
pixopher version
```

Building from source with the version stamped in:

```sh
go build -ldflags "-X main.version=$(git describe --tags --always) \
  -X main.commit=$(git rev-parse HEAD) \
  -X main.date=$(date -u +%Y-%m-%dT%H:%M:%SZ)" ./cmd/pixopher
```

Without ldflags, `version` falls back to the module version and VCS
information that Go embeds in the binary.

## Try it

```sh
pxo new hero.pxo --size 32x32
pxo watch hero.pxo          # in one pane: follows every change
pxo rect 4,4 10,10 blue     # in another pane
pxo undo
```

`pxo --help` lists every command, and [`docs/cli.md`](docs/cli.md) is the full
reference.

## Planned features

- **Readable `.pxo` documents**: text files with letter-grid pixels that git
  can diff, with layers, frames, tags, regions and anchors.
- **Agent-native**: batch scripts, grid paint and read, `--json` everywhere,
  stable error codes, and an MCP server.
- **Eyes for agents**: `show --grid` for text-only agents, `look` preview
  sheets for multimodal ones, and `lint` for pixel art mistakes.
- **Palette-first**: ramps, hue-shifted ramp generation, recolor variants,
  and a built-in palette library.
- **Style helpers**: symmetry, stamps, selective outline, light-direction
  shading.
- **Live view**: `pixopher watch` (kitty / sixel / half-block) and
  `pixopher serve` (web viewer with timeline), with narrated captions, replay
  and timelapse export.
- **Exports**: PNG, SVG, GIF, spritesheet + JSON atlas, JPEG, WebP, ICO.

## License

MIT. See [LICENSE](LICENSE).
