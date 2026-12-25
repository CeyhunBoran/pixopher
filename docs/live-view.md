# Live view

The human watches while the agent draws. There are two viewers. They write
nothing except an undo or redo the human asks for (`u`/`U` in `watch`, the
buttons of the web viewer, which can also restore an earlier rev; `--read-only`
turns each off), and neither needs a
GUI toolkit.

## Event model

Viewers consume a stream of **events**:

```json
{"type":"reload","file":"hero.pxo","rev":12}
{"type":"op","file":"hero.pxo","rev":13,"op":"rect 6,1 4,2 cork","size":[16,16],"layer":"main","frame":0,"pixels":[[6,1,"C"],[7,1,"C"]],"colors":{"C":"#a0673c"}}
{"type":"tx","file":"hero.pxo","rev":13,"author":"agent","msg":"draw the cork","ops":["rect 6,1 4,2 cork"],"bbox":[6,1,4,2],"step":1,"steps":1}
```

- **Direct mode**: viewers watch `sprite.pxo` and `sprite.pxo.log` with
  `fsnotify`. On change, they re-read the file and tail the log for the
  newest `tx` event.
- **Server mode** [done]: `serve` streams the events as Server-Sent Events.
They are live, including paced runs. The web viewer reads them, and so does
`watch` when a server serves its document.

### The server's event stream [done]

`serve` prints the address, on `--port` (default 7777) of `127.0.0.1`, with
the token:

```
events on http://127.0.0.1:7777/events?token=GJ3K5Q7ZQ1M0TXH4A2EXAMPLE
```

`GET /events?token=...` streams every served document; add `&file=hero.pxo` for
only the one served under that name (404 for any other). Each message is one `data:` line
holding one of these objects. `file` is the name the server was given.

| `type` | Sent | Fields |
| --- | --- | --- |
| `reload` | first, once per document; after an edit from outside; after `new --force`; after `op` events whose changes were not written | `file`, `rev` |
| `op` | as each call of a command applies, before the file is written | `file`, `rev` of the step it belongs to, `op` (the canonical line), `size` `[w,h]`, `layer`, `frame`, `pixels`, `colors` |
| `tx` | once the file is written, one per history entry | `file`, `rev`, `author`, `msg`, `ops`, `bbox`, `step`, `steps`; `kind` (`undo` or `redo`) and `target` for those; `kind` `checkpoint` and `name` for a checkpoint |

- **`op` events are a preview.** `tx` and `reload` are when to read the
  document again. A run that fails, or whose writes cancel out, ends in
  `reload`, so strokes that never land don't stay on screen.
- `pixels` are `[x, y, key]` of one cel: a call that writes several cels
  (layers or frames) sends one event for each. `colors` gives each key's
  color, because a key added earlier in the run isn't in the file yet. A call
  that writes no pixel, such as `palette add`, sends one event with
  `"pixels": []` and no `layer`, `frame` or `colors`.
- A dry run sends nothing, and neither does a command that fails before its
  first call applies.
- A viewer that falls far behind is disconnected. It can connect again, and
  starts with a `reload`.
- The stream is read only. A request whose `Host` is not `127.0.0.1` or
  `localhost` is refused (403), so a web page can't reach it through a name
  of its own. It needs the same `token` as the viewer's writes, which the
  printed address holds, and is refused without it (401).

## `pxo watch` (terminal viewer) [wip]

Done so far: the `halfblock`, `kitty` and `ascii` modes, auto-fit,
`+`/`-`/`f` zoom, `hjkl` and arrow panning, the `b` background toggle,
`u`/`U` undo and redo, `--poll` for mounts without change events, following
a server's event stream, a header and key help, and `q` to quit. The view **follows the document**:
`watch` watches the directory with `fsnotify` and updates within about 30 ms
of another process starting a command, caption included (measured with the
built binary in a pty). The pixels the newest step
changed flash for 600 ms, and a **caption bar** under the canvas shows who drew
the step, its message (or its first op), how many pixels it changed and how
long ago. Not built yet: `sixel`, the side panel and minimap, and the other
toggles.

![pxo watch in alacritty under tmux: the finished character on a checkerboard, with the caption bar and key help below](media/watch-halfblock.png)

*`pxo watch --mode halfblock` in alacritty, beside the shell that ran the
commands. The recording script is [`media/record.sh`](media/record.sh), and
[`media/watch-live.gif`](media/watch-live.gif) is the same session as it
happens.*

![pxo watch --mode kitty in kitty: the same character as real pixels at 18x zoom](media/watch-kitty.png)

*`pxo watch --mode kitty` in kitty 0.51: real pixels, so the zoom is
sharp.*

The full layout planned for `watch`, with the side panel and layer list that
are not built yet (the screenshot above is what exists today):

```
┌ hero.pxo  32x32  rev 13  layer body  frame 0/3 ──────────────────────────┐
│                                         │ palette                        │
│        ▄▄████▄▄                         │ o ink        ██                │
│      ▄██▀▀▀▀▀▀██▄                       │ s skin       ██  ramp skin 1/3 │
│      ██  ▄▄  ▄▄██      (canvas)         │ S skin_dark  ██                │
│      ▀██▄▄▄▄▄▄██▀                       │ layers                         │
│                                         │ ▸ body  ◉   shine ◉   ref ○    │
├─────────────────────────────────────────┴────────────────────────────────┤
│ agent ▸ step 3/3: "first shading pass"                      86 px  3s ago│
└──────────────────────────────────────────────────────────────────────────┘
```

### Rendering modes (`--mode`, default `auto`)

| Mode | How | When |
| --- | --- | --- |
| `kitty` [done] | kitty graphics protocol with Unicode placeholders: real pixels, crisp at any zoom | kitty and Ghostty (detected via query); WezTerm and Konsole take graphics but not placeholders, so `auto` leaves them on halfblock |
| `sixel` | sixel images | xterm with sixel, foot, mlterm, some others |
| `halfblock` [done] | `▀` with truecolor fg/bg, giving 2 pixels per cell vertically | any truecolor terminal (alacritty, gnome-terminal, ...) |
| `ascii` [done] | palette keys as characters, like `show --grid` | no color, logging, accessibility |

`auto` is ascii under `NO_COLOR` or `TERM=dumb`, halfblock inside tmux, and
otherwise starts in halfblock, asks the terminal (its name, a 1x1 graphics
query, its cell size) and switches to `kitty` when it answers. A
terminal that does not answer stays on halfblock. In kitty mode the zoom is a
whole number of screen pixels per canvas pixel, so any zoom has sharp edges.

The modes count the zoom in different units, so the header names the unit
with it. In kitty mode it is screen pixels (`zoom 17 px`: each canvas pixel
is 17x17 screen pixels). In halfblock it is half cells, one column wide and
half a row tall, about square (`zoom 4 half-cells`: 4 columns by 2 rows).
In ascii it is palette keys, each one or more characters wide and a row
tall (`zoom 2 keys`). With cells 10 screen pixels wide, `zoom 20 px` in
kitty mode and `zoom 2 half-cells` in halfblock are about the same size.

Transparent pixels are drawn on a checkerboard (toggle `b` for a dark, light
or checker background).

### Features

- Auto-fit zoom, with `+`/`-` for integer zoom and arrow keys or `hjkl` to
  pan. A 1024x1024 canvas is shown with a viewport and a minimap.
- **Stroke flash** [done]: pixels changed by the latest step briefly highlight
  (pulled halfway to white, or to black on light pixels; reverse video in
  `ascii`), so you see where the agent is drawing. A `run` with several steps
  flashes all of them.
- **Caption bar** [done]: the current author, step and message, from the history log.
  `step 3/3` shows for a `run` with step markers: its entries are appended
  together, so the viewer always sees the last one.
- Toggles: `g` pixel grid (kitty/sixel only, not built), `r` regions/anchors overlay,
  `s` symmetry axis, `t` the canvas three times side by side in each direction, or in those of
  [tile mode](drawing.md#tile-mode-done) **[done]** (the header says `tiled 3x3`). Animation keys **[done]**:
  `space` plays and pauses the animation with each frame's own duration (it
  loops the tag that holds the active frame, in its direction, or all the
  frames forward), `o` onion skin on and off, `L` layer solo cycling (none,
  then each layer from the bottom). The header shows `frame n/m` (or
  `playing n/m`), `solo <layer>` and `onion b/a`; the help row lists the keys
  when there is more than one frame or layer. The keys change this viewer
  only. `pxo layer solo <layer>` and `pxo onion on` store the same settings
  in the document, so every viewer starts with them; a viewer takes up a new
  value of a setting the moment it changes in the document. Playback shows
  no onion skin. Solo shows its layer even when it is hidden.
- `u`/`U` undo/redo from the viewer [done]. This is the only write
  action, it is disabled with `--read-only`, and it goes through the normal
  engine as author `viewer`. `u` reverts the newest transaction by anyone, so
  one press takes back a whole `run` of the agent's. `U` re-applies what the
  viewer undid. The change then arrives like any other: the view updates, the
  reverted pixels flash, and the caption bar reads `viewer ▸ undo of rev 12`.
  A failure (`undo_conflict`, `no_history`, `locked`) shows its message and
  hint in the caption bar for 3 seconds and writes nothing; the viewer never
  forces, so use `pxo undo --force` for that.
- Works over SSH and in tmux. Inside tmux, `--mode auto` uses halfblock and
  sends no query; `--mode kitty` forces graphics for a tmux set up with
  `allow-passthrough on`, and wraps what it sends. It asks tmux first
  (`show-options -pAv allow-passthrough`, the pane's value or what it
  inherits): when that is `off`, or the tmux is older than 3.3 and has no
  such option, it draws in halfblock instead, and the caption bar says why
  for 10 seconds. A tmux that can't be asked is trusted. `--mode sixel`
  is not built.
- `--poll <interval>` [done] re-reads the document and its log on
  a timer, as well as on change events. Some network and container mounts
  deliver no events, and the view then never updates; `--poll 2s` fixes
  that. It is off by default and takes `100ms` to `1m`. A re-read that finds
  the same rev changes nothing on screen.
- The viewer deletes its image when it quits, so none is left on the terminal.
- **Follows the server** [done]: when `pxo serve` serves the document,
  `watch` asks the document's socket where the event stream is and reads it,
  as the web viewer does. It still watches the file as well, so a server
  that stops leaves no gap. What the stream adds:
  - **Strokes as they are drawn.** Each `op` event is painted over the
    canvas, on a copy of the document, before the file is written, so
    `run --pace 40ms` draws its calls one by one. The caption bar reads
    `drawing ▸ <op line>` meanwhile. A stroke for a canvas of another size,
    or for a layer or frame the shown document doesn't have yet, is not
    painted; the read after the run shows it.
  - **The strokes last until the run settles.** A `tx` or `reload` event,
    or the end of the stream, settles them and asks for a read, and that
    read replaces them with the file as written. A run that fails writes
    nothing, so its strokes go. A read of the same rev before then, such as
    a `--poll` tick, keeps them.
  - **Paced runs wait for it.** `run --pace` waits only while a viewer is
    subscribed, and a `watch` that follows the server is one. The waits of
    one run add up to at most 2 minutes; the rest of it is drawn at once.
  - The header says `served` while the stream is followed, and `restart
    serve to stream` when a server answers but can't hand it over (another
    build of `pxo`, or a refused token). A server started after `watch` is
    found within a second. `--no-stream` follows the file only, so paced
    runs don't wait for this viewer; `u`/`U` still go through the server.
  - **A run that starts at once keeps its strokes.** When a run starts
    before the read that settles the previous one lands, its first strokes
    arrive before that read. The viewer keeps the strokes since the last
    settle and, after a read, paints again those of a rev newer than it, so
    the read shows the previous run as written with the new one's strokes
    over it. A failed run's strokes are never painted again: its settle
    drops them.

## `pxo serve` web viewer [done]

`pxo serve [files...] [--port 7777] [--open] [--read-only]` serves the
viewer on `127.0.0.1`, with the [event stream](#the-servers-event-stream-done)
at `/events`. It prints the address to open, which holds the token:

```
viewer on http://127.0.0.1:7777/?token=GJ3K5Q7ZQ1M0TXH4A2EXAMPLE
```

`--open` opens it in the default browser. If port 7777 is busy, and `--port`
was not given, a free port is used and the printed address says which.

- **[done]** Static assets are embedded (`embed.FS`, package `internal/webui`):
  plain HTML, CSS and JS with a `<canvas>`, no framework and no build step.
- **[done] Live canvas**: the server renders the frame as a PNG
  (`/frame.png`, the same pixels as `export`), the page shows it with
  `image-rendering: pixelated`, and paints each `op` event over it as the
  agent draws, with a brief flash, until `tx` or `reload` says to read the
  document again. Zoom (buttons, `+`/`-`, ctrl-wheel, fit), pan (drag), a
  pixel grid, a checkerboard, dark or light background, region and anchor
  overlays, and the color under the pointer. **Tiled** (`t`) shows the canvas
  repeated, as in `watch`; the overlays stay on the one in the middle.
- **[done] Timeline scrubber** over the history log: drag, or step with the
  arrow keys, to any rev; the canvas, palette, layers, frames and lint all
  show the document as it was then, and the caption reads that entry.
  Scrubbing is a view only. **Live** returns to following the drawing.
  **Restore to here** runs `restore <rev>` on the rev shown, as author
  `viewer`; undo takes it back. `--read-only` turns it off.
- **[done] Animation player**: play and pause (space), a tag or all frames,
  each frame for its own duration, `,` and `.` to step frames, and an onion
  skin (the document's own, off, or 1 or 2 frames each side).
- **[done] Side panels**: palette and ramps, layers, frames and tags, lint
  findings of the frame shown (click one to select its frame and mark its
  pixel), and the history list (click an entry to look at it).
- **[done] Multiple files**: tabs for each served document, with a dot on a
  tab that changed while it was in the background.
- **[done] Undo and redo** (`u`, `U`, or the buttons): the newest change by
  anyone is undone (view-only ones such as `layer use` don't count),
  as author `viewer`, like `u` in `watch`. It never forces, and shows
  the error of a conflict. `--read-only` turns it off.
- **[done] Record**: **Record** notes the rev it starts at, and **Stop**
  saves the GIF of `export --timelapse` from there to the newest rev.
  **Save timelapse** saves it from the rev the scrubber shows, or the whole
  history when live. The server makes the GIF (`/api/timelapse.gif`), so it
  is the same file, byte for byte, as `export --timelapse` with the same
  flags: lossless, with captions, scaled by the largest whole number (at
  least 1) that keeps its longest side within 512 pixels, and sped up to
  fit 20 seconds like the command. A select picks how finely it
  shows the drawing: each step (the default), pixel by pixel
  (`--per-pixel`) or each run (`--per-tx`). A step is the finest grain, so
  the strokes of a paced run show as the steps they land in. Recording
  writes nothing, so it works under `--read-only`. The page downloads it
  through a blob, so the address with the token is not kept in the
  browser's list of downloads.
- **[done] Replay**: plays the history in the page, from the rev the
  scrubber shows (or from the start when live) to the newest rev, then
  follows the drawing again. At 1x each step shows for half a second, like
  `pxo replay`; a select sets 0.5x to 10x. Each step is the server's
  picture of that rev (`/frame.png?rev=`), the pixels that changed flash,
  and the caption reads the entry. **Stop**, the scrubber, the arrow keys
  and **Live** end it. It writes nothing and adds nothing to `/events`: the
  replay is the page's own, so other viewers are not affected.
- Security: bind to `127.0.0.1` only. A random token, sent as the `token`
  query parameter, is required to read the event stream, every data route
  and for the write. The page and its script hold no document,
  so they need none. The token is printed on start; it is the token of
  this run, never written to a file. Every response sends
  `Referrer-Policy: no-referrer`, a Content-Security-Policy that allows only
  the page's own files, and the `Host` check applies to every route.

### The viewer's routes

Only `/events` is public API. The others belong to the viewer and may change
with it. All but the page take `?token=` and, with more than one served
document, `?file=` (the name it was served as).

| Route | Answers |
| --- | --- |
| `GET /`, `/app.js`, `/app.css` | the page (no token) |
| `GET /api/files` | `{"ok":true,"files":[...],"read_only":false}` |
| `GET /api/info`, `/api/palette` | the `--json` of `info` and `palette list` |
| `GET /api/lint[?frame=n]` | the `--json` of `lint --limit 0` for that frame |
| `GET /api/log[?limit=n]` | the `--json` of `log` |
| `GET /frame.png[?frame=n][&onion=off\|doc\|B,A]` | one frame as a PNG at one pixel per pixel, with the layer the document solos |
| `POST /api/undo[?redo=1]` | undoes (or redoes) the newest change; `{"ok":true,"rev":n}` |
| `POST /api/restore?rev=n` | restores rev `n`; `{"ok":true,"rev":n}` |
| `GET /api/timelapse.gif[?from=&to=&per=step\|tx\|pixel&captions=1&scale=&fps=&duration=]` | the GIF of `export --timelapse` with the flags of those names, as an attachment; a read, so `--read-only` allows it |

`info`, `palette`, `lint` and `frame.png` also take `?rev=n`, for the document
as it was at that rev. Errors have the envelope of `--json`, with an HTTP
status of 400 (a bad parameter or a refused change), 401 (no token), 404
(`no_file`, `no_history`), 409 (`undo_conflict`, `locked`), 500 (`io`) or 503
(the server is stopping). A read never
waits for a transaction under way.

## Replay and timelapse [M7]

- **[done]** `pxo replay [doc.pxo] [--from rev] [--to rev] [--speed 2x]
  [--mode m]` plays the history log in the terminal viewer of `watch` (same
  keys, never writes), from `--from` (default: the oldest rev the log
  reaches) to `--to` (default: the document's). It rebuilds each rev from the
  log's deltas, flashes each step's pixels and captions it from the log; it
  does not run the lines again. At `1x` each step shows for half a
  second; `--speed` is `0.1x` to `100x`. It stops at the last rev, and
  `q` quits. It needs a terminal, like `watch`.
- **[done]** A replay in an open web viewer: its **Replay** button plays
  the history in the page, and **Record** and **Save timelapse** download
  the timelapse GIF (see [the web viewer](#pxo-serve-web-viewer-done)).
  `pxo replay` stays the terminal's, and pushes nothing to a viewer.
- **[done]** `pxo export --timelapse out.gif [--fps 12] [--scale 8]
  [--captions] [--from rev] [--to rev] [--per-tx|--per-pixel]
  [--duration 20s] [--hold-last 2s] [--frame n] [--loop n]` renders the
  history as a GIF: the document at `--from` (default: the oldest rev
  the log reaches), then one frame per history entry (a step: one command,
  or one `--- step` of a run) up to `--to`. The log has deltas per entry,
  not per op, so a step is the finest grain.
  - `--per-tx` shows one frame per transaction (a whole `run`).
  - `--per-pixel` draws each step in up to 32 frames, its changed pixels a
    group at a time in the log's order (layer, frame, row, column), for a
    "being drawn" feel.
  - Each frame shows for `1/fps` (in whole hundredths of a second, as GIF
    has them); a frame that looks the same as the one before (a checkpoint, a
    `layer use`) is merged into it. The last frame shows `--hold-last`
    longer.
  - A history longer than `--duration` at that rate is sped up: frames are
    kept evenly spread, the first and last among them, with a warning. `0`
    turns the limit off.
  - Each frame is the composite of the visible layers of the rev's active
    frame (or `--frame n`), on a canvas as big as the largest rev shown, the
    art at the top left.
  - `--captions` adds a strip under the art with the rev and what the step
    did (its message, else its logged lines), in the built-in Spleen 5x8
    bitmap font at a quarter of `--scale` (at least 1), cut to fit
    with `...`.
