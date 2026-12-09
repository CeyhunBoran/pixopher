# Open questions

Questions that are not decided yet. When one is resolved, move the answer to
[decisions.md](decisions.md) and delete it here.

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

## Shell completion for `pxo`

`pxo completion bash` prints a script registered for `pixopher`, because the
root command name doesn't follow argv[0] (D73). So tab completion doesn't
work for `pxo` yet. Options: the M11 packages ship a second completion file
generated for `pxo`, or `completion` takes a `--name` flag. Decide with the
M11 packaging items (D101).

## Kitty checks on a real terminal

Not decisions, things to try before the 0.1 release (D95, D98): whether kitty
flickers when an image is re-sent under the same id (D95 expects it not to),
how tmux 3.4 and later treat the placeholder cells with `--mode kitty` and
`allow-passthrough on`, and that alacritty prints no stray characters from the
`auto` probe. Also take the kitty screenshot: run `docs/media/record.sh` on
kitty 0.28 or newer (or Ghostty with `KITTY` pointing at it) and add
`watch-kitty.png` to `docs/live-view.md` (D103). What does `auto` do on
kitty 0.21, which has graphics but no placeholders? Once checked, delete this
entry.
