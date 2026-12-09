# Live view

The human watches while the agent draws. There are two viewers. They write
nothing except an undo or redo the human asks for (`u`/`U` in `watch`, which
`--read-only` turns off), and neither needs a GUI toolkit.

## Event model

Viewers consume a stream of **events**:

```json
{"type":"tx","rev":13,"author":"agent","msg":"draw the cork","ops":["rect 6,1 4,2 cork"],"bbox":[6,1,4,2],"step":1,"steps":3}
{"type":"op","rev":13,"op":"rect 6,1 4,2 cork","pixels":[[6,1,"C"],...]}     // only with --pace or from serve
{"type":"reload","rev":14}                                                    // external edit, full re-read
```

- **Direct mode**: viewers watch `sprite.pxo` and `sprite.pxo.log` with
  `fsnotify`. On change, they re-read the file and tail the log for the
  newest `tx` event.
- **Server mode**: viewers subscribe to the daemon (SSE over HTTP, or the
  socket). They get `op` events in real time, including paced replays of
  batches.

## `pxo watch` (terminal viewer) [wip]

Done so far (D90, D92, D95, D97, D99): the `halfblock`, `kitty` and `ascii` modes, auto-fit,
`+`/`-`/`f` zoom, `hjkl` and arrow panning, the `b` background toggle,
`u`/`U` undo and redo, `--poll` for mounts without change events, a header and key help, and `q` to quit. The view **follows the document**:
`watch` watches the directory with `fsnotify` and updates within about 30 ms
of another process starting a command, caption included (measured with the
built binary in a pty; D92). The pixels the newest step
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

*`pxo watch --mode kitty` in kitty 0.51 (D103): real pixels, so the zoom is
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
| `kitty` [done] | kitty graphics protocol with Unicode placeholders (D95): real pixels, crisp at any zoom | kitty and Ghostty (detected via query); WezTerm and Konsole take graphics but not placeholders, so `auto` leaves them on halfblock |
| `sixel` | sixel images | xterm with sixel, foot, mlterm, some others |
| `halfblock` [done] | `▀` with truecolor fg/bg, giving 2 pixels per cell vertically | any truecolor terminal (alacritty, gnome-terminal, ...) |
| `ascii` [done] | palette keys as characters, like `show --grid` | no color, logging, accessibility |

`auto` is ascii under `NO_COLOR` or `TERM=dumb`, halfblock inside tmux, and
otherwise starts in halfblock, asks the terminal (its name, a 1x1 graphics
query, its cell size) and switches to `kitty` when it answers (D95). A
terminal that does not answer stays on halfblock. In kitty mode the zoom is a
whole number of screen pixels per canvas pixel, so any zoom has sharp edges.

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
  `s` symmetry axis, `t` tile 3x3 preview. Animation keys **[done, D109]**:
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
- `u`/`U` undo/redo from the viewer [done, D99]. This is the only write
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
  `allow-passthrough on`, and wraps what it sends (D74, D95). `--mode sixel`
  is not built.
- `--poll <interval>` [done, D97, D100] re-reads the document and its log on
  a timer, as well as on change events. Some network and container mounts
  deliver no events, and the view then never updates; `--poll 2s` fixes
  that. It is off by default and takes `100ms` to `1m`. A re-read that finds
  the same rev changes nothing on screen.
- The viewer deletes its image when it quits, so none is left on the terminal.

## `pxo serve` web viewer [M7]

`pxo serve [files...] [--port 7777] [--open]` serves `http://127.0.0.1:7777`.

- Static assets are embedded (`embed.FS`): plain HTML, CSS and JS with a
  `<canvas>`, no framework and no build step.
- **Live canvas** with `image-rendering: pixelated`, zoom, pan, pixel grid,
  checkerboard, and region/anchor overlays.
- **Timeline scrubber** over the history log: drag to any rev, step through
  ops, and read each caption. Scrubbing is a view only; "restore to here"
  is an explicit button.
- **Animation player** for frames and tags, with onion skin.
- **Side panel**: palette, ramps, layers, frames, lint findings (click to
  jump to a pixel).
- **Record**: download the session as GIF or WebM, recorded client-side from
  the canvas, or trigger `export --timelapse` on the server.
- **Multiple files**: tabs for each served document, which helps when an
  agent draws a whole icon set.
- Security: bind to `127.0.0.1` only. A random token in the URL is required
  for write actions. The token is printed on start.

## Replay and timelapse [M7]

- `pxo replay [--from rev] [--to rev] [--speed 2x] [--tui]` re-plays the
  history log in `watch` (or streams it to an open web viewer).
- `pxo export --timelapse out.gif [--fps 12] [--scale 8] [--captions]
  [--hold-last 2s]` renders one frame per op, or per tx with
  `--per-step`. It can burn captions in with the built-in Spleen 5x8 bitmap font (D80),
  and holds the final image at the end.
- `--per-pixel` animates each pixel of each op for a "being drawn" feel.
  Long sessions are sped up automatically to a target duration
  (`--duration 20s`).
