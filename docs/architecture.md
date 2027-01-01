# Architecture

## Principles

1. **The `.pxo` file is the source of truth.** Anything in memory is a cache.
2. **One operation registry.** Every drawing/editing command is defined once
   as an *op*: name, typed arguments, docs, and an apply function. The CLI,
   batch scripts, MCP tools, the `guide` command and the JSON schema are all
   generated from that registry, so they can never drift apart. Commands
   that work on the history log, outside the document or on no document at
   all (`schema`, `guide`, `docs`) are not ops; they are a fixed list.
3. **Every change is a transaction.** A command or a batch (`run`) applies
   atomically. Each step inside it bumps the revision and writes one history
   entry with its caption. All entries of one transaction share a `tx` id,
   and `undo` reverts a whole transaction (`--step` reverts a single entry).
   See [file-format.md](file-format.md#history-log-done).
4. **Pure Go, no CGO.** It cross-compiles to linux/macOS/windows on amd64 and
   arm64.
5. **Deterministic.** The same document plus the same ops gives the same
   pixels on every platform. Anything random (dithering noise, jitter) takes
   a seed.

## Hybrid state model

```
                 ┌──────────────────────────┐
  pxo <cmd> ───► │  engine (in-process)     │──► sprite.pxo        (atomic write)
                 │  lock → load → apply →   │──► sprite.pxo.log    (append history)
                 │  save → log              │
                 └──────────────────────────┘
                          ▲  if a server is running for this file,
                          │  the CLI forwards the change to it instead
                 ┌──────────────────────────┐
                 │  pixopher serve          │  keeps docs hot in memory,
                 │  (optional daemon)       │  writes through to disk,
                 │                          │  pushes events to viewers
                 └──────────────────────────┘
                     │ SSE / socket events
          ┌──────────┴──────────┐
     pixopher watch        web viewer
     (terminal)            (browser)
```

### Direct mode (default, no daemon)

Each command:

1. Resolves the target file (see [cli.md](cli.md#file-resolution-done)).
2. Takes an exclusive advisory lock on `sprite.pxo.lock` (`flock` on Unix,
   `LockFileEx` on Windows) with a short timeout. The lock file stays on
   disk. If someone deletes it, a waiting writer and a server take the lock of
   the new file before they write.
3. Loads and parses the `.pxo`.
4. Checks `--expect-rev` if given (optimistic concurrency).
5. Applies the ops in memory and computes the change set (changed pixels,
   bounding box, inverse ops).
6. Checks that the history log can be written, and that the file still has the
   bytes it read: an editor or `git` ignores the lock, and that is a
   `rev_conflict`. Up to here an error means that nothing was written.
7. Writes the new file to a temp file in the same directory, then renames it
   over the original (atomic on POSIX; on Windows a rename blocked by
   another process holding the file is retried for about a second).
8. Appends a history entry to `sprite.pxo.log`. If that fails now (a full disk),
   the command still succeeds, with a warning that the change can't be undone,
   because a retry would make it twice.
9. Releases the lock and prints the result.

Viewers in direct mode watch the file with `fsnotify` and re-render on change.
They read the newest log entry to know what changed and to show the caption.
With a server, `watch` keeps that and also reads the server's event stream,
which `cli` hands it from `server`, for the strokes of a run before the file
is written.

The target cost per command is under 15 ms for a 64x64 document, so direct
mode is fine for most agent work. That matters because agents batch.

### Server mode (`pixopher serve`) [done]

`pixopher serve [files...]` starts a daemon that:

- **[done]** holds its documents parsed in memory (no parse per command),
- **[done]** listens on a local socket per document: a Unix socket at
  `$XDG_RUNTIME_DIR/pixopher/<hash-of-abs-path>.sock` (fallback
  `os.TempDir()/pixopher-<uid>`, where the server also leaves a `.port` file for
  clients that have no `XDG_RUNTIME_DIR`) on every OS, Windows included, falling back
  to `127.0.0.1` TCP with a token in a private `.port` file where Unix
  sockets are unavailable,
- **[done]** writes through to disk after every transaction, so the file
  stays the source of truth and a crash loses nothing,
- **[done]** streams [events](live-view.md#event-model) to viewers as SSE over
  HTTP on `127.0.0.1` only,
- **[done]** serves the web viewer on the same address, with a token.

The CLI auto-detects a server for the resolved file and forwards changes over
the socket: the engine's `Apply`, `Create` and `Undo`, with each op call as
its canonical line. The server runs them through the same engine, so output
and files are identical in both modes. Reads are not forwarded. If no
server is running, the CLI uses direct mode. `--no-server` forces direct
mode.

The server holds the file lock of each document for as long as it serves it.
The lock doesn't stop an editor or `git`, so before each transaction the
server compares the file's bytes with the ones it parsed, and reads the file
again when they differ. It also watches the file, so that viewers hear of such
an edit at once. All its documents share one file watcher, because Linux gives
a user few of them (often 128, for all programs together). When none is left,
`serve` and `watch` fail with `io` and a hint that names the limit. After it
answers, it parses the new file, ready for the next command.

### Concurrency

- **Locking** serializes writers on one machine.
- **Revisions**: every document has a monotonically increasing `rev`.
  `--expect-rev N` makes a write fail with `rev_conflict` if someone else
  wrote in between. Agents that read, think and then write should use it.
- **Authors**: each history entry records an `author` (from `--as`, or
  `PIXOPHER_AUTHOR`, default `cli`). Viewers can color captions per author.
  This allows several agents to collaborate on one sprite, for example one
  drawing and one doing shading.

## Package layout

```
cmd/pixopher/          main
cmd/pxo/               the same main under the short name, for `go install` users [done]
packaging/             Dockerfile, completion scripts and install checks for releases
internal/
  errs/       stable error codes (*errs.Error), exit codes; no internal imports
  doc/        document model: Doc, Palette, Ramp, Layer, Frame, Cel, Region, Anchor, Part
  pxofile/    .pxo parse + serialize (TOML + grid/RLE cels), history log I/O
  color/      color parsing, OKLab/OKLCH math, ramp generation, quantization, ΔE
  raster/     pure algorithms: Bresenham, ellipse, polygon fill, flood fill, transforms
  ops/        the op registry; each op = spec (args, docs) + Apply(ctx, args), recorded into a Change
  fx/         outline, shade, dither, gradient (used by ops), and autotile sheets (used by command)
  script/     batch script lexer/parser → []ops.Call
  engine/     transaction: lock, load, apply, save, log; Backend interface (direct | server client)
  history/    undo/redo, checkpoints, rebuilding a rev from the log's deltas
  render/     compositing (layers, opacity, blend), scaling, preview sheets, ANSI/kitty encoders
  lint/       lint rules + runner
  export/     png, svg, gif, sheet+json, jpeg, webp, ico
  jpeg444/    JPEG encoder with full color resolution, based on Go's; used by export
  importer/   palette files (.hex .gpl .pal .ase, a png strip) and images (png/gif/jpeg/webp): decode, shrink, quantize
  server/     serve daemon and its client backend: socket RPC, SSE events and the web viewer's routes over HTTP
  webui/      embedded static web viewer (embed.FS), no build step required
  tui/        `watch` and `replay` terminal viewers
  command/    specs and work of the commands outside the registry (run, undo, log, look, export, palette save, palette library, tileset autotile), shared by cli and mcp
  mcp/        MCP stdio server: a few tools over the registry and command, and the --root check
  guide/      schema, reference pages and agent manual, from the specs of every command + hand-written craft notes
  cli/        cobra command tree generated from the registry + the fixed list of non-op commands
  golden/     test helper: the -update flag and golden file comparison
palettes/     built-in palette files (embedded)
third_party/  vendored files with their licenses: the Spleen 5x8 font of the captions and the look labels
testdata/     golden .pxo files and expected PNG/SVG outputs
```

Dependency direction (no cycles): `doc` ← `color`, `raster` ← `fx` ← `ops` ←
`script`, `history` ← `engine` ← (`command`, `server`, `tui`), and `command` ←
(`cli`, `mcp`). `server`
also uses `ops` and `script`, to read forwarded lines, `pxofile`, to read the
document and the entries written, and `color`, for events (and `fsnotify`,
for edits from outside); for the web viewer it draws with `render` and
`export` and serves the files of `webui`, which imports nothing of ours; `cli`
imports `server`. `history`
uses `ops` and `pxofile` (for the log entries). `render`, `export`,
`lint` and `importer` depend on `doc` and `color` only; `lint` also reads
`raster`, for the distance transform it shares with `fx`, and `export` uses
`jpeg444`. `pxofile` depends on
`doc` and `color`. `palettes` (the embedded built-ins) depends on `doc`,
`color` and `pxofile`, and `ops` imports it. `ops` also imports `render`, for
`show --ansi`; `render` needs nothing above `doc`, so there is no cycle.
`ops` imports `importer` for palette files and images, whose bytes the
command hands it (`ops.Inline`): an op never opens a file, because it may run
in a server with another working directory, or behind the root of `mcp`. A
palette goes into the line as a list of colors. An image is too large for
that, so an argument of kind `File` holds its bytes beside the line: they
travel to a server with the call (`ops.Payload`) and are not logged, which is
fine because a logged line is never run again. Of another document (`stamp house.pxo:door`) only the palette, the
ramps and the parts that the call needs travel, as a small document of their own, so `ops` also uses `pxofile`. An
argument's `Source` in its spec says so. A script reads and parses each file once (`ops.Inliner`).
`ops` imports `lint` for the `lint` op: the caller computes the pixels
(a composite needs `render`) and hands them to `lint`, which reads only `doc`.
`tui` reads `pxofile` and `history` for the caption bar, and draws with `render` and `ops`. `engine`
draws timelapse frames with `render` and encodes them with `export`, so
`export --timelapse` and the web viewer's Record give the same bytes.
`guide` imports `ops`, `color` and `palettes` only: `command` hands it the catalogue of
commands, because the specs of those outside the registry live there.
`command` does the work of a command up to the point of printing: it also uses
`lint`, `render`, `export`, `importer`, `palettes` and `fx`, and returns files instead of writing them, so
that `mcp` can check their paths first. `cli` imports `mcp` and hands it the
backend, so changes reach a running server. `mcp` also uses `engine`, `ops`, `importer`, `script`, to split
a line, `pxofile`, for the name of a log, `guide` and `palettes`.
Every package may import `errs`.

## The op registry

```go
type Spec struct {
    Name     string          // "rect"
    Group    string          // "draw"
    Summary  string
    Args     []ArgSpec       // positional + flags, typed: Point, HalfPoint, Size, Rect, Area, Color, Int, Number, Enum, String, Grid, File
    Examples []string
    Mutates  bool            // false for show/get/lint style ops
    Creates  bool            // new, import: makes the document instead of changing one
}

type Op interface{ Spec() Spec }

type Mutator interface { // Mutates
    Op
    Apply(ctx *Ctx, args Args) error // Ctx has doc, target layer/frame
}

type Creator interface { // Creates
    Mutator
    Create(args Args) (d *doc.Doc, warnings []string, err error) // Apply then draws on it
}

type Observer interface { // !Mutates: info, show, get, stats, lint
    Op
    Observe(d *doc.Doc, args Args) (Report, error) // no Ctx, no lock, no log
}

type Report interface{ Text() string } // human form; the JSON form is the value itself

// Ctx records every pixel written through ctx.Set and snapshots the header;
// ctx.Finish() returns the step's Change.
type Change struct {
    Pixels []doc.PixelDelta // layer, frame, x, y, before, after; sorted
    Meta   *doc.MetaDelta   // header snapshots before/after, nil if unchanged
    BBox   doc.Rect
}
```

`ops.Run` applies a call and then mirrors what it wrote by the document's
symmetry, for ops whose spec has `Sym`. The engine and the tests run
every call through it.

`ops.Revert` and `ops.Reapply` apply a `Change` backwards or forwards, which
is all that undo and redo need. The log encoding of a `Change` is in
[file-format.md](file-format.md#history-log-done).

- The CLI turns each `Spec` into a cobra command.
- `ops.Parse` turns tokens into `Args`, and `ops.Format` turns `Args` back
  into the canonical line that the log stores. The CLI uses them, and
  the batch parser (`internal/script`) turns each script line into the same
  `Args` with them.
- The MCP server exposes a small set of tools that call into the registry (see
  [agent-workflow.md](agent-workflow.md#mcp-server-done)).
- `pixopher schema`, `help`, `guide` and `docs` render the specs for tools,
  for one command, into the agent manual and into
  [reference/](reference/README.md).

## Libraries (initial picks, revisit in decisions.md if changed)

| Need | Library |
| --- | --- |
| CLI | `github.com/spf13/cobra` |
| TOML | `github.com/BurntSushi/toml` (parse only; the writer is hand-written) |
| TUI | `charm.land/bubbletea/v2`; `golang.org/x/term` for the TTY check |
| File watching | `github.com/fsnotify/fsnotify` |
| File locks | `golang.org/x/sys` (`flock`, `LockFileEx`) |
| MCP | `github.com/modelcontextprotocol/go-sdk` |
| PNG/GIF/JPEG | Go stdlib `image/*`; JPEG is written by `internal/jpeg444`, our encoder with full color resolution |
| WebP (decode) | `golang.org/x/image/webp` |
| WebP (lossless encode) | `github.com/HugoSmits86/nativewebp` (MIT, pure Go) |
| Kitty graphics | hand-rolled (the protocol is simple) |

## Testing strategy

- **Golden tests**: `testdata/*.pxo` + script → expected `.pxo` and PNG,
  compared byte-for-byte. Update with `go test ./... -update`.
- **Round-trip**: parse → serialize → parse is identity for every golden file.
- **Op property tests**: apply then undo is identity for every mutating op,
  both in memory and through the engine's history log. Guard tests fail
  when a registered op has no golden case or no undo identity case.
- **Budget**: each command of the M1 flow runs under 15 ms on a 64x64
  document (`PIXOPHER_BUDGET=1`, Linux CI), and a small edit of a full
  1024x1024 document takes about 100 ms.
- **Lint fixtures**: one small `.pxo` per rule with expected findings.
- **CLI tests**: run the command tree in-process and assert stdout/JSON/exit
  codes.
- CI: `go vet`, `staticcheck`/`golangci-lint`, `go test -race ./...` on
  linux/macOS/windows.
