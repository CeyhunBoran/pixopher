# pixopher

A pixel art CLI that AI agents can draw with, while you watch the drawing
come together live in your terminal or browser.

![A medieval castle on a cliff in pixel art: snowy peaks behind it, a windmill on a hill, and a stone bridge over a river. The sails, the river, the banner and the birds move](docs/media/castle.gif)

*192x128, 8 frames, drawn only with `pxo` commands: seven batch scripts in
[`docs/media/castle`](docs/media/castle). [Watch it being
drawn](docs/media/castle-timelapse.gif), as `export --timelapse` recorded it,
or run [`draw.sh --live`](docs/media/castle/draw.sh) to see it in your
browser.*

![The same castle at night: lit windows and lanterns shine on the walls and the river, and a crescent moon silvers the cliffs](docs/media/castle-night.gif)

*The same document at night: a [recolor variant](docs/palettes.md#variants-done)
swaps the palette, and hidden layers with `add` blending hold the light.
`export --variant night --include-hidden` turns both on.*

![An agent draws a character with pxo run in the left pane while pxo watch updates in the right pane](docs/media/watch-live.gif)

*Left: an agent runs batch scripts. Right: `pxo watch`, in the same terminal
under tmux, follows the document and shows the step's caption. Recorded from a
real terminal by [`docs/media/record.sh`](docs/media/record.sh).*

> **Status: 0.10.** You can create a document, draw with primitives, symmetry,
> regions, anchors and parts on layers and animation frames, undo and redo,
> and watch it all live with `watch` in the terminal or `serve` in the
> browser. Agents read the work back with `show`, `get`, `stats`, `diff` and
> the `look` preview sheet, on a tile or scene of the game with `--on`, and check it with `lint`. `import` turns images
> into documents, layers or references, and `palette load` and `palette save`
> exchange palettes with other programs. Export to PNG, WebP, JPEG, SVG, GIF,
> ICO, spritesheets with an atlas, many drawings packed on one sheet, or JSON. `outline`, `shade` and `highlight`
> light a flat-colored sprite, `pxo aa` softens its jagged edges, `ramp gen` builds hue-shifted ramps and recolor
> variants, such as a night made from the whole palette with one command, export in one go. `palette library` lists 17 built-in palettes,
> `tween` and `anim` make in-between frames and small movements, and tile mode
> with `tileset autotile` makes tiles that repeat. Transforms flip, turn, shift,
> lean, scale, resize and crop. `checkpoint` and `restore` mark and return to a point in the
> history, `replay` plays it back, and `export --timelapse` turns it into a
> GIF. `mcp` gives agent applications all of it as tools, and `guide` teaches
> agents how to draw with it. The design lives in [`docs/`](docs/README.md),
> and the build order is in [`docs/roadmap.md`](docs/roadmap.md).

## Install

Prebuilt binaries for linux, macOS and Windows (amd64 and arm64) are on the
[releases page](https://github.com/CeyhunBoran/pixopher/releases). Each
archive holds both `pxo` and `pixopher`.

From 0.7 on there are packages too, with shell completion
for both names:

```sh
brew install --cask ceyhunboran/tap/pixopher       # macOS and Linux
docker run --rm --user "$(id -u):$(id -g)" -v "$PWD:/work" ghcr.io/ceyhunboran/pixopher --help
```

On Debian 12, Ubuntu 22.04 or newer, so that `apt upgrade` updates it too:

```sh
curl -fsSL https://ceyhunboran.github.io/pixopher/apt/pixopher.sources | sudo tee /etc/apt/sources.list.d/pixopher.sources
sudo apt update && sudo apt install pixopher
```

On Fedora:

```sh
curl -fsSL https://ceyhunboran.github.io/pixopher/rpm/pixopher.repo | sudo tee /etc/yum.repos.d/pixopher.repo
sudo dnf install pixopher
```

The `.deb` and `.rpm` files are on the releases page as well, without updates.

The binaries are not signed with an Apple account, so the Homebrew cask
removes the quarantine mark that macOS puts on them.

With Go installed:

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

They are two separate installs, so update both together. `version` warns when
the other one is a different version.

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
pxo look hero.pxo --critique   # preview sheet PNG, with mistakes boxed
pxo serve hero.pxo --open      # the web viewer, while commands keep working
pxo export --timelapse hero.gif --scale 8 --captions
```

`pxo --help` lists every command, and [`docs/cli.md`](docs/cli.md) is the full
reference.

## Features

- **Readable `.pxo` documents**: text files with letter-grid pixels that git
  can diff, with layers, frames, tags, regions and anchors.
- **Agent-friendly**: batch scripts, grid paint and read, `--json`
  everywhere and stable error codes ([what stays the same](docs/stability.md)
  from 1.0 on).
- **Explains itself**: `pxo guide` prints a manual for agents, `pxo help
  <command>` a full page, and `pxo schema --json` everything for programs. The
  same pages are in [docs/reference](docs/reference/README.md).
- **MCP server**: `pxo mcp --root <dir>` lets an agent application draw, look
  (the preview sheet comes back as an image), lint and export through twelve
  tools, inside one directory
  ([setup](docs/agent-workflow.md#mcp-server-done)).
- **Eyes for agents**: `show --grid` for text-only agents, `look` preview
  sheets for multimodal ones, and `lint` for pixel art mistakes. `lint fix`
  repairs the simple ones and `lint config` sets the rules per document.
- **Live view**: `pxo watch` in the terminal (kitty graphics or half
  blocks), with captions, layer solo, onion skin and animation playback.
- **Web viewer**: `pxo serve` opens a page with the live canvas, a timeline
  to scrub the history, restore, undo, an animation player, palette, layers,
  lint and history panels, a replay of the history and a Record button that
  saves a timelapse GIF.
- **History**: `checkpoint`, `restore`, `replay` in the terminal and
  `export --timelapse`, with captions, per step, per run or pixel by pixel.
- **Exports**: PNG, lossless WebP, SVG, GIF, spritesheet + JSON atlas, many
  drawings packed on one sheet with your own data for the game, JSON,
  multi-size ICO icons, and JPEG for previews.
- **Style helpers**: selective outline, light-direction shading with cast
  shadows and a light per region, highlights, hue-shifted ramp generation, and
  `pxo aa`, which softens jagged edges with one in-between pixel per step.
- **Transforms**: flip, quarter turns, shift with wrap for tiles, shear,
  integer scale, resize and crop, for a layer, a rect or the whole document.
- **Palette files**: `palette load` and `new --palette` read `.hex`, `.gpl`,
  `.pal`, `.ase` and PNG strip palettes, `palette save` writes them,
  `palette tidy` names loose colors, and `--ramps auto` groups them for shading.
- **Import**: PNG, GIF, JPEG and WebP images become documents or layers, with
  their own colors, a reduced set or a palette of yours. `--detect-scale`
  brings enlarged pixel art in at its real size, `--pixelate` shrinks photos, and a reference layer is
  there to draw over and left out of exports.
- **Built-in palettes**: 17 of them, from 2 to 64 colors, with ramps for common
  materials so that shading works at once. `palette library` lists what each is
  good for and [who made it](palettes/README.md).
- **Recolor variants**: palette swaps stored in the document, color by color or
  a night or season from the whole palette (`variant add --tint`), previewed by
  `look --variants` and exported with `export --variants all`.
- **Animation helpers**: tweens and ready-made breathing, bobbing and blinking.
- **Tiles**: a tile mode that wraps drawing around the edges, shows the tile
  repeated and checks the seams, and `tileset autotile`, which makes the 47 (or 16)
  tiles of a terrain from five and can draw a map with them.
- **Server mode**: `pxo serve` keeps documents in memory, and other commands
  find it by themselves, with the same output. It streams what they draw to
  viewers as Server-Sent Events, stroke by stroke with `run --pace`.

## License

MIT. See [LICENSE](LICENSE).

Timelapse captions use the Spleen 5x8 font by Frederic Cambus, under the BSD
2-Clause license in [third_party/spleen/LICENSE](third_party/spleen/LICENSE). The JPEG encoder is
based on the one of the Go project, under the BSD 3-Clause license in
[internal/jpeg444/LICENSE](internal/jpeg444/LICENSE).
The built-in palettes are their authors' work, credited with their terms in
[palettes/README.md](palettes/README.md).
