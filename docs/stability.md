# What stays the same

What you can build on, and what may still change. The promise starts with
**1.0** and holds for every 1.x: a break waits for 2.0. Until 1.0 is
out, details can still change, and the release notes say so when one does.

## Files

- **Every version opens the files of every earlier one**, from 0.1 on, with
  the same picture and, where the log is there, the same history. The one
  exception is a log in which 0.3 to 0.6 undid several steps past a
  [resize](file-format.md#history-log-done).
- **From 1.0 on, an older version may refuse a newer file, but never damages it.** New
  optional keys keep `pixopher = 1`. A version that doesn't know a key says so
  (`parse_error`, with a hint that it may be too old) instead of dropping it.
  The history log has the same rule: with an entry it doesn't know, the document
  still opens and can be drawn on, but its
  history can't be used: `undo`, `redo`, `restore`, `checkpoint`, `log`, `diff`, `replay` and
  timelapses refuse. 0.7 and older don't check this, so don't undo with them in a file
  from a newer version.
- People who share files should use the same version, or the newer one last.

## Commands and output

These keep their names and meaning. Nothing is removed or renamed, and no new
argument becomes required:

- commands, arguments, flags, the values they list, and defaults. A default counts because
  a script that leaves the flag out would otherwise draw something else
- the script syntax of `run`
- [error codes and exit codes](cli.md#error-codes-done)
- the keys of `--json` output, and their types
- the atlas files (`pixopher`, `aseprite` and `aseprite-array`) and the JSON export
- the order of the tiles in a `tileset autotile` sheet, because a game's map refers to it
- the tools and fields of [`mcp`](agent-workflow.md#mcp-server-done), and the events of
  [`/events`](live-view.md#the-servers-event-stream-done)
- the ids of [lint rules](lint.md)
- the names, keys and colors of the built-in palettes
- the environment variables `PIXOPHER_FILE`, `PIXOPHER_JSON` and `PIXOPHER_AUTHOR`

**New things can appear in any 1.x**: commands, flags, listed values, JSON keys,
error codes, event types, lint rules. So a program that reads the output should skip keys and
events it doesn't know, and treat an unknown error code by its exit code.

## Pictures

- **Shapes stay the same, to the pixel**: lines, shapes, fills, gradients,
  dithering, grids, stamps, symmetry, transforms and everything else not named below.
- **Effects may get better**: `shade`, `highlight`, `outline`, `aa`, `ramp gen`, `tween`,
  `anim`, the pixels of `tileset autotile`, `lint fix`, and how `import`,
  `layer import`, `palette load --remap` and parts of another document match and reduce colors. The release notes say
  when one changes.
- A saved drawing never changes, because the file and its history hold pixels, not
  commands. This is only about running a script again.
- Exports show the same pixels in every 1.x. Their bytes are the same on every
  system for one version, but a later one may compress differently.

## Not promised

- Text for people: output without `--json`, messages, hints, warnings, help and the guide.
- What lint finds. A better or new rule can find more, so
  `lint --fail-on` in a build can fail after an upgrade. `--rule` limits it to the rules you name.
- The layout of the `look` sheet. Its `--json` says where each tile is.
- How the viewers look, their keys, and the routes of the web viewer other than `/events`.
- How commands talk to `serve`, and the files in `.pixopher/`. Restart `serve` after an upgrade.
- The Go packages. They are internal.

A bug fix is not a break when the program did something other than these docs say.

## How it is kept

- `testdata/releases` has documents that each release drew itself. A test opens
  them, compares the pictures and undoes everything.
- The `stable` files in `testdata` directories list the commands, arguments,
  defaults, error codes, JSON keys, tools, events, lint rules, built-in palettes and
  the order of autotile tiles. A test fails when a line is
  gone or changed, also with `-update`, which only adds new ones.
- Shapes are only held by the ordinary golden files, which `-update` rewrites: a
  change in one of a shape needs a look.
- The tests can't see a default that is only described in a help text, or a JSON key
  that is there less often than before. Those need a careful eye.
