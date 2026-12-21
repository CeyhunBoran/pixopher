# Manual pass on real terminals

One run by hand before a release, on the terminals CI can't drive. Each
finding becomes a fix or a decision, not an open question. The steps use
[`terminal-pass.sh`](terminal-pass.sh), which builds `pxo` into
`/tmp/pxo-pass` and drives the drawing. You open the terminals and panes, and
nothing is typed into your windows.

For each check, write **ok**, or what you saw (a screenshot helps) in the
Result column.

## 0. Before you start

| Need | Why | Check |
| --- | --- | --- |
| kitty **0.28 or later** | the first version with Unicode placeholders. Distro packages are often older (Ubuntu ships 0.21), so install from kitty's own installer | `kitty --version` |
| tmux **3.4 or later** | the version the tmux checks are about. Ubuntu 22.04 ships 3.2a: test with it too if that's what you have, and say which one you used | `tmux -V` |
| alacritty | the halfblock terminal | `alacritty --version` |

```bash
docs/terminal-pass.sh setup
```

Then, from the repository's root, in every pane you open below, put `pxo` on
the PATH, go to the work folder and define `pass`, which runs the script's
steps from there (`pass draw` runs `docs/terminal-pass.sh draw`):

```bash
eval "$(docs/terminal-pass.sh env)"
```

How to tell the modes apart (the header doesn't name the mode):
- **halfblock**: each canvas pixel is half a text cell. Edges look slightly
  soft at small zooms, and selecting the canvas with the mouse selects `▀`
  characters.
- **kitty**: real pixels, sharp squares at every zoom. Selecting the canvas
  selects blank placeholder cells, not `▀`.

## 1. alacritty, no tmux: the `auto` probe

In alacritty, start `pxo watch hero.pxo` (mode `auto`). In a second alacritty
window, run `pass draw`.

| # | Check | Result |
| --- | --- | --- |
| 1.1 | Nothing like `^[[?62c`, `1;2c` or `_G...` flashes on screen while `watch` starts | |
| 1.2 | It stays on **halfblock** (alacritty answers no graphics query) | |
| 1.3 | `draw` shows each of the 4 steps: the changed pixels flash, and the caption bar names the step (`structure`, `body`, ...) | |
| 1.4 | `q` quits, and the shell prompt after it has **no stray characters** (probe replies that arrived late) | |
| 1.5 | Resizing the window refits the canvas, with no leftover rows or columns | |

## 2. kitty, no tmux: graphics and flicker

In kitty, start `pxo watch hero.pxo`. In a second kitty window, run
`pass draw`, then `pass flicker`.

| # | Check | Result |
| --- | --- | --- |
| 2.1 | `auto` switches to **kitty** mode (sharp pixels) | |
| 2.2 | `draw` updates the image with each step, with flashes and captions | |
| 2.3 | During `flicker` (60 changes, 0.15 s apart): does the image **blink**, go blank for a moment, or jump? Note never, sometimes or every change | |
| 2.4 | `+` and `-` zoom, the arrows and `hjkl` pan, `b` cycles the background, and all stay sharp | |
| 2.5 | `q` leaves **no image** behind on the screen or in the scrollback | |
| 2.6 | `pxo watch --mode halfblock hero.pxo` in kitty also works (fallback path) | |

## 3. tmux inside alacritty

Start `tmux` in alacritty, split it (`Ctrl-b %`), run `pxo watch hero.pxo` in
one pane and `pass draw` in the other.

| # | Check | Result |
| --- | --- | --- |
| 3.1 | `auto` is **halfblock** and sends no query: no stray characters in either pane | |
| 3.2 | Colors are right (truecolor), not banded into 256 colors. If they're banded, note your `default-terminal` and `terminal-features` | |
| 3.3 | Switching windows (`Ctrl-b c`, then `Ctrl-b n`) and back redraws the viewer completely | |

## 4. tmux inside kitty: placeholders through passthrough

Start `tmux` in kitty and run `tmux set -g allow-passthrough on`. Split it,
then run `pxo watch --mode kitty hero.pxo` in one pane and
`pass draw` in the other.

| # | Check | Result |
| --- | --- | --- |
| 4.1 | The image shows, sharp, inside the viewer pane only | |
| 4.2 | `draw` updates it with each step | |
| 4.3 | Resizing the panes (`Ctrl-b` + arrows, held) keeps the image inside its pane | |
| 4.4 | Switching to another tmux window hides the image, and switching back shows it again | |
| 4.5 | Scrolling the other pane, or using copy mode (`Ctrl-b [`) in the viewer pane, leaves no image fragments | |
| 4.6 | `q` leaves no image behind | |
| 4.7 | With `tmux set -g allow-passthrough off` and a new `watch --mode kitty`: what do you see? (blank, garbage, or an error) | |
| 4.8 | In this tmux, `pxo watch hero.pxo` (auto) is **halfblock** | |

## 5. Served: strokes one by one

In any terminal, pane A: `pxo serve hero.pxo`. Pane B:
`pxo watch hero.pxo`. Pane C: `pass paced`.

| # | Check | Result |
| --- | --- | --- |
| 5.1 | The `watch` header says `served` | |
| 5.2 | `paced` draws stroke by stroke, with `drawing ▸ <op>` in the caption bar, and settles with each step's caption | |
| 5.3 | `u` in the viewer undoes the last step, and `U` redoes it | |
| 5.4 | Quit `watch` and restart it as `pxo watch --no-stream hero.pxo`: the header no longer says `served`, and `paced` finishes at once, showing only each step's end | |
| 5.5 | Stop `serve` (`Ctrl-C`) while `watch` runs: the viewer keeps following the file. Start `serve` again: `served` comes back within a second | |
| 5.6 | Optional, takes 2 minutes: with `watch` following (no `--no-stream`), run `pass cap`. It ends about 120 s after it starts, the last strokes come all at once, and pane A prints `warning: a paced run of hero.pxo reached 2 minutes of waits, ...` | |

## 6. The look sheet

Run `pass look` and open the two PNGs it prints.

| # | Check | Result |
| --- | --- | --- |
| 6.1 | `look-labels.png`: each tile's label reads clearly, and no label covers art | |
| 6.2 | `look-plain.png`: the same sheet with no text at all | |

## After the pass

- Each problem becomes a fix (with a test where one can be written) or a
  decision in `decisions.md`.
- Record the versions you used (kitty, tmux, alacritty) and the findings
  under "Passes so far" below.
- `pass clean` removes `/tmp/pxo-pass`.

## Passes so far

**2026-12-21, before 0.3.** Linux Mint 21.3, alacritty 0.15.0-dev, kitty
0.51.1, tmux 3.5a (section 3 most likely ran on a 3.2a server still running
from before the upgrade). Section 5 was also watched by capturing a tmux
pane every 15 ms, since the paced strokes are too quick to judge by eye.
Everything passed except four findings:
- 4.7: `--mode kitty` in a tmux with `allow-passthrough off` showed a blank
  canvas. Fixed: it asks tmux and falls back to halfblock with a note.
- 4.8: the header's `zoom 17x` (kitty, screen pixels) and `zoom 1x`
  (halfblock, half cells) count different units. Fixed: the header names
  the unit, `zoom 17 px`, `zoom 4 half-cells` or `zoom 2 keys`.
- 5.2: a run that started right after another lost its first strokes to
  the late read of the one before. Fixed: they are painted again over it.
- 5.6: a capped paced run was stamped with its start time, so its caption
  said `2m ago` as it landed. Fixed: entries are stamped when written.
