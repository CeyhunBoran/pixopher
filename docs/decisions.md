# Decision log

Short records of hard-to-reverse decisions and why they were made. This is
history: the spec docs state the current rules, so nobody needs this file to
know how pixopher works today. Code, specs and commit messages never cite an
entry's ID (a test checks this); they state the rule itself.

Add new entries at the bottom. Don't edit an old entry's text. To change a
decision, add a new entry that says what it overtakes, and update the old
entry's status line.

Format: **D<n>: title** (date), then a *Status* line (`current`, or `partly
overtaken by D<m>: <which part>`, or `overtaken by D<m>`), then the decision,
why, and consequences.

---

**D1: Go, pure Go, no CGO** (2026-11-23)
*Status*: current.
A single static binary that cross-compiles everywhere and works in
containers and over SSH. This rules out native GUI toolkits and C image
libraries, so encoders that the stdlib lacks (WebP) must be pure Go.

**D2: Hybrid state, with the file as the source of truth** (2026-11-23)
*Status*: current.
Every command works directly on the `.pxo` file (lock, load, apply, atomic
save, log). An optional `serve` daemon keeps documents hot, pushes live
events, and writes through to disk.
*Why*: in-memory-only daemons lose work and make lifecycle management a
burden for agents, while file-only mode can't stream individual strokes.
Both modes must produce identical results.

**D3: Readable text format, TOML with letter-grid cels** (2026-11-23)
*Status*: current.
Git diffs show pixel changes, and humans and agents can read and edit files
directly. RLE handles large cels. History is a separate JSONL sidecar, so
the main file stays clean.

**D4: Palette-first color model, raw RGBA allowed** (2026-11-23)
*Status*: current.
Named entries and ramps enable shading, selective outline, recolor and
variants, and keep grids readable. A raw hex becomes an auto entry, so grids
only contain keys.

**D5: One op registry drives the CLI, batch, MCP, schema and guide** (2026-11-23)
*Status*: partly overtaken by D153: "everything is an op" reads wider than it is; D153 says what an op is and lists the commands that are not.
This prevents drift between interfaces and keeps docs generated from code.

**D6: Layers and frames in the model from day one** (2026-11-23)
*Status*: current.
They shape the file format and the compositing pipeline, so retrofitting them
would be expensive. M1 exposes only one layer and one frame, but stores the
full structure.

**D7: Live viewing in the terminal and the browser, no native window** (2026-11-23)
*Status*: current.
`watch` (kitty/sixel/halfblock/ascii) works anywhere a terminal does. The web
viewer adds a timeline, playback and recording. A native window would need
GUI dependencies (conflicts with D1).

**D8: Support JPEG, but always warn and flatten** (2026-11-23)
*Status*: current.
JPEG is useful for previews and sharing, but it blurs pixel art. WebP is
lossless by default.

**D9: Maximum canvas size 1024x1024** (2026-11-23)
*Status*: current.
This covers scenes and backgrounds. The viewer needs viewport panning, and
grids and RLE have to scale.

**D10: Names: `pixopher` binary, `pxo` alias, `.pxo` extension** (2026-11-23)
*Status*: current.

**D11: English docs, GPL-3.0 license** (2026-11-23)
*Status*: partly overtaken by D19: the license part (pixopher is MIT-licensed).
The repo is public. The license is the one already in the repository.

**D12: Agent-first feedback features are core, not extras** (2026-11-23)
*Status*: current.
`look`, `lint`, regions/anchors, and narrated replay/timelapse are scheduled
in early milestones (M2–M7). They are the main reason to choose pixopher over
alternatives.

**D13: Small MCP tool surface built on the batch language** (2026-11-23)
*Status*: current; D161 settles the list at ten tools, and D164, D166 and D171 add one each.
About 8 tools instead of one per op. This keeps the model's context small,
and the script language is already the expressive layer.

**D14: Server binds to localhost only, with a token for writes** (2026-11-23)
*Status*: partly overtaken by D139, D148 and D152: the token guards reads too, one token per run.
The web viewer can trigger undo/restore, so a random token guards those
actions.

**D15: Distribution via go install, GitHub releases, Homebrew, Docker, deb/rpm/AUR** (2026-11-23)
*Status*: current; D174 says how the packages are made.
`go install` from M0 and release binaries from M3 (goreleaser). The rest
comes in M11.

**D16: Undo reverts whole transactions, and steps are entries** (2026-11-23)
*Status*: current.
A `run` is one transaction (`tx` id). Each `--- step` inside it is its own
history entry with a rev and a caption, for narration. `undo` reverts the
whole transaction, and `undo --step` reverts one entry. This keeps "undo what
I just did" intuitive for agents while still giving viewers per-step
captions.

**D17: The default layer is `main`, and every doc has at least one layer and one frame** (2026-11-23)
*Status*: current.

**D18: Commit `.pxo.log` to git by default** (2026-11-23)
*Status*: current.
The history log is meant to be committed next to its `.pxo`. The docs
suggest `*.pxo.log -diff` in `.gitattributes`, so diffs and
reviews stay readable. `log --compact` handles logs that grow too large.
History stays in a sidecar, not a `.pixopher/` directory.
*Why*: losing history is irreversible, while deleting a committed log is one
command. The log is append-only, so git diffs are pure additions, and a
sprite session is typically a few hundred KB. A sidecar moves and renames
with its document; a central directory goes stale on `mv`.
*Consequences*: two branches that both append to a log conflict at its end.
This is a known limitation; merging pixel art across branches is rare.

**D19: MIT license** (2026-11-23)
*Status*: current.
Supersedes the license part of D11. pixopher is MIT-licensed.
*Why*: the license never covers artwork made with pixopher, and agents use it
as a subprocess or over MCP either way. It only matters to tools that import
the Go packages, such as engines or editors reading `.pxo`, and those are the
users who spread the format. Relicensing is trivial now, before any outside
contributions, and hard afterwards.
*Consequences*: dependencies must be MIT-compatible (permissive). This also
settles the GPL compatibility concern for the WebP encoder.

**D20: Undo is per author, as an appended compensating entry** (2026-11-23)
*Status*: partly overtaken: what `--force` overrides is the table in cli.md, "Undo and redo rules".
`undo` reverts the latest non-undone transaction by the current author
(`--as`, `PIXOPHER_AUTHOR`, default `cli`). `undo --any` reverts the latest
transaction by anyone. Undo appends an entry and never rewrites history
(see D16). If a later transaction by another author changed any of the same
pixels, undo fails with `undo_conflict` (exit 3), and `--json` lists the
overlapping pixels and transactions. `--force` reverts them anyway. `redo`
is per author too.
*Why*: with several agents on one file, "undo what I just did" must not
revert someone else's work. A single agent sees no difference, since every
entry has the same author. Partially reverting a transaction would leave the
drawing in a state nobody made, so conflicts are refused instead.
*Consequences*: every history entry records `author` from M0, even before
multiple authors are common.

**D21: Version info comes from ldflags, with a Go build info fallback** (2026-11-23)
*Status*: current.
`main.version`, `main.commit` and `main.date` are set with `-ldflags -X`
(the names goreleaser uses by default). Any value left unset is filled from
`runtime/debug.ReadBuildInfo`: the module version, `vcs.revision` and
`vcs.time`. Otherwise it is `dev`, `none` or `unknown`.
*Why*: `go install ...@latest` cannot pass ldflags, but it still embeds the
module version, so installed binaries report something useful.
*Consequences*: `version` has no `--json` yet. When the `--json` envelope
lands in M1, `version` gets it like every other command.

**D22: Target Go 1.27, built with toolchain 1.27.4** (2026-11-23)
*Status*: current.
`go.mod` says `go 1.27.0` and `toolchain go1.27.4`. This supersedes the
Go 1.25 target from M0.
*Why*: 1.27.4 is the latest release. Keeping the patch level in the
`toolchain` line, not the `go` line, means CI and development builds use
1.27.4, while anyone with an older 1.27.x can still `go install` without a
forced toolchain download.
*Consequences*: golangci-lint must be built with Go 1.27 or newer (v2.15.0
is). Raise the `toolchain` line for new patch releases.

**D23: Parse `.pxo` with BurntSushi/toml, serialize by hand** (2026-11-23)
*Status*: current.
`internal/pxofile` decodes with `github.com/BurntSushi/toml` and writes the
canonical form with its own serializer. This supersedes the
`pelletier/go-toml/v2` pick in architecture.md and settles the TOML library
open question.
*Why*: palette order defines palette indices, and decoding into a map loses
it. BurntSushi's `MetaData.Keys()` is a stable API that returns keys in
document order, and `MetaData.Undecoded()` finds unknown keys (D25). In
pelletier v2 this needs the `unstable` AST package. Exact output bytes need a
hand-written writer with either library.
*Consequences*: `meta.created` is decoded as an untyped value, because a
`time.Time` field goes through `UnmarshalText` and hides whether the value
had an offset.

**D24: Canonical `.pxo` layout** (2026-11-23)
*Status*: current.
Sections are written in this order: header, `[meta]`, `[palette]`,
`[ramps]`, `[symmetry]`, `[[layers]]`, `[[frames]]`, `[[tags]]`,
`[regions]`, `[anchors]`, `[variants.*]`, `[lint]`, `[parts.*]` and
`[[cels]]`, with cels last because they are the bulk of the file. One blank
line separates sections.
- **Field order**: fixed fields follow the order in
  [file-format.md](file-format.md). Name-keyed tables (ramps, regions,
  anchors, variants, parts, per-frame anchors) are sorted by key, and the
  palette keeps its order.
- **Defaults**: default values and empty sections are omitted. Some fields
  are always written: the header (`pixopher`, `size`, `rev`, `key_width`),
  a layer's `name`, a frame's `duration_ms`, a tag's `name`, `from` and `to`,
  and a cel's `layer`, `frame` and `origin`.
- **Palette**: `.` is always written first, whatever its position in the
  input.
- **Colors and times**: colors are lowercase hex, and `#rrggbb` when opaque.
  `created` is a TOML offset datetime in UTC. Readers reject values without
  an offset, since their meaning depends on the machine.
- **Lint**: `lint.disable` is sorted.
- **RLE**: "less than half the size" compares the RLE row text (tokens and
  separating spaces) with `w * h * key_width`.
*Why*: the example in file-format.md was inconsistent (one layer listed every
field, another only its name). Omitting defaults gives smaller files and
smaller diffs.

**D25: Unknown keys in a `.pxo` file are a parse error** (2026-11-23)
*Status*: current. D178 has the same rule for the history log.
A key this build doesn't know fails with `parse_error`, naming the key.
*Why*: warning and then dropping the key on the next save would silently
destroy data written by a newer minor version. Rejecting also catches typos
in hand-edited files.
*Consequences*: an additive format change (same `pixopher = 1`) can't be
read by older builds. They report the unknown key, and the fix is to
upgrade.

**D26: Ramp base step in the file, default base** (2026-11-23)
*Status*: current.
A ramp is written as a bare key array when its base is the default. Otherwise
it is an inline table, `skin = { steps = ["S", "s", "t"], base = "s" }`, and
readers accept both forms. The default base of an n-step ramp is
`(n - 1) / 2`: the middle step, or the darker of the two middle steps.

**D27: Names are ASCII identifiers** (2026-11-23)
*Status*: current.
Palette entries, ramps, layers, tags, regions, anchors, parts and variants are
named with `[A-Za-z_][A-Za-z0-9_]*`, at most 64 characters. The color keywords
`transparent`, `none`, `key` and `name` are reserved. A palette entry and a
ramp may share a name (`skin`). Color syntax then picks the entry, and
`skin:0` / `skin+1` pick the ramp.
*Why*: names appear in CLI arguments, script lines and references (`%neck`,
`@cork`), where spaces and punctuation would need quoting. Relaxing the rule
later is compatible, while tightening it would not be.

**D28: Color resolution details** (2026-11-23)
*Status*: partly overtaken by D56: the widening line.
- **Keys first**: a string exactly `key_width` characters long is a key
  first. With key width 1 this is the documented "single character is a key
  first" rule.
- **Hex reuse**: a hex color that exactly matches an entry resolves to that
  entry instead of creating an auto entry.
- **Transparent hex**: any hex with alpha 0 resolves to `.`. Palette
  entries with alpha 0 other than `.` are allowed, but can only be picked by
  key or name.
- **Hex forms**: only `#rgb`, `#rrggbb` and `#rrggbbaa` are accepted (no
  `#rgba`).
- **Resolution is pure**: `color.Resolve` never changes the document. For a
  new raw color it returns the color, and the op adds
  `Palette.AutoEntry(...)` as part of its undoable change.
- **Auto entries**: the key is the first free one in the order `a-z`, `A-Z`,
  `0-9`, then the other allowed punctuation in ASCII order (pairs in the same
  order for key width 2). The name is `auto_rrggbb`, with `aa` appended when
  the color isn't opaque and `_2`, `_3`, ... when the name is taken.
- **Widening**: switching a full key-width-1 palette to key width 2 is not
  automatic yet. `AutoEntry` returns `palette_full` (see open-questions.md).

**D29: `internal/errs` holds error codes, and pixels are palette indices** (2026-11-23)
*Status*: current.
- **`internal/errs`**: a leaf package with no internal imports. It defines
  the stable error codes from cli.md as `*errs.Error{Code, Message, Hint,
  Arg}` and maps codes to exit codes: `usage` → 1; `rev_conflict`, `locked`
  and `undo_conflict` → 3; `io`, `no_file` and `server_unavailable` → 4;
  every other code → 2.
- **Pixels**: in memory, a cel covers the whole canvas and stores palette
  indices (`uint16`). Index 0 is always `.`. Keys only exist in the file, so
  changing `key_width` never touches pixels.
- **Empty cels**: a cel without content is dropped on read and on write,
  together with links to it, because a missing cel already means empty.

**D30: Ops apply through a recording `Ctx`** (2026-11-24)
*Status*: current.
`Op.Apply(ctx *ops.Ctx, args ops.Args) error` replaces the `(Change, error)`
signature sketched in architecture.md. Ops write pixels with `ctx.Set`,
which records a `doc.PixelDelta` (first before, last after, dropped when
they end equal). Header fields (palette, ramps, ...) may be changed
directly: `NewCtx` snapshots the header and `Ctx.Finish` returns a
`doc.MetaDelta` when it changed. One `Ctx` covers one history step.
`PixelDelta` and `MetaDelta` live in `doc`, so `pxofile` can encode them
without importing `ops`.
*Why*: an op cannot forget to record a change, and every op gets undo for
free. Header snapshots are small, while copying cels for every step would
not be.
*Consequences*: Args hold parsed values (`doc.Point`, `int`, raw color
strings, ...). Text parsing and formatting of args come with cobra
generation. Until then a `Call` carries its normalized script line.

**D31: History entry undo encoding** (2026-11-24)
*Status*: partly overtaken by D54: the "whole header is restored" consequence.
- **Pixels**: `undo.pixels` is base64 of a packed byte string. Byte 0 is
  the version, `1`. Then, for each cel: layer, frame, canvas width and run
  count, followed by runs of consecutive row-major pixels that share the
  same before and after value. Each run is the gap from the end of the
  previous run, the length, before and after. All numbers are unsigned
  varints. No pixel deltas give `""`. Both directions are stored, so one
  entry supports undo, redo and the D20 overlap check.
- **Meta**: `undo.meta` is `[]`, or one `{"before": ..., "after": ...}`
  pair holding the canonical `.pxo` text of the document header (no cels,
  `rev = 0`) before and after the step.
*Why*: runs keep a full 64x64 fill at 16 base64 characters instead of tens of KB, which
matters for logs that are committed to git (D18). Header snapshots reuse
the `.pxo` format, so every current and future meta edit (palette, ramps,
layers, regions, ...) is undoable without a codec per section.
*Consequences*: a meta-changing entry is a few hundred bytes to a few KB.
Undoing a meta change while another author has since changed the header is
an `undo_conflict` (D20) unless forced, because the whole header is
restored.

**D32: Direct-mode transaction details** (2026-11-24)
*Status*: current.
- **Rev and tx**: every step that changes something bumps `rev` and writes
  one entry. A step that changes nothing writes no entry. A transaction that
  changes nothing writes neither the file nor the log, and keeps its rev.
  The tx id is `t_` and the rev of the transaction's first entry,
  zero-padded to four digits (`t_0012`). No log read is needed to make one.
  Revs only grow while the document and its log move together; a rollback
  of the document alone (hand edit, `git checkout`) can reuse a tx id (see
  open-questions.md).
- **Atomicity**: a failing call aborts the whole transaction before
  anything is written. The document is written first (temp file in the same
  directory, fsync, rename, permissions kept), then the log is appended in
  one write. The log and the directory are not fsynced. On macOS the fsync
  is a plain `fsync`, not `F_FULLFSYNC`. A full command on a 64x64 document
  takes about 3 ms on Linux.
- **Lock**: `<name>.pxo.lock` is retried every 5 ms for up to 2 s, then the
  command fails with `locked`. The lock file is never deleted, because
  deleting it while another process waits would let two writers in.
  Readers take no lock. A missing document fails with `no_file` before
  the lock file is created.
- **Dry run**: takes no lock and writes nothing, but runs the same checks
  (including `--expect-rev`) and reports the would-be rev with
  `"dry_run": true`.
- **Output**: `bbox` is omitted when no pixel changed. `changed` counts
  distinct pixels that differ from the start of the transaction.
- **Log tail**: a partial last line (a crash during append) is ignored by
  readers and cut off by the next append. A complete last line that only
  lacks its newline is kept.

**D33: `golang.org/x/sys` for file locks** (2026-11-24)
*Status*: current.
`flock` (`unix.Flock`) on Linux, macOS and the BSDs, and `LockFileEx` on
Windows, come from `golang.org/x/sys`. The standard library has no
`LockFileEx`. The license is BSD-3-Clause, which is compatible with D19.
Other platforms (such as wasm) get no lock; `--expect-rev` still detects
conflicting writes.

**D34: Argument text forms and canonical script lines** (2026-11-25)
*Status*: current.
`ops.Parse` (`Split` then `Build`) turns tokens into `Args`, and
`ops.Format` turns `Args` back into the canonical line stored in
`Call.Line` and the log's `ops`. The CLI uses them now, and batch scripts
will use the same functions.
- **Values**: points `x,y`; sizes `w,h` or `wxh`, both at least 1; rects
  `x,y,w,h`, or `x,y w,h` as a positional; ints in decimal; bools
  `true`/`false` (anything `strconv.ParseBool` reads); enums must match a
  listed value exactly; colors are kept as raw text and resolved by the op.
- **Canonical form**: the op name, then positionals in spec order, then flags
  in spec order. Arguments at their default are left out, and so are
  trailing optional positionals. Sizes are written `w,h` and rects
  `x,y,w,h`. The one-token rect form is the only one that works as a flag
  value. Bools are written `--fill`, or `--fill=false` when the default is
  true. Strings that need it get shell-style single quotes. Common flags
  (`-m`, `--as`, ...) are never part of the line.
- **Defaults**: `Build` fills in missing arguments that have a `Default`, so
  ops never repeat a default. `Register` rejects defaults that don't parse,
  bool positionals, a default on a required argument, and short flags that
  are digits or longer than one letter.
- **Errors**: malformed text, missing or extra positionals, unknown flags
  and flags given twice are `usage` errors (exit 1) with `arg` set when a
  declared argument is at fault (not for unknown flags or extra
  positionals).
*Why*: logged lines are replayed and shown as captions, so one spelling per
call keeps logs diffable and replays identical. A rect written as one token
works both as a positional and as a flag.

**D35: `use` is a plain command, not an op** (2026-11-25)
*Status*: current.
`use <file>` changes no document, so it doesn't fit `Op.Apply` and is
hand-written like `version`. It is still listed under the roadmap's M1 ops.
It fails with `no_file` when the file is missing or is a directory. It
stores the path cleaned, with forward slashes, plus a newline, in
`.pixopher/current`. A relative path is relative to the working directory,
which is also the only place resolution looks for `.pixopher/current`.
Resolution ignores an empty current file. It fails with `no_file` when the
stored file no longer exists, rather than falling through to the
only-`*.pxo` rule.
*Why*: a stale `use` silently switching to another file would make edits
land in the wrong document.

**D36: CLI output and the error envelope** (2026-11-25)
*Status*: partly overtaken by D44: the human `error: ...` form (the `--json` part holds).
- With `--json`, stdout gets exactly one JSON line, for success and for
  errors alike, and nothing is written to stderr. HTML characters are not
  escaped.
- Without `--json`, errors go to stderr as `error: ...` and `hint: ...`.
- `errs.Error` serializes as `{"code", "message", "hint"?, "arg"?}`.
- Errors that aren't `*errs.Error` come from cobra (unknown command, wrong
  argument count, bad flag on a cobra-parsed command) and become `usage`.
  Those from the engine's file system calls become `io`.
- When flags were never parsed (an unknown command or a bad flag), the raw
  arguments are scanned for `--json` to choose the format.
- `version --json` is `{"ok", "version", "commit", "date"}`, which settles
  D21's consequence. `use --json` is `{"ok", "file"}`.
*Why*: agents read stdout. Getting one parseable line whatever happened
means they never have to merge two streams.

**D37: Generated commands parse their own flags** (2026-11-25)
*Status*: partly overtaken by D52: "an op with `Mutates: false` makes the generator panic".
Generated op commands set cobra's `DisableFlagParsing` and parse every
token with `ops.Split`. The common flags are added to the op's own. The
pflag definitions on the command only feed `--help`, and `-h`/`--help`
before `--` shows help. `--json` stays a persistent root flag for the other
commands. An op flag that reuses a common flag's name or short letter, or
`help`/`h`, makes the generator panic. So does an op with `Mutates: false`,
until observation ops get an output channel (see open-questions.md).
*Why*: pflag reads `-2,-2` as the shorthand flag `-2`, so negative
coordinates would need `--`. Parsing with the same code that batch scripts
will use also keeps the two interfaces from drifting apart.
*Consequences*: shell completion doesn't complete the flags of op commands.

**D38: Observation ops implement a separate read-only interface** (2026-11-25)
*Status*: current.
Ops that only look at a document (`info`, `show`, `get`, `stats`, later
`lint`, `diff`, ...) implement their own interface instead of `Op.Apply`:
they get the loaded document and their `Args` and return a report, which
has a JSON form for `--json` and a human form. Their spec has
`Mutates: false`. They take no lock and never go through a transaction, so
they can't write, bump the rev or log. The exact Go shape lands with
`info`. This settles the open question from D37, and the generator accepts
these ops from then on.
*Why*: a read-only op that can't write by construction is safer than one
trusted not to. A typed report gives a stable `--json` shape per command.
*Consequences*: the generator, `schema` and MCP handle two kinds of op.

**D39: `new` is a registry op marked as creating its document** (2026-11-25)
*Status*: current.
A spec flag (`Creates`) marks ops that make a document instead of applying
to one. For them the generator skips file resolution and the
leading-`.pxo` rule: the file is the op's own required positional. The
engine gets a create path that fails with `file_exists` unless `--force`
is given, and writes the new document (rev 0) with the same atomic write.
*Why*: `new` is the first command an agent runs, so it must appear in
`schema`, the guide and MCP like every other op. A hand-written command
would hide it from them.
*Consequences*: one special case in the generator and the engine.

**D40: Trailing repeat groups** (2026-11-25)
*Status*: partly overtaken by D65: "repeated positionals followed by fixed ones are left for M2".
All trailing positionals marked `Repeat` form one group that repeats
together: `px <at> <color> [<at> <color> ...]`. Each one's value is a
slice, and all of them have the same length. A required group needs at
least one full repetition, and a partial last repetition is a `usage`
error. Repeated positionals followed by fixed ones (`polyline`, `poly`)
are left for M2. This supersedes "only the last positional may repeat".
*Why*: it keeps `px` as cli.md describes it (a color per pixel) without
building M2's grammar early.

**D41: The canonical form writes `--` before positionals that look like flags** (2026-11-25)
*Status*: current.
When a positional's text starts with `-` and a non-digit, `ops.Format`
writes the flags first, then `--`, then the positionals, so the line parses
back the same. Lines without such a value don't change. Implemented with
the batch parser in M2; no op takes such a value before then.

**D42: Argument defaults are public API** (2026-11-25)
*Status*: partly overtaken by D151: a replay does not run the logged lines, so it uses no binary's defaults.
Logged lines leave defaults out (D34), so a replay of an old log uses the
defaults of the binary replaying it. Changing a default is therefore a
breaking change, like renaming an error code.
*Why*: it keeps logs and captions short, which matters for committed logs
(D18) and live captions, and keeps replays stable as long as defaults hold.
Logging every argument would be safer but would bury each line in
defaults.
*Consequences*: when `schema --json` lands (M8), a golden test of it
guards the defaults of every op.

**D43: Color errors are domain errors** (2026-11-25)
*Status*: current.
Colors stay raw text until the op resolves them, and `invalid_color` and
`unknown_color` are domain errors (exit 2), even for a typo like `#ggg`.
This is the one exception to D34's "malformed text is `usage`".
*Why*: whether a text is a key, a name or a ramp step depends on the
document's key width and palette (D28), so a color can't be judged without
the document.

**D44: Human error lines show the code** (2026-11-25)
*Status*: current.
Without `--json`, an error prints `error[<code>]: <message>`, then
`hint: <hint>` when there is one. This supersedes the `error: ...` form in
D36. With `--json`, errors still go to stdout as one line (D36 is
unchanged there).
*Why*: people can search for the code and match it against the docs, and it
lines up with batch script errors, which also lead with a code.

**D45: `line` is plain Bresenham, the same in both directions** (2026-11-25)
*Status*: current.
An 8-connected Bresenham segment advances one pixel on its major axis at
every step, so a single `line` never has an L-corner: it is pixel-perfect by
construction. The endpoints are put in a fixed order (smaller x, then
smaller y) before stepping, so `line a b` and `line b a` give the same
pixels, and ties at half a pixel resolve toward that first end. The
L-corner filter and `--raw` come with `polyline` in M2, where joints can
make L-corners. `--width n` (1..64, a `usage` error otherwise) stamps an
n x n square on every line pixel; for an even n the extra row and column
are on the right and bottom.
*Why*: a `--raw` flag that changes nothing would be public API (D42) with
no meaning. Order-independent lines keep logs diffable and replays stable.

**D46: `new` details** (2026-11-25)
*Status*: current.
- **Shape**: ops with `Spec.Creates` implement `ops.Creator`. `Create(args)`
  returns the empty document, then `Apply` runs on it as the creating step
  (`new` paints `--bg` there). `engine.Backend.Create` writes the result at
  rev 0 with no history entry. `changed` and `bbox` count the pixels that
  differ from an empty canvas.
- **Flags**: the generator gives creating ops `--json`, `--dry-run` and
  `--force` only. `-f`, `-m`, `--as` and `--expect-rev` don't apply: the
  file is the op's own positional, and no entry is written.
- **Checks**: the file must end in `.pxo` (`usage`, arg `file`). Under the
  document's lock, an existing path fails with `file_exists`. `--force`
  replaces it and removes `<file>.log`, because the old entries belong to
  the old document. A directory is never replaced. `--dry-run` takes no
  lock and writes nothing, but still fails with `file_exists`.
- **Defaults**: `--size` defaults to `32x32`. `meta.created` is the
  creation time in UTC, to the second.
- **Palette**: in this slice `new` has no `--palette`, and a new document
  starts with only `.`. When the built-in palettes land, `new` without
  `--palette` uses `default`, and the same slice adds `--palette none` for
  an empty palette. No release happens in between, so this is not a
  breaking default change under D42.

**D47: The `area` argument kind** (2026-11-25)
*Status*: current.
`KindArea` takes a rect (`x,y,w,h` or `x,y w,h`) or a single pixel `x,y`,
and `%region` from M2. Its canonical text is `x,y` for a 1x1 area and
`x,y,w,h` otherwise. As a flag it takes one token. `erase` uses it; other
rect arguments stay strict.
*Consequences*: like a rect, an area positional takes the next token when
that is a size, so specs don't put a point or size positional right after
one.

**D48: Drawing op details for M1** (2026-11-25)
*Status*: current.
- **Coordinates**: every number in a point, size, rect or area is within
  ±1048576 (`ops.MaxCoord`), or the value is a `usage` error. Shapes may
  reach off the canvas, but drawing stays bounded and the math can't
  overflow.
- **Auto entries**: a raw hex color gets its palette entry when the op
  first paints a pixel on the canvas, so a shape that is clipped away
  changes nothing. A hex color given twice in one `px` reuses the entry.
  `replace` never adds an entry for `from`: a color in no entry is on no
  pixel.
- **`px`**: each point must be on the canvas (`out_of_bounds`, arg `at`,
  message `x=40 is outside the canvas`); x is checked before y. Later
  pairs overwrite earlier ones.
- **`rect`**: filled by default; the only switch is `--outline`. A second
  `--fill` flag would give two spellings for one call (D34). The outline is
  the border of the whole rect, clipped, so a rect reaching off the canvas
  has open sides.
- **`fill`**: `--contiguous` (default true) and `--8`, which settles the
  cli.md/drawing.md difference. `--contiguous=false` recolors every pixel of
  the seed's palette entry on the target cel. The seed must be on the canvas.
  Filling with the seed's own entry changes nothing. `--sample composite`
  comes with layers in M4.
- **`erase`**, **`clear`** and **`replace`** act on the target cel; `erase`
  clips. `replace --region` comes with `%` references in M2.
- **Layer lock**: drawing on a locked layer fails with `layer_locked`.
  Symmetry is not applied until `sym` lands in M2.
- **Undo identity**: `new` writes no history entry, so it has no undo. Its
  tests cover creation, `file_exists` and `--force` instead.

**D49: The effective history, and checking it against the document** (2026-11-25)
*Status*: partly overtaken by D54: the header part of check 2.
Settles the "log and document out of step" open question.
- **Chain**: `undo`, `redo` and `log` read the log backward from its end
  and keep an entry only when its rev is below the last one kept, starting
  below the document's rev + 1. Entries above the document's rev (a
  `git checkout` of the document alone) and entries abandoned when a
  rollback made revs repeat are skipped. Revs in the chain strictly grow,
  so a tx id names one transaction there, and a transaction is a run of
  consecutive chain entries with the same id. Abandoned entries stay in the
  file (the log is never rewritten).
- **Warnings**: when the newest log entries are above the document's rev,
  and when the chain ends below the document's rev (a crash between the
  document write and the log append, or a deleted log). Both go to
  `warnings` in the output of `undo`, `redo` and `log`.
- **Checks before applying**, per entry, on the current document:
  1. Its deltas must fit: the canvas width they were encoded for, layers,
     frames and rows. Otherwise `undo_conflict`, and `--force` can't
     override it.
  2. Every pixel must still hold the entry's after value (its before value
     for a redo), and a meta change needs the current header to equal the
     after snapshot (D31). Otherwise `undo_conflict`, unless `--force`. This
     is how D20's "changed the same pixels" is checked, so changes made
     outside the log (a hand edit, a lost log append) are caught too.
  3. The result must validate. A later transaction that paints with a
     palette entry the undone one added would be left pointing past the
     palette, so this is `undo_conflict` too, and `--force` can't override it.
*Why*: comparing with the document catches every way the two can drift,
while trusting tx ids and revs alone would apply deltas to the wrong
pixels. Ignoring entries above the rev, instead of failing, keeps a
rolled-back document usable, and the next write moves the chain on.
*Consequences*: a hand edit that changes a pixel and changes it back is not
a conflict, because nothing would be lost.

**D50: `undo`, `redo` and `log` details** (2026-11-25)
*Status*: partly overtaken by D51: the `[x, y]` pixel form.
- **Not ops**: like `use` (D35), they are hand-written engine commands,
  because they work on the history log and not through `Op.Apply`. MCP
  exposes them as the separate `pixopher_history` tool. They parse their
  arguments with `ops.Split` and `ops.Build` like generated commands (D37),
  and `undo` and `redo` take the common mutating flags (`-f`, `-m`, `--as`,
  `--expect-rev`, `--dry-run`, `--json`).
- **Entries**: an undo or redo writes one entry per reverted or re-applied
  entry, as one transaction, newest first for an undo. Each bumps the rev
  and has `"kind": "undo"` or `"redo"`, `"target"` (the rev of the normal
  entry it acts on), `"ops": []` and its own deltas, so replay never needs
  to look anything up. They are written even when a forced step changes no
  pixel, because they change what can be undone next.
- **Undone state**: a normal entry is undone or not, and undo and redo
  entries flip that. Undo and redo entries are never undo targets.
  `undo` takes the latest transaction (by the author, or anyone's with
  `--any`) that has entries not undone yet, and reverts those entries.
  With `--step` it takes one entry.
- **Redo**: each author has a redo stack of the entries they undid. A new
  normal entry by that author clears it; other authors' work doesn't.
  `redo` re-applies the top entry and the entries of the same original
  transaction under it, so `undo 3` then `redo 3` round-trips. `redo
  --force` exists for the same conflicts as `undo --force`.
- **Counts**: `n` is at least 1 (`usage`, arg `n`). If fewer than n
  transactions (or entries with `--step`) are available, nothing is written
  and the command fails with `no_history` (exit 2).
- **Output**: the usual result (D36) adds `"undone"` or `"redone"`, a list
  of `{"rev", "tx"}` in the order applied. The human line appends
  `  undid t_0012` (`redid`), listing distinct tx ids.
- **Conflict details**: `errs.Error` gets an optional `details` object.
  For `undo_conflict` caused by later changes it is `{"target", "count",
  "pixels", "meta"?, "txs"}`: the rev being undone, how many pixels
  changed, the first 64 of them as `[x, y]` in row-major order, whether
  the header changed, and the later transactions that changed them, oldest
  first. An undone entry and the undo that reverted it are not blamed.
- **`log`**: `--limit n` (default 20, `0` for all, negative is `usage`)
  shows the chain newest first. `--json` is `{"ok", "rev", "entries",
  "warnings"}`, where each entry is the log entry without `undo`, plus
  `"undone": true` for a normal entry that is currently undone. The human
  form is one line per entry, `rev 3  t_0003  cli  <ts>  px 2,2 ink  -m
  'the eyes'`, with `undo rev 2` for undo entries, `  (undone)` for undone
  ones, and `no history` when there is none.

**D51: Conflict pixels name their cel** (2026-11-25)
*Status*: current.
Supersedes the `[x, y]` pixel form in D50. Each entry of `pixels` in
`undo_conflict` details is `[layer, frame, x, y]`, with the layer and frame
as indices (as stored in the log), sorted by layer, frame, y, then x.
*Why*: from M4 a document has several layers and frames, and `[x, y]`
would no longer say which cel changed. Changing it now, before any
release, is free; after 0.1 it would be breaking.

**D52: The observation op interface, and `info` output** (2026-11-25)
*Status*: current.
Settles the Go shape D38 left open, and supersedes D37's "an op with
`Mutates: false` makes the generator panic".
- **Interfaces**: `ops.Op` is only `Spec()`. A `Mutator` adds `Apply`, a
  `Creator` is a `Mutator` with `Create`, and an `Observer` adds
  `Observe(d *doc.Doc, args Args) (Report, error)`. `Report` has
  `Text()` for the human form, and its `encoding/json` form is the
  `--json` output. `Registry.Register` panics unless a spec with
  `Mutates` has a `Mutator` (a `Creator` with `Creates`) and any other an
  `Observer`, and never both. `ops.Call` holds a `Mutator`.
- **CLI**: observation commands take `-f`, the leading `.pxo` positional
  and `--json`, and no mutating flags (`-m`, `--as`, `--expect-rev` and
  `--dry-run` are `usage` errors). They load the document without the lock.
  `--json` prints `{"ok": true, ...}` with the report's fields after `ok`.
- **`info --json`**: `{"ok", "rev", "size": [w, h], "key_width",
  "palette", "layers", "frames", "regions", "anchors"}`. `palette` counts
  the entries other than transparent. `layers` (bottom first) are
  `{"name", "visible", "locked", "opacity", "blend"}`, and `frames` are
  `{"duration_ms"}`. `regions` maps names to `[x, y, w, h]` and `anchors`
  to `[x, y]` (default positions), `{}` when there are none. The human form
  is one labelled line each for size, rev, palette, layers, frames,
  regions and anchors.
*Why*: splitting the interfaces makes a read-only op unable to write by
construction, which is what D38 asked for. Lists of objects for layers and
frames, rather than counts, let M4 add fields (tags, the active layer)
without a breaking change. `key_width` is there because agents need it to
read grids.
*Consequences*: `schema` and MCP will check whether an op is a `Mutator`
or an `Observer`.

**D53: Palette commands, built-in palettes and `new --palette`** (2026-11-25)
*Status*: partly overtaken by D167: what `changed` counts.
- **Ops**: `palette list` is an observation op. `palette add/set/rename/rm`
  and `ramp add/rm` are mutating ops (two-word names, generated as
  subcommands) that change the header, so they undo through the meta
  snapshot (D31).
- **Picking an entry** (`set`, `rename`, `rm`, ramp steps, `--base`): a key
  (as long as the key width), then a name, or `key:`/`name:` to force one.
  Ramp names, ramp steps and hex colors don't pick an entry, so
  `palette set skin` never edits the base step of ramp `skin` by accident.
  Unknown entries are `unknown_color` with a "did you mean" hint, and `.` or
  `transparent` is `invalid_color` (the entry is reserved).
- **`add`**: `palette add <key> <#hex> <name>` appends. Colors for `add` and
  `set` are `#hex` only, with any alpha (D28). A key that isn't valid for
  the key width is `invalid_color` (validity depends on the document, like
  D43). A bad name is `usage` (D27 doesn't depend on the document).
- **New codes** (exit 2): `already_exists` for a taken palette key, entry
  name or ramp name; later adds (layers, regions, tags) reuse it. `in_use`
  for removing something still used: an entry that is a ramp step, that a
  variant overrides, or that pixels use without `--replace`, and a ramp that
  a variant overrides. Removing a ramp never removes its entries.
- **`rm`**: entries after the removed one move down an index, so pixels of
  every unlinked cel (all layers and frames, locked ones too, since the
  document would not be valid otherwise), parts and ramp steps are
  renumbered. `--replace <color>` repaints the entry's pixels and takes any
  color syntax that names an existing entry or transparent; a hex in no
  entry is `unknown_color`, because `palette set` already changes a color in
  place. `rename` also renames variant overrides.
- **`changed`** counts pixels whose palette index changed. `palette set`
  recolors pixels without changing them (`+0px`), and `palette rm` counts
  renumbered pixels too, even where the color stays the same.
- **`palette list --json`**: `{"ok", "key_width", "entries": [{"key",
  "name", "color"}], "ramps": {"<name>": {"steps": [keys], "base": n}}}`.
  Entries are in palette order without transparent, colors as in the file.
  The human form is `o  #1a1c2c  ink` per entry and `ramp glass  o [g] G`
  per ramp, the base step in brackets.
- **Built-ins**: the top-level `palettes` package embeds one `.pxo` file per
  palette (palette and ramps only) and depends on `doc` and `pxofile`;
  `ops` imports it. `default` is the only built-in for now (the library
  comes in M10): the Sweetie 16 colors by GrafxKid with keys that recall
  the names (`o` ink, `r` red, `w` white, ...) and the ramps `warm`,
  `green`, `blue` and `gray`; entry and ramp names
  `green` and `blue` are shared (D27), so `green+1` is lime.
- **`new --palette <name|none>`**: default `default` (D46, a public default
  under D42), `none` for only `.`. An unknown name is `usage`, arg
  `palette`. Palette files come with `palette load`, which will also be
  accepted here.
*Why*: entries are header data, so meta snapshots give undo for free.
Failing on in-use entries keeps a removal from silently breaking ramps or
variants. A default palette with ramps lets agents shade from the first
command.

**D54: Palette-aware undo, and forced restores that reuse a key** (2026-11-26)
*Status*: partly overtaken by D163: `palette widen` changes the key width and
`palette load` the order, and a step from before a widen no longer falls back;
and by D167: the rest of the header is compared part by part, a new order no
longer falls back, and `changed` leaves out renumbered pixels.
Supersedes D31's "the whole header is restored" consequence and the header
part of D49's check 2. Settles the "forced header restores and reused
palette indices" open question.
- **Entries by key**: undo and redo match palette entries by key, not by
  index. A step with a meta delta checks only the entries it changed
  (added, removed, renamed or recolored between its two snapshots): each
  must still be what the step left. Another author's new entry is not a
  conflict. The rest of the header (everything but `[palette]`, compared as
  canonical text, where ramps and parts name entries by key) is checked
  and restored only when the step changed it, so undoing `ramp add` isn't
  blocked by a new color either.
- **Merge**: the step's entries are merged into the current palette: an
  entry it removes is dropped, one it changed takes its old value, and one
  it brings back is inserted after the closest entry before it in its
  snapshot that the palette still has, so undo then redo round-trips. Every
  cel, part and ramp is renumbered to match, and those pixels are written
  to the undo or redo entry's own deltas.
- **Index spaces**: a step's pixel deltas are read against the palette they
  were written with: its own snapshots for a meta step, otherwise the
  before snapshot of the next chain entry with a meta delta, or the
  palette before this undo or redo when there is none. So a renumbering doesn't turn
  later pixel-only entries into conflicts or wrong colors.
- **Not even `--force`** (`undo_conflict`): bringing back an entry whose
  key or name another entry has taken since (its pixels would silently
  change color), removing an entry that pixels, ramps or parts outside the
  step still use, and restoring pixels, ramps or parts to an entry that has
  been removed since. The key clash is checked before the forceable checks,
  so the first error is the one that matters.
- **Fallback**: when the key width differs between the snapshots and the
  document, or the step reorders entries, the whole header is compared and
  restored as before (D31). No command changes the key width or reorders
  entries yet.
- **Output**: `details` keeps its shape (D50); `meta` is true when any
  part of the header conflicts. The message names the entries (`would
  overwrite later changes to palette entry b`), and blame only lists
  transactions that changed those entries, or the rest of the header when
  that conflicts. Pixels renumbered by the merge count in `changed` and
  `bbox`, as with `palette rm` (D53), even where their color stays the
  same.
*Why*: with several authors, adding a color is the most common header
change, and it touches nothing anyone else made. Refusing a reused key
instead of merging under a fresh key keeps every entry's history simple
and never recolors another author's pixels.
*Consequences*: auto entries take the first free key, so a key freed by an
undo or `palette rm` is often reused, and redoing or undoing the step that
had it needs that entry removed or recolored first.

**D55: `show`, `get` and `stats` in M1** (2026-11-26)
*Status*: partly overtaken by D104: the "until M4" default target.
- **Source**: all three read the target cel, the one drawing ops write
  (`ops.Target`: the first layer and frame until the active layer and
  frame land in M4), following links. Other layers and frames are not
  read. `--layer`, `--composite` and `--frame` come in M4, `--region` in
  M2 and `--ansi` in M3.
- **`show`** prints a grid of palette keys, `KeyWidth` characters per
  pixel. `--grid` is the default and only mode for now. The flags add to
  each other; they are not alternative modes. `--rulers` adds one header
  line per digit of the largest x shown (ones every column; tens,
  hundreds, ... where they change and at a tile's first column, so a crop
  starting at x=13 still reads), and puts each row's y in front of it,
  right-aligned, then two spaces. Ruler digits are right-aligned in
  `KeyWidth` columns. Coordinates are always canvas coordinates.
  `--legend` ends with `legend: ` and, in palette order, each key shown
  with its name and color (transparent only by name), two spaces apart.
- **Cropping and tiles**: a canvas with a side over 64 px is cropped to
  the content bbox unless `--full` is given. An empty one is shown whole.
  Output wider than 128 px (pixels, not characters) is printed in
  128-column tiles separated by a blank line, each with its own rulers.
- **`--json`** never depends on `--rulers` or `--legend`:
  `show` gives `{"ok", "origin": [x, y], "rows": [...], "legend":
  {"<key>": {"name", "color"}}}` with every key in `rows`; `get <x,y>`
  gives `{"ok", "at": [x, y], "key", "name", "color"}`; `stats` gives
  `{"ok", "size": [w, h], "filled", "coverage", "bbox": [x, y, w, h],
  "colors": [{"key", "name", "color", "count"}]}`. `filled` counts
  non-transparent pixels, `coverage` is `filled / (w*h)` rounded to 4
  decimals, `bbox` is omitted when nothing is filled (as for mutating
  output), and `colors` lists the used entries in palette order without
  transparent. Colors are written as in the file.
- **Human forms**: `get` prints `o  #1a1c2c  ink`, like a line of
  `palette list`. `stats` prints labelled lines like `info` (`filled` with
  a two-decimal percentage), then one line per color with its count.
- `get` off the canvas is `out_of_bounds` with `arg` `at`, the same error
  as `px`. `get` takes one point.
*Why*: reading the cel that drawing writes lets an agent check exactly
what it drew; a composite in palette keys can't show opacity or blending
anyway. 64 px keeps the usual sprite sizes whole. Rulers that always use
canvas coordinates let an agent copy a point from cropped output straight
into the next command. A JSON shape that flags don't change is simpler to
parse.
*Consequences*: M4 adds `--layer` and `--composite` to all three and
decides what `show --composite` prints for blended pixels.

**D56: No automatic key widening; `palette widen` instead** (2026-11-26)
*Status*: partly overtaken by D163: a palette step from before a widen can be undone past it.
Supersedes D28's widening line and the automatic switch planned in
file-format.md. Settles the "two-character keys" open question.
- **Existing documents never widen on their own.** When no free key is
  left, the command fails with `palette_full`, as it does now. Once
  `palette widen` exists, the hint names it next to the current
  suggestions.
- **`palette widen`** (M9) is an explicit, undoable op that switches a
  key-width-1 document to key width 2 by doubling every key (`o` → `oo`,
  `.` → `..`). Doubled keys never contain reserved characters and keep the
  first character an agent remembers. Pixels are untouched, because cels
  store indices (D29), so the step is a meta delta only. Its undo and redo
  use D54's whole-header fallback because the key width differs. An older
  palette step can't be undone past a widen until the widen itself is
  undone. Width 2 is never narrowed back except by undoing the widen.
- **New documents** can start at key width 2 when the command that creates
  them needs more than 82 entries (`import`, a palette file in `new`).
  They have no history or memorized keys that could break.
*Why*: a silent rename changes the meaning of everything that already
names keys: the agent's working memory, the `ops` lines in the log (replay,
timelapse, captions) and D54's key-based undo. Over 82 colors is rare in
hand-made pixel art (common palettes stop at 64). It mostly happens on
import, where creating the document at width 2 is safe. A full palette is
also often a signal to reduce colors, not to grow.
*Consequences*: `AutoEntry` keeps returning `palette_full`. Replay runs
`palette widen` in log order, so the ops before it keep their one-character
keys and stay valid.

**D57: Blended composite pixels show as `+`** (2026-11-26)
*Status*: current.
Settles the `show --composite` open question that D55 left for M4.
- **Same color as export**: `--composite` composites visible layers with
  their opacity and blend mode, exactly as `render` and `export` do. A
  pixel whose composite color equals a palette entry's color exactly prints
  that entry's key (the first in palette order if several share it). A fully
  transparent one prints `.`. Any other pixel prints `+` (`++` at key
  width 2).
- **`show`**: `--legend` ends with `+ blended` when one is shown. The JSON
  `legend` gets `"+": {"name": "blended"}` with no `color`, so every
  symbol in `rows` is still explained.
- **`get --composite`** on a blended pixel gives `{"ok", "at", "color"}`
  with the composite color and no `key` or `name`. Its human form is
  `+  #c08070  blended`.
- **`stats --composite`** counts blended pixels in `filled` and as
  `blended` (omitted when 0). They are not listed in `colors`.
*Why*: the grid must not claim a key the exported image doesn't contain.
Nearest-color would quietly lie, and the top opaque layer would hide the
overlay. Agents act on what the grid shows, so an honest "not a palette
color" plus a cheap `get` beats a readable but wrong key. `+` is reserved,
so it can't be confused with a key, and pasting such a grid into grid paint
fails loudly instead of painting the wrong color.
*Consequences*: in finished pixel art semi-transparent layers are usually
baked into palette colors, so `+` mostly appears mid-work, and a future
flatten or lint step can point at exactly those pixels.

**D58: `export` PNG in M1** (2026-11-26)
*Status*: current.
- **Not an op**: `export` changes no document and writes a file outside
  it, so it is a hand-written command like `use` and `undo` (D35, D50).
  Its arguments parse like a generated command's (D37). MCP will expose it as
  the separate `pixopher_export` tool (agent-workflow.md), and batch
  scripts don't export. It takes `-f`, a leading `.pxo` positional and
  `--json`, and reads the document without the lock, like an observation
  op.
- **Arguments**: `export [doc.pxo] <out> [--scale n] [--rgba]`. The format
  comes from the extension of `out`, compared without case. Only `.png`
  exists so far; anything else is `unsupported_format` with arg `out`.
  `--scale` (default 1) outside 1–64 is `usage` with arg `scale`. An
  output side over 8192 px is `too_large` with arg `scale`, and the hint
  names the largest scale that fits.
- **Pixels**: the visible layers of the target frame (frame 0 until M4),
  bottom first, are drawn over transparency with source-over, each pixel's
  alpha multiplied by its layer's opacity, in exact integer math rounded to
  nearest. One opaque layer gives back exactly its palette colors. Blend
  modes other than `normal` aren't defined yet: such a layer is drawn as
  normal and adds a warning. Every fully transparent pixel becomes
  `0,0,0,0`.
- **Indexed or truecolor**: the image's distinct colors are counted after
  that mapping, so duplicate palette colors and different alpha-0 colors
  count once. At 256 or fewer the PNG is indexed (PLTE, plus tRNS when a
  color isn't opaque, at the smallest bit depth). The palette holds the
  used colors in document palette order, so transparent is index 0, then
  colors that aren't palette entries (blends) in the order they first
  appear in row-major order. Otherwise, or with `--rgba`, it is truecolor:
  RGBA, or RGB when every pixel is opaque. The standard library encoder
  chooses that, and `--rgba` only means "not indexed".
- **Writing**: the file is replaced atomically like a document, missing
  parent directories are created, and an existing file is overwritten.
  The output is `{"ok": true, "written": ["<out>"], "warnings": []}`, or
  the path on its own line, with warnings on stderr. The path is printed as
  given, so it doesn't depend on the OS.
- **Deferred**: `--size`, `--format`, path placeholders (`{name}`,
  `{scale}`, ...; for now a placeholder is written literally), `--bg`,
  `--crop auto`, `--padding`, the frame, layer and variant flags, and
  several inputs with `--out` come with the milestones that need them.
*Why*: export is the step that ships assets, so it must match what `show
--composite` will call a palette color (D57), and its bytes must be the
same on every run and OS (cli.md). Indexed PNGs keep sprite files small,
and palette order makes them predictable for tools that read the palette.
The 8192 px cap keeps a 1024 px canvas at `--scale 64` from allocating
gigabytes.
*Consequences*: the bytes depend on Go's `image/png` encoder, which is
pinned by the toolchain. The golden PNGs change when it does. M4 defines
blend modes and replaces the warning.

**D59: The output contract is checked on every transcript line** (2026-11-27)
*Status*: current.
- **Contract check**: the CLI tests check every command they run against
  cli.md. They work out from the arguments and `PIXOPHER_JSON` whether the
  output must be JSON. With `--json`: stdout is exactly one line holding an
  object, stderr is empty, `ok` matches the exit code, an error has only
  `code`, `message`, `hint`, `arg` and `details`, with a known code and the
  exit code that code maps to, and a mutating success has `rev`, `changed`
  and `warnings`, `bbox` only when `changed` > 0, and `dry_run` only with
  `--dry-run`. Without it, an error prints only `error[<code>]: ...` and an
  optional `hint:` line on stderr. A test also keeps the error code list and
  the exit code table in cli.md equal to `internal/errs`.
- **Help and completion**: `help`, `--help` and `completion` print text even
  with `--json`. Help is for people; `schema --json` (M8) is the machine
  form. Completion's output is a shell script.
- **Plain commands**: `use` and `version` check their positionals like
  generated commands do: `missing argument <file>` with `arg`, or
  `unexpected argument "x"`, instead of cobra's wording.
- **Write errors**: a failed atomic write (a document or an export) is `io`
  with `can't write <path>: <cause>`. It names the target, not the temp
  file, and states permission and missing-directory causes the same way on
  every OS.
*Why*: a golden file records whatever the code printed, so it can't by
itself show that the output follows the spec. The temp file's random name
made the same failure print a different message on every run.

**D60: A pixel whose index names another entry has changed** (2026-11-27)
*Status*: partly overtaken by D167: the output. The undo record still keeps
these pixels.
Found by the undo identity test of every op through the engine.
- **Rule**: a step's pixel delta is kept when the index changes, and also
  when the index stays but the step's palette change makes it name another
  entry (by key). `palette rm g --replace G`, with `G` right after `g`,
  moves the `g` pixels onto `G` without changing their index, because `G`
  slides into it. Those deltas used to be dropped, so undo restored entry
  `g` and left its pixels as `G`. Only the D54 key-matching undo lost them;
  undo by index would have been correct by accident.
- **Where**: `NetPixels` decides, from the meta deltas of the changes it
  combines, for drawing steps (`Ctx.Finish`), for the deltas undo and redo
  write, and for `changed` and `bbox` across a transaction. Writes that
  keep the index are recorded so it can.
- **Output**: those pixels count in `changed` and `bbox`, so `palette rm
  red --replace blue` on a red pixel now reports it.
*Why*: a delta says what a pixel showed before and after, and with key
matching an index alone no longer says that.

**D61: How the 64x64 budget is checked** (2026-11-27)
*Status*: current.
- **What**: each command of the M1 done-when flow (`px`, `line`, `rect`,
  `fill`, `undo`, `redo`, `show --grid --rulers --legend`, `stats`, `export
  --scale 8`) on a 64x64 document with the default palette, every pixel
  set in a pattern RLE can't shorten, and 300 transactions of history.
  `new` isn't timed: it writes a fresh document without loading one or
  reading a log, so it costs less than any drawing command.
- **How**: in-process through the CLI's `execute`, so the command tree,
  lock, load, apply, atomic write with fsync and log append all count;
  only process start is left out (about 3 ms more for the built binary,
  whose medians are 6-8 ms).
  21 runs per command, and the median must be under 15 ms. At the time of
  writing the medians are 3-5 ms, and under 1 ms for `show` and `stats`.
- **When**: `TestBudget64` runs only with `PIXOPHER_BUDGET=1` and without
  the race detector, so a busy laptop or `go test -race` doesn't fail it.
  CI runs it in a step of its own, on Linux only: fsync and virus scanning
  on shared macOS and Windows runners make their timings noise.
  `BenchmarkCommand64` gives the same numbers for profiling.
*Why*: a timing check that fails at random gets ignored, and one that
never runs proves nothing. A median over runs on one OS is the steadiest
signal that still catches a real slowdown.

**D62: Batch script details** (2026-11-27)
*Status*: partly overtaken by D104: the "until M4" default target.
- **Lines**: scripts are split on `\n`, and a `\r` before it is dropped,
  so CRLF scripts run the same on every OS. Line numbers count every
  physical line from 1, blank and comment lines included. A line whose
  first non-blank character is `#` is a comment. Elsewhere, a `#` that
  starts a token and is followed by a space, a tab or the end of the line
  starts a comment; any other `#` belongs to its token. Tokens follow shell
  rules: `'...'` is literal, `"..."` takes `\` before `\ " $` and a
  backtick, and a backslash outside quotes escapes the next character. A
  quote must close on its own line. This reads what `ops.Quote` writes.
- **Ops**: a line calls an op of the registry that changes an existing
  document. Two-word names (`palette add`) are tried first. Observation
  ops, `new` and the non-op commands (`undo`, `run`, `export`, ...) are
  `usage` errors with a hint. The common flags (`-m`, `--as`, `-f`, ...)
  are unknown flags in a script.
- **Steps**: `---` alone, or followed by a space or tab and a message,
  starts a step; the message is taken as is. Steps without calls are
  dropped. A step with no message of its own (the lines before the first
  `---`, or a bare `---`) gets the `-m` caption.
- **`@set`**: takes `layer=<name|index>` and `frame=<index|tag:name>`, at
  least one, each once, in any order. It is checked against the document
  when it applies: `unknown_layer` or `unknown_frame`, and every `tag:`
  frame is `unknown_frame` until tags land (M4). The target holds until the
  next `@set`, across steps. `@set` lines are logged in the entry's `ops`
  in their canonical form (`@set layer=top frame=0`, keys in that order),
  and an entry that starts on a target other than the default first
  restates it as `@set layer=<name> frame=<index>`, so every entry replays
  on its own.
- **Errors**: the whole script is parsed before the lock is taken. A line
  that fails, while being read or applied, fails the run as `script_error`
  (exit 2, whatever it wraps) and nothing is written. The error's message
  is `line <n>: <code>: <message>`, its hint, `arg` and `details` are the
  wrapped error's, and it adds `line` (the number) and `cause` (the wrapped
  code). Errors that belong to no line (`no_file`, `locked`, `rev_conflict`,
  `io`) are not wrapped.
- **`--continue-on-error`**: a failing line is skipped instead, and what it
  wrote before failing (pixels and header) is rolled back, so the result is
  the same as a script without that line. Each skip adds the warning `line
  <n> skipped: <code>: <message> (<hint>)`, in line order, and the exit
  code is 0. A skipped `@set` leaves the target as it was.
  `--atomic` is not a flag: atomic is what a run is without
  `--continue-on-error`.
*Why*: line numbers that match the editor and shell-style quoting are what
an agent writing a heredoc expects. Keeping `@set` in the log means a
replay never needs the script, and a top-level `line` and `cause` let an
agent branch on the real problem without parsing the message.

**D63: `--pace` without a server** (2026-11-27)
*Status*: current.
`run --pace <duration>` takes a Go duration from 0 to 10s (`40ms`); a bare
number or a negative one is a `usage` error. The engine has an op-event
hook: with `Options.OnOp` set, it sends one `op` event per applied call
(not for `@set` or skipped lines), with the pixels the call wrote, and
waits the pace after each, before the file is written once at the end. In
direct mode nothing listens, so the CLI sets no hook, the run never waits,
and `--pace` changes nothing. `serve` (M7) attaches the hook and streams
the events.
*Why*: in direct mode the file is written once, so viewers watching it
can't see single strokes, and waiting would only hold the lock longer.
The flag is still accepted, so scripts and agents can use it now and get
pacing when a server runs.
*Consequences*: in M7, events go out before the transaction commits, so a
run that later fails has shown strokes that never land. The server must
tell viewers to reload in that case.

**D64: Grid paint details** (2026-11-27)
*Status*: current.
- **One-token form**: a grid argument (`KindGrid`) is one token, its rows
  joined by `,` (reserved, so never part of a key): `grid 4,2
  ..oo..,.oRRo.`. This is the canonical form in logged lines, so a run
  with grid blocks replays from the log alone, and it also works on the
  command line and in scripts. On the CLI, a grid that is not given is
  read from stdin, one row per line. In a script, a line that ends in a
  bare (unquoted) `<<` starts a block: the lines after it, up to one that
  is exactly `>>`, are the rows. `---` and `#` lines inside a block are
  rows. A row that is `>>` can't be written in a block (use the one-token
  form), a one-row grid that starts with `<<` must be quoted, and
  `<<EOF` is a `usage` error that points at bare `<<`. Block and stdin
  rows are trimmed of spaces, tabs and `\r`, blank lines before the first
  row and after the last are dropped, and a row with a `,` is an
  `invalid_color` error. An unclosed block is a `usage` error on the
  `grid` line, and it takes the rest of the script with it. The block is
  consumed even when its line fails, so `--continue-on-error` never reads
  rows as ops. Only ops with a grid argument take a block.
- **Cells**: a cell is `key_width` characters. A `--legend` letter comes
  first, then `.` (left alone, or erased with `--opaque`), `_` (always
  erased), then a palette key. A cell with a reserved character (`+` from
  `show --composite`, `#`, `-`, ...) is `invalid_color`, and any other
  unknown cell is `unknown_color`. Nothing is skipped or guessed.
- **Shape**: rows are checked before cells. A row that isn't a whole
  number of cells, or not as wide as row 1, is `grid_mismatch`. A grid
  with no cells is a `usage` error. The grid may reach off the canvas and
  is clipped, like every shape (D48).
- **Errors**: grid errors have `arg` `grid` and `details` `{"row": n}`,
  plus `"col": n` (in cells) when one cell is at fault, both from 1. In a
  `run`, the `script_error` line is the `grid` line, so `details.row` is
  what points at the row inside the block.
- **Legend**: `letter=color` pairs separated by spaces. A letter is one
  cell that could be a palette key (not `.`, `_` or a reserved
  character), given once; bad pairs are `usage` errors with `arg`
  `legend`. Letters shadow palette keys for the call. Colors use the full
  syntax and resolve against the palette, all of them before painting, so
  a bad one fails even when no cell uses it; `.` paints transparent, as in
  `px`. Raw hex colors get their auto entry on their first pixel on the
  canvas, in row-major order, and letters with the same hex share one
  entry. The legend is logged as given (quoted), not normalized: spacing
  changes only the log text, never the result.
- **Symmetry** applies to grid paint like every draw op once `sym` lands.
*Why*: one token per grid keeps D34's one-line canonical form, the log's
`ops` and captions single lines, and `,` is the only reserved character
that reads naturally as a row break. Failing on every cell that is not a
key means a pasted composite grid can't paint wrong colors (D57). Rows
counted from 1 match script line numbers.

**D65: A repeat group may be followed by fixed positionals** (2026-11-27)
*Status*: current.
The repeated positionals (D40) may sit in the middle: fixed positionals
after the group (the tail) are taken from the end of the line, one token
each, and the group gets the tokens in between. A tail positional must be
required and take one token (not a rect or area), and a spec has one group.
`ArgSpec.Min` gives a one-member required group a least number of
repetitions; fewer is a `usage` error naming the group, `need at least 3
<point>, got 2`, with the form as its hint. Usage lines write the member
`Min` times: `polyline <point> <point> [<point> ...] <color>`. A missing
color is then a short group, since the last token is taken as the color.
This supersedes D40's "repeated positionals followed by fixed ones are left
for M2".
*Why*: `polyline` and `poly` take their points first and the color last,
as cli.md always showed them, and one rule (the tail from the end) keeps
parsing unambiguous without looking at what a token looks like.

**D66: Coordinates name pixel edges; half points and numbers** (2026-11-27)
*Status*: current.
Pixel `x` spans `x..x+1`, so its center is at `x+.5`. Whole-number pixel
addresses (`px`, `line`, `rect`, `grid`, ...) are unchanged; the rule
decides fractional geometry. An `ellipse` or `circle` with a whole center
sits between pixels and has an even width (`circle 16,16 4` is 8 wide); a
`.5` center is a pixel's center and gives an odd width (`circle 8.5,8.5
3` is 7 wide). A `poly` with whole vertices covers what a rect with the
same corners covers. This matches `sym`, where an axis on `.0` mirrors
pixel edges, so `circle 16,16 r` and `sym x --axis-x 16` use the same
number. It also matches rect and region boxes and SVG/PNG pixels. It
replaces drawing.md's earlier "`.5` center gives an even width".
Two argument kinds carry it:
- **`halfpoint`**: `x,y`, each a whole number or `.5` within ±1048576.
  The whole part needs a digit (`-0.5`, never `-.5`, which reads as a
  flag), and the canonical text drops `.0`. Ops get it doubled
  (`HalfPoint{X2, Y2}`), so all shape math is in integers and the same on
  every platform. Finer fractions aren't needed on a pixel grid: whole is
  a pixel edge, `.5` a pixel center.
- **`number`**: a decimal with at most 4 digits after the point (a digit
  before it, too), stored in ten-thousandths. The canonical text is the
  shortest form, so `0.50` logs as the default `0.5` and is left out.
*Why*: the user chose the edge convention because shapes, mirror axes,
rects and exported pixels then share one rule. The cost is that a circle
centered on pixel 8 is written `8.5,8.5`; examples and help say so.

**D67: Shape details for ellipse, circle, poly and polyline** (2026-11-27)
*Status*: partly overtaken by D69: the ring around a pixel and the midpoint circle's L's.
- **Ellipse**: the midpoint ellipse in doubled units, so odd and even sizes
  share one rule. The curve passes through the centers of the outermost
  pixels of its `2*rx(+1)` by `2*ry(+1)` box. In the flat part of each
  quarter, each column takes the row nearest the curve, stepping at most
  one row; the steep part does the same per row. A ring around a pixel is
  exactly the classic midpoint circle (tested for r = 1..60). Where a thin
  ellipse leaves a gap between the two parts, a line joins them. The fill
  is every pixel between the borders of its row. The shape touches all
  four sides of its box and is symmetric in both axes by construction.
  An outline may double a pixel where symmetry forces it: the flat ends of
  an even-height ellipse need a 2x2 block, and the midpoint circle has an
  L at each 45° step.
- **Filled by default**, `--outline` for the border only, like `rect`
  (D48). cli.md's `[--fill|--outline]` would give two spellings for one
  call.
- **Radius** is 1..16384 (`raster.MaxRadius`), a `usage` error otherwise,
  so the midpoint products stay within int64. The canvas is at most 1024.
- **Poly**: even-odd rule at pixel centers, in integers. A center exactly
  on an edge (possible with `.5` vertices) counts as inside, which keeps
  mirrored polygons mirrored. Vertex order doesn't matter. At least 3
  points.
- **Polyline**: whole-pixel points (it is built from `line`), at least 2.
  A point given twice in a row is dropped, and a shared point is drawn once. Unless
  `--raw`, a joint whose pixel is an L-corner is left out (its path
  neighbors are one horizontal and one vertical step away). The first
  point of a `--closed` path is a joint too. A joint between two
  horizontal or vertical segments keeps its corner, so a square path has
  square corners and `polyline 1,1 6,1 6,6 1,6 --closed` equals `rect 1,1
  6,6 --outline`.
*Why*: agents and pixel artists expect the midpoint shapes. The L-corner
filter is there for the joints that sloped segments make, not to cut the
corners a path asks for.

**D68: Gradient and dither details** (2026-11-27)
*Status*: current.
- **Patterns** (`internal/fx`): `checker` (2 levels) and the Bayer
  matrices `bayer2`, `bayer4`, `bayer8`. A pixel takes the second color
  when its threshold `(t+0.5)/n` is below the level, so 0 is all first
  color, 1 all second, and 0.5 is a checkerboard with every pattern.
  Thresholds use canvas coordinates (`x mod size`, `y mod size`), not the
  corner of the rect, so neighboring fills tile without seams.
- **`dither <area> <a> <b>`**: `--level` is `b`'s share, 0..1 (a `usage`
  error otherwise), default 0.5. `--pattern` defaults to `bayer4`. Both
  colors resolve before painting, so the same raw hex twice shares one auto
  entry. Auto entries are added in row-major order of first use. The area
  takes `%region` with the region slice.
- **`gradient <rect> <ramp>`**: the ramp's steps from darkest (0) to
  lightest, along `--dir down|up|right|left` (default `down`: darkest at
  the top). A pixel samples at its center, so the bands are nearly equal
  and symmetric (8 px over 3 steps is 3, 2, 3). `--dither` defaults to
  `none` (drawing.md: "with `--dither`") and takes `checker` and the Bayer
  patterns, like `dither`. With a pattern, each pixel between two band
  centers dithers between those steps by its distance to them, so the
  whole ramp blends. The ramp's base step (D26) plays no part. An unknown ramp is
  `unknown_color` "no ramp named", with `arg` `ramp`, as in `ramp rm`.
*Why*: the same pattern set and threshold rule in both ops means a
gradient's transitions and a hand-placed dither line up.

**D69: Ellipse and circle outlines are pixel-perfect** (2026-11-29)
*Status*: current.
After the midpoint curve of D67 is built, its outline drops every
L-corner that can go: a pixel with a horizontal and a vertical neighbor on
the outline, none of whose 4-neighbors is such a pixel too. Its two
neighbors touch diagonally, so the outline stays 8-connected and still
reaches all four sides of its box. The test looks across the axes, so a
removal is always mirrored, and a double whose pixels are each other's
mirror images (the 2x2 cap at the ends of a thin even-height ellipse)
stays. The fill ends at the outline in every row, so `ellipse` filled and
`ellipse --outline` line up: a filled shape never pokes out past its own
outline. A circle around a pixel is now the midpoint circle without those
doubles (the 9-px circle steps `...ooo...`, `..o...o..`, `.o.....o.`).
This supersedes D67's "a ring around a pixel is exactly the classic
midpoint circle" and its note that outlines keep the midpoint circle's
L's. `lint`'s `doubled-line` flags exactly the doubles this rule removes,
which settles the open question of how the rule treats shape outlines.
*Why*: `line` and `polyline` already avoid L-corners, and pixel artists
clean them out of circles by hand. If the tool drew them, its own lint
would warn about its own shapes and `lint --fix` would reshape them.

**D70: Symmetry mirrors the pixels a draw call wrote** (2026-11-29)
*Status*: current.
`sym` sets the document's `[symmetry]`: a mode (`off`, `x`, `y`, `xy`)
and both axes. It is a mutating op, so it is one undoable step. An axis is
a `number` that must be whole or `.5` (otherwise `usage`) within
`0..width` or `0..height` (otherwise `out_of_bounds`), with `arg`
`axis-x` or `axis-y`; an axis left out keeps its value, and the axes are
kept while the mode is off.
- **How**: a spec with `Sym` marks a draw op that symmetry mirrors.
  `ops.Run` records the pixels the call writes through `Ctx.Set`, then
  writes each one's final color at its mirror images, in the same step.
  Pixel `x` lands on `2a-1-x` for axis `a`; the math uses doubled axes,
  so it is all integers. Mirror images off the canvas are clipped.
- **Order**: the call's own pixels win, so a shape across the axis keeps
  both sides. Among mirror images on the same spot (only with `xy`), the
  first source in row-major order wins, mirrored across x before y before
  both. The result is the same bytes on every platform.
- **Which ops**: `px`, `line`, `rect`, `fill`, `erase`, `grid`, `ellipse`,
  `circle`, `poly`, `polyline`, `gradient` and `dither`. Not `replace`,
  `fill --contiguous=false` or `clear`, which recolor by color or the
  whole cel and have no geometry, nor palette, ramp, `sym` and `mirror`
  ops. A test fails when a `draw` op neither takes symmetry nor is on the
  exempt list. A contiguous `fill` mirrors the area it painted instead of
  flooding again from the mirrored seed; on symmetric art the two agree.
- **`--no-sym`** is not a common flag of every mutating command, as
  cli.md first listed it: the registry adds it to exactly the ops with
  `Sym`, as an op argument. So it parses the same in `run` scripts, shows
  in each op's help and schema, and is kept in the logged line, which
  then replays the same.
- `info` reports `symmetry` (`mode`, `axis_x`, `axis_y`) so an agent can
  see what its draw calls will do.
*Why*: mirroring the written pixels, not the call's arguments, works for
every op without per-op geometry and gives symmetric textures too (a
Bayer dither run again on the mirrored rect would not be a mirror image).
Letting the call's own pixels win means symmetry never undoes what was
asked for.

**D71: `mirror` details** (2026-11-29)
*Status*: current.
`mirror h` copies the left half onto the right, `mirror v` the top onto
the bottom; `--from right` or `--from bottom` copies the other way. A
`--from` that doesn't fit the direction is `usage` with `arg` `from`.
Transparent pixels are copied too, so the target half becomes an exact
mirror image. The axis is the document's symmetry axis (`axis_x` for `h`,
`axis_y` for `v`), on or off, which is the canvas center unless `sym`
moved it; a center column or row on a `.5` axis stays. `--region` takes a
rect for now and mirrors across its center, computed before clipping to
the canvas; `%name` references arrive with the region slice. `mirror` is
never mirrored by symmetry again and checks layer lock like draw ops.
*Why*: using the symmetry axis makes `mirror` the one-shot form of `sym`
for a sprite that isn't centered on the canvas, without a second axis
flag; a rect's center is the natural axis when a region is given.

**D72: No `run --step-messages`** (2026-11-29)
*Status*: current.
The flag is dropped from cli.md. It was listed without a meaning. `run`
keeps printing one result line for the whole run.
*Why*: `pxo log` already lists every step with its rev, ops and bbox.
Adding a flag later breaks no one; removing a public one does.
*Consequences*: if per-step output is ever needed, it comes as a new flag
with a defined `--json` shape.

**D73: A `cmd/pxo` main for `go install` users** (2026-11-29)
*Status*: current.
Hints and docs keep saying `pxo`. M3 adds `cmd/pxo`, a few-line main that
runs the same root command as `cmd/pixopher`, so
`go install github.com/CeyhunBoran/pixopher/cmd/pxo@latest` works. The
README install section lists both commands. Release archives ship both
binaries as before.
*Why*: agents copy hints literally, and a hint that names a missing binary
wastes a turn. Short names keep hints and docs cheap to read. Making hints
follow argv[0] would make output depend on how the binary was invoked.
*Consequences*: the two mains must stay identical apart from their package
path; a test checks that both build.

**D74: Inside tmux, `watch --mode auto` picks halfblock** (2026-11-29)
*Status*: current.
When `TMUX` is set, `auto` skips the kitty and sixel detection queries and
uses halfblock. `--mode kitty` or `--mode sixel` forces graphics for users
who set up tmux passthrough themselves. Outside tmux, detection stays as
planned.
*Why*: capability queries through tmux are unreliable, and a failed
graphics mode leaves stale or missing images that are hard to diagnose.
Halfblock always works and still shows square pixels.
*Consequences*: live-view.md and the M3 kitty item say so. The M3 done-when
check runs kitty outside tmux.

**D75: Windows saves retry the rename; `serve` uses Unix sockets there too** (2026-11-29)
*Status*: current.
Supersedes the "`127.0.0.1` TCP with a token on Windows" transport in
architecture.md.
- **Rename**: on Windows, when the final rename fails with an
  access-denied or sharing-violation error, the engine retries it with a
  short backoff, bounded to about a second and always within the held
  lock. Other errors fail at once, as now.
- **Transport**: `serve` listens on a Unix socket on every OS (AF_UNIX
  exists on Windows 10 1803 and later). Where that fails, it falls back to
  `127.0.0.1` TCP with a token. No named pipes.
*Why*: antivirus scanners, the search indexer and image viewers briefly
hold files open on Windows, which makes a plain rename fail now and then.
One socket code path on every OS is less to test than a second transport,
and it adds no dependency.
*Consequences*: the rename retry lands in M3, with the Windows release
binaries. The CI matrix already runs Windows.

**D76: Built-in palettes need the author's permission or license** (2026-11-29)
*Status*: overtaken by D169: palettes whose author has published no terms ship
too, with credit.
A built-in palette ships only when its author's own terms allow
redistribution, or the author agrees when asked. Every one is credited in
`palettes/README.md`. `default` keeps the Sweetie 16 colors while GrafxKid
is asked.
*Why*: whether a color list can be copyrighted is doubtful, but crediting
and respecting palette authors is a firm community norm. Lospec pages often
state no license, so asking is the only clean way.
*Consequences*: the M10 palette library is limited to palettes with a
recorded permission. What `default` becomes if GrafxKid doesn't answer
stays in open-questions.md.

**D77: Lint thresholds are tuned on fixtures and overridable** (2026-11-29)
*Status*: current.
The ΔE limits of `near-duplicate-color` and `low-contrast-ramp`, and the
step tolerance of `jaggy-line`, get defaults in M5. The defaults are tuned
against about ten hand-drawn good and bad fixtures per rule, kept as golden
tests. Each threshold can be overridden in the document's `[lint]` table.
`jaggy-line` accepts step lengths that change steadily (curves) and flags
only irregular ones.
*Why*: agents treat every warning as an instruction, so a rule that's too
strict makes them "fix" good art. One setting can't suit every style, so a
document can loosen a rule for its own style.
*Consequences*: M5 names the `[lint]` keys and records the numbers.

**D78: `shade` uses per-region light and occluders on top of the distance field** (2026-11-29)
*Status*: current.
The distance-field pseudo-normal stays as the base. `shade` also takes
per-region light overrides and occluders (a region that casts a shadow on
the pixels below it, like a hat brim), using the existing regions as masks.
M6 names the flags. The M6 prototype is compared against hand-shaded
fixtures, including a pillow-shaded one: output that looks like the pillow
fixture fails.
*Why*: a distance field alone drifts toward pillow shading and can't
produce cast shadows, which are what make a sprite read as 3D.
*Consequences*: drawing.md lists the extra inputs as [M6]. A
`pillow-shading` check in lint can reuse the same fixtures.

**D79: Direct mode for every canvas size, with a measured budget** (2026-11-29)
*Status*: current.
Direct mode stays the default up to the 1024x1024 limit. A benchmark
applies one op to a full 1024x1024 document (load, apply, save, log). The
budget is about 100 ms per command on a current laptop. If a change pushes
the benchmark past it, the change is revisited; large documents are not
pushed to `serve`.
*Why*: most pixel art is far smaller (16–256 px), and an agent's thinking
time per command is seconds, so one mode for everything is simpler to
explain and test.
*Consequences*: the benchmark lands with M7, next to the server, so both
modes can be compared.

**D80: Timelapse captions use Spleen 5x8** (2026-11-29)
*Status*: partly overtaken by D155: the caption font scale is a quarter of `--scale`, at least 1.
The caption font is Spleen 5x8 by Frederic Cambus (BSD 2-Clause): 5x8
glyphs for exactly the printable ASCII characters. Its BDF file is vendored
with its license and credited. A generator converts the glyphs to Go
source, so nothing parses a font file at run time. Other characters render
as `?`. Captions are scaled by the same whole-number `--scale` as the
frame, never smoothed.
*Why*: text on pixel art should sit on the same pixel grid. A
well-designed existing font reads better than one drawn for the occasion.
Spleen 5x8 is made for low resolutions, covers just what captions need,
and its BSD license fits an MIT project.
*Consequences*: golden timelapse tests cover the font, and the font's
license file ships in the repository.

**D81: No telemetry** (2026-11-29)
*Status*: current.
pixopher sends no usage data. Its only network use is `serve` on the local
machine.
*Why*: it's what users of an open-source CLI expect, and it keeps
endpoints, privacy policies and their upkeep out of the project. Issues on
GitHub are enough feedback.
*Consequences*: vision.md lists it as a non-goal.

**D82: `default` keeps Sweetie 16, with credit** (2026-11-29)
*Status*: current; D169 extends the exception to the other palettes.
Settles the Sweetie 16 open question and makes an exception to D76 for
`default`. An email asking GrafxKid for permission bounced, and the author
looks inactive. `default` keeps the Sweetie 16 colors, credited to
GrafxKid in `palettes/README.md` with links to their pages. If the author
ever objects, `default` is replaced.
*Why*: whether a list of 16 colors can be copyrighted is doubtful, the
palette is widely used with credit, and the community norm is to credit
the author, which pixopher does. Replacing `default` now would churn many
golden files for little gain.
*Consequences*: D76 still applies to every other built-in palette (M10).

**D83: WebP export uses nativewebp and is lossless only** (2026-11-29)
*Status*: current.
Settles the WebP encoder open question. WebP export uses
`github.com/HugoSmits86/nativewebp` (MIT, pure Go, no CGO; its only
dependency is `golang.org/x/image`). It writes lossless (VP8L) WebP, so
`--lossy` and `--quality` are dropped for WebP; JPEG stays the lossy
preview format.
*Why*: on 2026-11-29 it gave byte-identical output for 256 to 1024 px
sprites at 1, 2, 4, 8 and 16 CPUs, and every pixel survived a round trip.
`deepteams/webp` (MIT, lossy and lossless) was considered, but its output
bytes changed between one CPU and several (lossy always, lossless at
512 px), which breaks the same-bytes rule. Lossy WebP blurs pixel art like
JPEG does.
*Consequences*: M9 adds the dependency. nativewebp also writes animated
WebP (`EncodeAll`), which makes that idea cheap later.

**D84: Parts and `stamp`** (2026-11-30)
*Status*: current.
- **Symmetry**: `stamp` takes symmetry like the other draw ops (`--no-sym`
  skips it), whatever its `--flip` and `--rot`. The mirror copies the pixels
  the stamp wrote, so stamping a part on the left half also draws its mirror
  image on the right. This replaces drawing.md's earlier line that `stamp`
  with `--flip` is not mirrored again.
- **Transform order**: `--flip` first, then `--rot`, which turns the part
  clockwise (90 puts the top-left pixel at the top-right).
- **Alignment** uses the part's size after `--rot`. With w and h that size
  and (x, y) the point, the top-left goes to `tl` (x, y), `c` (x - w/2,
  y - h/2) and `bc` (x - w/2, y - h + 1), with integer division. On an even
  side the point is the pixel just right of or below the middle; the bottom
  row of `bc` is on the point's row.
- **`part save`** keeps the rect's size (no crop to content), so a saved
  part aligns like the rect it came from. A rect that reaches off the canvas
  is `out_of_bounds`, not clipped. It reads the target cel's frame on the
  target layer or `--layer` (a name or an index, like `@set layer=`).
- **`part add`** takes palette keys and `.` only. It has no `--legend`, and
  `_` is `invalid_color`, since a part has one kind of transparent pixel and
  `stamp --opaque` decides whether it clears the target. A part is at most
  1024x1024 (`too_large`).
- **Names**: adding a part whose name is taken (`part add`, `part save`) is
  `already_exists`, as for palette entries and ramps; `part rm` first to
  replace it. A missing part is `unknown_part`, arg `name` (or `part` for
  `stamp`).
- **Group**: the part commands are in the `parts` group; `stamp` is a
  `draw` op.
*Why*: the M2 goal is a symmetric character drawn from its left half, and
an unmirrored stamp would need every part stamped twice. Clockwise matches
how image editors name rotation. Failing on an off-canvas rect and keeping
transparent borders makes a part's size predictable from the command that
saved it.

**D85: Regions, anchors and references** (2026-11-30)
*Status*: current.
- **Commands**: `region set/rm/list` and `anchor set/rm/list`, in the
  `markers` group. `set` adds the marker or moves it (no `already_exists`,
  unlike parts, since a marker holds no pixels to lose). A region's rect
  and an anchor's point must lie on the canvas (`out_of_bounds`), as the
  file format requires. `anchor set --frame` moves an existing anchor in one
  frame (`unknown_anchor` when it has no default yet); `anchor rm` drops
  the anchor and every frame's position for it. Removing a marker keeps the
  pixels drawn with it.
- **Syntax**: `@name`, `%name`, and `%name.<point>` with the points
  `center`, `tl`, `tr`, `bl`, `br`, `top`, `bottom`, `left` and `right`.
  An anchor or a named point takes an offset, `+dx,dy`, or `-dx,dy` when dx
  is negative; the canonical text uses the sign of dx for the `+` and drops
  a zero offset. A bare region takes no offset. A rect or area positional
  also takes a point reference and a size as two tokens (`@eye 2,2`).
- **Where**: every point, rect, area and half-point argument, positional
  or flag. A region where a point is needed, or a point where a rect is
  needed, is `usage` (an area takes a point as one pixel). That is checked
  when the line is parsed, before the document is read, so it comes first
  even when the name is also missing (`px %hed ink` is `usage`;
  `px %hed.center ink` is then `unknown_region`).
- **Named points** are pixels inside the region: `tl` (x, y), `br`
  (x+w-1, y+h-1), and the middle (x + w/2, y + h/2) is the pixel right of or
  below the middle on an even side, as `stamp --align c` uses (D84).
  `top`, `bottom`, `left` and `right` are on the middle column or row.
- **Half points** (`circle`, `ellipse`, `poly`): a reference is its pixel's
  center (x+.5), except that `center`, `top`, `bottom`, `left` and `right`
  use the region's exact middle on the axis they center on. So
  `ellipse %head.center rx,ry` is centered on an even region (a whole
  center) and an odd one (a .5 center) alike.
- **Resolution**: parsing needs no document, so `Parse` keeps a `Ref` in
  the Args; `ops.Run` and `ops.Observe` resolve it just before the op runs,
  against the document as it is then, reading anchors of the target frame.
  So a region set earlier in the same `run` is usable on the next line,
  and resolution errors go through `--continue-on-error` and line numbers
  like any op error. A missing name is `unknown_region` or `unknown_anchor`
  with a "did you mean" hint, naming the argument.
- **Logged lines keep references** as written (`stamp eye @eye_l`), not
  the coordinates they resolved to.
- **Also in this slice**: `replace --region` and `show --region` (a rect or
  `%r`, clipped to the canvas).
*Why*: names in the log say what the agent meant, and captions read
better. Undo works from deltas, and replay runs the logged lines in order
(the `region set` lines included), so the references resolve the same
way. Pixel-based named points make `stamp ... %r.bottom --align bc` stand a
part on the region's last row, and the half-point rule keeps round shapes
centered in a region whatever its parity.

**D86: `anchor rm --frame` removes one frame's anchor position** (2026-12-01)
*Status*: current.
`anchor rm <name> --frame n` removes the position frame `n` gives the
anchor, so that frame falls back to the default. The anchor and the other
frames' positions stay. Without `--frame`, `anchor rm` still removes the
anchor and every frame's position (D85). `--frame` takes an index or
`tag:<name>`, like `anchor set --frame`. A frame that has no position for
the anchor is an error rather than a silent no-op; its code is settled with
the code. It comes with the frame commands in M4, and removing a frame (M4)
also drops that frame's anchor positions.
*Why*: it mirrors `anchor set --frame`, so no new argument shape or command
is needed, and undo covers a forgotten flag. A `--default` flag on `set`
would make its point argument conditional, and collapsing an override that
equals the default would be invisible and would drag the frame along when
the default moves.

**D87: Palette choice is metadata plus a written rule, not a command** (2026-12-01)
*Status*: current; D169 settles the command's grammar and JSON.
Each built-in palette carries metadata next to its colors: the color count,
tags (`warm`, `cool`, `muted`, `bright`, `high-contrast`, `retro-console`,
`4-shade`, ...), a one-line "good for", and its ramps. `palette library
--json` and `pixopher://palettes` return it, so an agent can filter by count
and tags. `guide palettes` states the rule: use the palette the user names;
else match the request's style words against the tags; else pick by sprite
size (4-16 colors for small sprites, 32-64 for scenes); else `default`.
There is no `palette suggest` command. This lands with the library in M10.
*Why*: data plus a written rule keeps the choice visible in the agent's
reasoning and easy to change, where a command would hide a fuzzy heuristic
inside public API.
*Details*: D88 settles the tag list, where the metadata is stored, and the
too-many-colors warning.

**D88: Palette tags are a fixed list, kept in the palette files, with a lint rule for too many colors** (2026-12-01)
*Status*: current; D169 settles the rule for too many colors, which has no
threshold key of its own.
- **Tags** come from a fixed list documented in `palettes.md`. A test over
  the embedded palettes rejects an unknown tag.
- **Metadata** (D87) lives in each embedded palette file, next to its
  colors, so a palette and its description travel together. The README
  keeps the human attributions (D76).
- **Too many colors**: a document that uses far more colors than its size
  suggests (a 16x16 sprite with 64 colors, say) gets a lint rule, with
  thresholds tuned on fixtures and overridable in `[lint]` (D77). `show` and
  `look` stay plain observations.
*Why*: a fixed list stops near-synonyms from drifting apart, so an agent's
match against a request finds every fitting palette. A lint rule reuses the
threshold and override machinery, and keeps style advice out of commands
that agents read as facts.

**D89: `--mask` is an op argument for the pixel-writing ops** (2026-12-01)
*Status*: current.
- **Syntax**: `--mask %head` (a whole region) or `--mask body` (a layer name
  or index). Layers have no sigil, as in `--layer`; a missing layer whose
  name is a region gets the hint `a region is written %name`. `@anchor`,
  `%r.center` and an offset are `usage` at parse time, like D85; a missing
  name is `unknown_region` or `unknown_layer` with `arg: mask`.
- **Where**: a spec bit, `Spec.Mask`, like `Sym`: the registry adds the flag
  (so it works in `run` lines and is kept in the logged line, and replay
  re-resolves it). Ops with it: `px line rect fill erase replace clear
  gradient dither grid stamp ellipse circle poly polyline mirror`. Palette,
  marker, part, `sym` and `new` don't take it (an unknown flag).
- **Meaning**: a mask only clips writes. `Ctx.Set` ignores a pixel outside
  it, before the write is recorded, so it never becomes a mirror source. A
  hex color adds its auto entry only when a pixel inside the mask is
  painted (D48). `replace --region` and `mirror --region` intersect with the
  mask. `SetAt` (palette rm) is never masked.
- **Layer masks** are the layer's non-transparent pixels in the target
  frame, snapshotted before the call, so `erase --mask shine` on `shine`
  clears all of it. Layer commands arrive in M4; until then it is tested on
  Go-built documents.
- **Symmetry**: mirrored pixels must be inside the mask too (the plain
  reading of "only affect pixels inside"). A mask on one half therefore
  drops the mirrored half: use a region centered on the axis to mask both.
- **`fill`**: the mask is a wall. The flood only spreads through masked
  pixels, so a masked fill never leaks around an obstacle that is outside
  it, and a seed outside the mask fills nothing (no error).
*Why*: this is what lets one call reach past a part (a big dither or a
recolor) and still stay inside it, which `--region` can't say for a named
body part that other calls also use. An op argument is the only form that
works inside a `run` script, where the engine flags don't reach. Strict
mirroring and a flood wall are the simplest rules that match what an
editor's selection does.

**D90: `watch` in M3 slice 1: halfblock and ascii, a one-shot read, bubbletea v2** (2026-12-01)
*Status*: current, except the header's `zoom Zx`: since the manual pass on
real terminals (2026-12-21) it names each mode's unit, `zoom 17 px`,
`zoom 4 half-cells` or `zoom 2 keys` (live-view.md).
- **Libraries**: `charm.land/bubbletea/v2` for the program (the architecture
  table's pick; v2 has a different import path and API from v1), and
  `golang.org/x/term` for the "is stdout a terminal" check. `lipgloss` is
  not used yet. All pure Go.
- **Packages**: `render` has the pure parts (view math, `Halfblock`,
  `ASCII`), `tui` has the bubbletea model, and `watch` is a plain command in
  `cli` (D35), not an op: it edits nothing. The model is tested through
  `Update` and `Frame`, not through the bytes bubbletea writes.
- **One read, one seam**: `watch` loads the document once with
  `Backend.Load` (no lock, so it never blocks a writer). A newer revision
  reaches the model as a `tui.DocMsg`; the fsnotify slice only has to send
  it. There is no polling and no reload key in the meantime.
- **`--mode`**: `auto`, `halfblock` and `ascii` work. `kitty` and `sixel` are
  `usage` errors ("not available yet", arg `mode`) until their renderers
  land; kitty is a later M3 slice, and sixel is not on the roadmap yet. No
  new error code. `auto` is halfblock, or ascii when `NO_COLOR` is set or
  `TERM` is `dumb`; there is no truecolor probe, since terminals that lack
  it are rare and the user can say `--mode ascii`. A stdout that is not a
  terminal is a `usage` error with a hint to use `show`.
- **What is drawn**: halfblock draws the composite of the target frame
  (what `export` writes). ascii draws the target cel's palette keys like
  `show` does (D55), transparent as `.`, without a background, so the two
  agree until M4 adds layers to the viewer.
- **View math**: the screen is a grid of units, a half-cell in halfblock
  (`cols x 2*rows`) and one key in ascii (`cols/KeyWidth x rows`). Zoom is an
  integer from 1 to 64, and a pixel covers zoom x zoom units. Auto-fit is the
  largest zoom at which the canvas fits, at least 1; a manual `+`/`-`
  switches it off and `f` (or `0`) turns it on again. A canvas that fits is
  centered and cannot be panned; a bigger one gets a viewport at the top
  left (X, Y) that is clamped so panning stops with the last row or column
  at the edge. `+`/`-` keep the center where it is. A pan key moves an eighth
  of what is on screen, at least one pixel. Only the visible window is
  encoded.
- **Checkerboard**: squares are 2x2 units (two columns by one cell row, which
  looks square), fixed on the screen and not on the canvas, in #999999 and
  #666666. `b` cycles checker, dark (#202020) and light (#eeeeee). A
  translucent pixel is blended over the background with the integer math of
  `Composite`, so the bytes are the same on every OS.
- **Halfblock cells**: `▀` with fg for the top and bg for the bottom half. A
  half that is outside the canvas (an odd height, or the margin around a
  small canvas) is left to the terminal: the bg is reset to the default, so
  nothing of the terminal's own background is painted over.
- **Color profile**: `tui.Run` passes `WithColorProfile(TrueColor)` in
  halfblock mode. Bubbletea otherwise detects the profile from `COLORTERM`
  and `NO_COLOR`, rounds the 24-bit colors to 256 where `COLORTERM` is unset
  (often over SSH and in tmux) and strips them under `NO_COLOR`, which blanks
  the canvas. ascii is the way to ask for no color, and `b` does nothing
  there (its help row leaves it out). The model tests do not cover the
  renderer's color handling; it was checked by running the binary in a pty
  with and without `COLORTERM` and `NO_COLOR`.
- **Chrome**: one header row (`name  WxH  rev N  zoom Zx  [at X,Y]  bg`,
  with `at X,Y` only while the canvas does not fit) and one row of key help.
- **Deferred**: the minimap and the palette/layers side panel from the
  mockup, with the stroke flash, caption bar and `g r o s L t` toggles that
  belong to later slices. `show --ansi` (cli.md) has no roadmap item; see
  open-questions.md.
*Why*: slice 1 is the part of the viewer that can be proved without a live
file: the encoders and the view math are pure, so they are golden-tested,
and the model keeps "a new document arrived" as one message so the watcher
slice adds a source, not a code path. Kitty and sixel stay errors rather than
silently falling back, so a user who asks for graphics is told they are not
there.

**D91: `show --ansi` is an M3 item, built on the halfblock encoder** (2026-12-01)
*Status*: current.
Settles the open question that D90 left about `show --ansi`.
- **When**: it stays marked `[M3]` in cli.md and gets its own roadmap item
  there, after the live-update slice. It is not moved to M5.
- **What**: it prints one frame of the document as halfblock text and exits,
  using `render.Halfblock`, the encoder `watch` uses. It draws the composite
  of the target frame (what `watch` and `export` show), and it works without
  a terminal, so an agent or a CI log can see color. It always writes
  truecolor: asking for `--ansi` is the request for color, so `NO_COLOR`
  does not strip it. Flags and the `--json` shape (a `--bg`, a zoom, how it
  combines with `--region`) are decided when it is built, and recorded then.
*Why*: it is a thin wrapper over code that exists and is golden-tested, it is
the only way to see the canvas in color without running the interactive
viewer, and cli.md already promises it for M3. Moving it to M5 would mean
changing a documented promise for no saving.

**D92: `watch` follows the document: fsnotify, the caption bar and the stroke flash** (2026-12-02)
*Status*: current.
- **Library**: `github.com/fsnotify/fsnotify` v1.9.0 (the architecture
  table's pick). Pure Go.
- **Watch the directory, not the file.** Writers replace the document by
  renaming a temp file over it (D32), which leaves a watch on the file
  itself pointing at the old inode. `tui.Follow` watches the document's
  directory and keeps only events for `x.pxo` and `x.pxo.log`; the lock, the
  temp files and other documents are ignored. A burst of events is debounced
  for 10 ms into one read. `watch` arms the watcher before it takes over the
  screen, so a watcher that can't start (no inotify watches left) is an `io`
  error with a hint, not a viewer that silently never updates. There is no
  polling fallback (see open-questions.md).
- **The document is written before its log entry** (`engine.commit`), so a
  read can see the new rev with a log that has not caught up. The two are
  read separately: the document shows at once, the log append is a second
  event, and the caption and flash follow with it. A log that can't be read
  keeps the old caption. The follower reads once as soon as it starts, since
  a change can land between the first load and the watch. A document that
  can't be read (after three tries 20 ms apart) shows `! <error>` in the
  caption bar until the next good read.
- **What flashes**: the pixels of every history entry newer than the last rev
  the viewer showed, from `undo.pixels`, in the shown frame. A `run` with step
  markers is one write that moves the rev by several, so all its steps flash,
  not only the last. The viewer's own first read flashes nothing. A rev that
  goes down (`new --force`, a rollback) is a reload: no flash, and a caption
  of a rev that is gone is dropped. A step that changes only the palette
  flashes nothing. The flash lasts 600 ms and ends on one timer message, so an
  idle viewer repaints nothing.
- **Flash look**: a flashed pixel is pulled halfway toward white, or toward
  black when it is light (luminance over 140), so it shows on any color,
  white included. `ascii` uses reverse video, which survives `NO_COLOR`
  (checked in a pty). `render.Halfblock` and `render.ASCII` take a `*Flash`
  (nil is empty).
- **Caption bar**: one more chrome row (`ChromeRows` is 3). Left:
  `author ▸ "message"`, or the first op (`rect 0,0,2,2 o (+1 more)`) when
  there is no message, or `undo of rev N`; `step N/N:` is added for a `run`
  of several steps (the entries of a `run` are appended together, so the
  viewer always sees the last). Right: `N px` (pixels in the entry's undo
  deltas) and the age. The age is counted from the entry's `ts`, which has
  whole seconds, so it reads `just now` under 2 s, then `9s ago`, `4m ago`,
  `2h ago`; a one-second heartbeat keeps it moving. A cut message ends in `…`.
  The mockup's `12ms ago` can't be shown from a log with second precision.
- **Seams**: `tui.Run(model, path, backend)` starts the follower and the
  program; `cli` passes the backend through `config.watch`. The model gets
  time only from its messages (`DocMsg.At`, the ticks), so tests are exact.
  `tui` now imports `pxofile` and `history`.
- **Measured**: about 15 ms from `Direct.Apply` to the message with its log
  entry (a `-race` test, which fails above 1 s so a slow CI does not flake),
  and about 31 ms from starting `pxo rect` to its caption on screen, with the
  built binary in a pty. The roadmap asks for 100 ms.
*Why*: slice 1 left one seam (`DocMsg`); this adds the source behind it and
the two things the live view is for, seeing where and being told what.

**D93: `show --ansi` flags and shape** (2026-12-02)
*Status*: current.
Records what D91 left open.
- **Flags**: `--ansi`, `--bg checker|dark|light` (default checker, like
  `watch`, so transparency shows) and `--zoom 1..8` (default 1: one column per
  pixel, two pixels per cell high, which is square). More than 8 would make
  rows hundreds of columns wide for little gain; use `export` for big images.
- **With the grid flags**: `--ansi` with `--grid`, `--rulers` or `--legend`
  is a `usage` error (arg `ansi`), as are `--bg` and `--zoom` without `--ansi`.
  A zoom outside 1..8 is a `usage` error (arg `zoom`).
- **With `--region`, `--full` and the crop**: the same area as the grid:
  `--region` draws that rect, a canvas over 64 px is cropped to its content
  unless `--full`. The area is copied out of the composite, so the checker
  is fixed on the screen, not the canvas, as in `watch` (D90).
- **No tiling**: the grid wraps into tiles of 128 columns (D55); an ANSI row
  is as wide as the area times the zoom.
- **Output**: one line per row of cells, each ending with a reset, and a
  trailing newline. `--json` is `{"ok":true,"origin":[x,y],"size":[w,h],
  "zoom":z,"ansi":[rows...]}`: the rows hold the escape sequences, which JSON
  writes as `\u001b`. `size` is in pixels.
- **A new package edge**: `ops` imports `render` (`render.Composite` and
  `render.ANSI`). `render` imports only `doc`, so there is no cycle;
  architecture.md says so. The alternative, a second compositing path in `ops`,
  would have let `show --ansi` and `watch` disagree.
*Why*: it stays a flag of the op that already shows the canvas, so the CLI,
batch scripts, schema and guide get it from the registry, and the bytes are
the ones `watch` writes for the same pixels (D91).

**D94: `watch` halfblock keeps pixel edges on cell edges** (2026-12-02)
*Status*: current.
Amends the view math of D90.
- **Why**: at an odd zoom, or with a canvas that starts on an odd unit, a
  pixel edge falls in the middle of a terminal cell. That cell is a `▀` whose
  top and bottom halves differ, and terminals draw a faint seam there (short
  ticks along the edges of shapes and the canvas).
- **What**: in halfblock the auto-fit zoom is rounded down to an even one
  when it is above 2 (`render.FitEven`), `+` and `-` step through 1, 2, 4,
  6, ... and the vertical start of a canvas that fits is a multiple of 2 units.
  Every cell then shows one pixel (or none) in both halves. ascii mode is
  unchanged: its unit is a whole key.
- **Uniform cells**: a cell whose two halves have one color is written as a
  space on that background, not a `▀`. Some fonts draw the half block a pixel
  or two past its cell, which paints short ticks over the neighboring row
  wherever the color changes; with no glyph there is nothing to overshoot.
  This changes the bytes of `watch` and `show --ansi` (D91, D93).
- **Not covered**: zoom 1 (a canvas too big to fit) cannot avoid mixed cells,
  nor can `show --ansi --zoom` with an odd zoom (D93) or a canvas with an odd
  height at zoom 1.

**D95: `watch --mode kitty` draws one image through Unicode placeholders; `auto` probes and falls back** (2026-12-06)
*Status*: current, except that inside tmux `--mode kitty` no longer trusts
the user blindly: the manual pass on real terminals (2026-12-21) found a
blank canvas when `allow-passthrough` is off, so it now asks tmux and falls
back to halfblock with a note (live-view.md).
Builds the kitty item of M3 on D74. `render.Kitty*` is pure, `tui` has the
probe and the uploads, `cli` picks the mode.
- **Why placeholders**: bubbletea v2 draws through a cell-diffing screen, so
  an image placed with cursor movement would be mangled or overwritten by the
  next frame, and writing around bubbletea breaks its cursor tracking. The
  image is uploaded once as a *virtual placement* (`a=T,U=1`, with `c` and `r`
  in cells) and the text layer holds a grid of `U+10EEEE` cells, each with a
  row and a column diacritic and the image id as its 24-bit foreground color.
  To the cell renderer they are ordinary width-1 cells (checked: ultraviolet
  keeps the combining marks and the color), so diffing, the header, the caption
  bar and resizes need no special case. The id (`0x505850`) is above 255 so it is
  not read as a palette color, and the color profile is forced to truecolor in
  every mode but ascii, or the id would be rounded.
- **The image**: the screen unit is one real pixel (cells x the cell size in
  pixels, from `CSI 16 t`, or 8x16 until the terminal answers), so zoom is a
  whole number of screen pixels per canvas pixel, steps by one, and edges are
  sharp at any zoom: no scaling is left to the terminal, which may filter it.
  The raster uses the same colors as halfblock (`pixelOver`), with the same
  checker squares and the stroke flash, and covers only the cells the canvas
  touches; the rest is transparent and the rest of the screen is the
  terminal's. It is zlib-compressed (`o=z`) and sent in 4096-character
  chunks. At most 297 columns or rows (the diacritic table) are drawn.
- **Updates**: re-sending the id replaces the image and its placement, so the
  placeholders stay put. The model keeps a hash of the pixels and the size of
  the image (in cells and in pixels) that the terminal holds and uploads only
  when it changes, so a
  heartbeat, a repeated document and a window resize that only moves the
  canvas send nothing (the placeholders move; the image does not). Uploads go
  out with `tea.Raw`; two uploads in one batch have no guaranteed order, but
  each takes a rasterization, so they are far enough apart in practice.
- **Measured**: a change to a 64x64 document fitted in a 200x50 cell window of
  10x20 pixel cells (a 960x960 image) takes about 21 ms from the message to
  the upload command (rasterize, hash, zlib, base64; i5-11400H), against the
  100 ms the roadmap asks for. Not cached, since it is well under budget.
- **Detection (`--mode auto`)**: `NO_COLOR` or `TERM=dumb` is ascii; `TMUX` is
  halfblock with no query (D74); otherwise the viewer starts in halfblock and
  `Init` sends, in one write, XTVERSION, a 1x1 graphics query
  (`i=31,a=q`), `CSI 16 t` and, last, DA1. Terminals answer in order, so the
  DA1 reply says the others are done: it switches to kitty only if the
  graphics query was answered `OK` **and** the terminal's name starts with
  `kitty` or `ghostty`, or the environment says so (`TERM` is `xterm-kitty` or
  `xterm-ghostty`, `KITTY_WINDOW_ID` is set, or `TERM_PROGRAM` is `ghostty`).
  Detection runs inside the program, never as a read of stdin before it,
  because a blocked reader would steal keys from bubbletea. The fallback is
  the halfblock the viewer was already in; there is no second code path.
- **Why the name check**: WezTerm and Konsole answer the graphics query but do
  not show placeholders, so a bare `OK` would give them a blank canvas. They
  get halfblock under `auto`; `--mode kitty` forces it for anyone who knows
  better (open-questions.md).
- **`--mode kitty`** skips the probe and trusts the user, asking only for the
  cell size. A terminal that can't do it shows blanks, which is what was
  asked for. In tmux it wraps every upload and the delete in tmux's
  passthrough (`allow-passthrough on`); the placeholders are text, so they
  are the one kind of kitty image that survives tmux at all. This is
  best effort and not covered by a test against a real tmux.
- **Cleanup**: the image is deleted (`a=d,d=I`) when the user quits, while
  the alt screen is still up, and again by `tui.Run` after the program ends
  for any reason, so no stale image stays behind (D74's reason).
- **Not done**: sixel stays a `usage` error (not on the roadmap), the `g`
  pixel grid toggle, and a check against a real kitty or Ghostty: there is
  no display in the build environment. The tests drive the model with
  synthetic replies, the encoders are golden-tested, and the built binary was
  run in a pty against a script that answers like kitty (queries sent, one
  upload, placeholders drawn, image deleted on quit, nothing sent in tmux).
  The M3 done-when stays open for the real kitty run.
*Consequences*: `render` gets `kitty.go`; `tui` gets the `Kitty` mode,
`Graphics`, and a direct dependency on `ultraviolet` for the reply events;
`halfblock.go`'s pixel math moved into `pixelOver`, with the same bytes.

**D96: The published reference is generated from the op registry, as `pxo docs --markdown`** (2026-12-06)
*Status*: current. Built in M8 with a directory argument (D160).
Settles the open question on published reference docs and `llms.txt`.
- **What**: `pxo docs --markdown` writes one page per op, an index and an
  `llms.txt`, from the same specs as `schema` and `guide`. CI publishes it with
  GitHub Pages, and a test regenerates it and fails on any difference, so the
  published pages cannot drift from the code.
- **Later, not now**: a rendered site and an example gallery (built from the
  golden transcripts and `export png`) are added on top of these pages once M4
  has `export png`. They change nothing in the generator.
*Why*: the generator has to share its source with `guide`, which is built in
M8, so that is the only part to settle early. A site is cosmetic.
*Consequences*: M8 gets a roadmap item for the generator and the drift test.

**D97: `watch --poll <interval>` is a safety net for file systems without events** (2026-12-06)
*Status*: current.
Settles the open question on `watch` and file systems without change events.
- **What**: `--poll` takes a duration (for example `2s`) and makes the viewer
  re-read the document and its log on that timer, in addition to `fsnotify`. It
  is off by default, so the common case does no extra reads. The re-read is the
  one the follower already does when it starts, and an unchanged rev changes
  nothing on screen.
- **Documented**: `watch --help` and live-view.md say that network and
  container mounts may deliver no events and that `--poll` is the fix.
*Why*: a viewer that starts fine and never updates looks like an agent that is
not drawing, which is worse than a flag. A default poll would cost every user
reads that almost none need.
*Consequences*: an M3 roadmap item. D92's "there is no polling fallback" now
reads "no polling unless asked".

**D98: WezTerm and Konsole stay on halfblock under `auto`** (2026-12-06)
*Status*: current.
Settles the open question on a second kitty path (D95).
- **What**: for 0.1 there is no cursor-positioned image path. `--mode auto`
  keeps these terminals on halfblock, which shows square pixels and works
  everywhere. `--mode kitty` still forces graphics for anyone who wants to try.
- **Revisit** only when someone using one of those terminals asks for it.
*Why*: such a path would draw outside the cell renderer and clear its images by
hand on every redraw, which is the stale-image failure D74 avoids, and it would
double what has to be checked in a real terminal.

**D99: The viewer's `u` and `U` undo anyone's work, as author `viewer`, and never force** (2026-12-06)
*Status*: current.
Settles whose history the viewer undoes, and who it writes as.
- **Keys**: `u` undoes one transaction and `U` (also reported as `shift+u`)
  redoes one. Both are on unless `watch --read-only` is given, and the help
  row only lists them when they are on. Only one runs at a time: a key
  pressed while an undo is in flight is ignored, so a held key can't queue
  many.
- **Undo is `--any`** (D20, D50). The person watching is taking back what the
  agent drew, and per-author undo would find nothing under the viewer's own
  name. One press reverts a whole transaction, so a `run` comes back as one.
  **Redo is not `--any`**: it pops the redo stack of the author that undid,
  which is the viewer, so `U` brings back what `u` took away, even after the
  agent has drawn something else, unless that later work overlaps it (then
  it is an `undo_conflict`, as for `pxo redo`).
- **Author is the fixed name `viewer`**, not `PIXOPHER_AUTHOR`: a shell may
  have that set to the agent's name, and the viewer's entries must not be
  taken for the agent's. It shows in the caption bar and `log`.
- **No force.** An `undo_conflict` is shown with its hint for 3 seconds, and
  nothing is written. `pxo undo --force` in another pane is the way past it.
  A silent force from a single key could overwrite an agent's later work.
- **The result is not applied by the viewer.** The follower sees the file
  change (D92) and sends the usual message, so an undo flashes the reverted
  pixels and updates the caption like any other writer. Only a failure,
  which writes nothing and so sends no message, needs a status of its own.
- **Docs**: live-view.md said both viewers were "read-only by default" and
  also that `u`/`U` are on by default. It now says they write nothing except
  an undo or redo the human asks for.

*Why*: undo is the one thing a person watching wants to do right away when
the agent draws something wrong, and the engine already makes it safe.

*Consequences*: `tui.Model` is read-only unless given an `Undoer`
(`WithUndo`); the engine and `history` are unchanged.

**D100: `watch --poll` takes 100ms to 1m, and a poll tick reads like an event** (2026-12-07)
*Status*: current.
Builds on D97.
- **Range**: `--poll` is a Go duration from `100ms` to `1m`, or `0` for off
  (the same as leaving it out). Anything else, a negative value included, is
  a `usage` error with `arg: "poll"` and a hint, as `--pace` does (D63). It
  is checked before the document is opened.
- **A tick is an event**: it starts the same 10 ms debounce, so a tick that
  lands in a burst of file events costs no extra read, and the read is the
  one D92 describes (three tries, then `! <error>` in the caption bar).
- **The watcher is still required.** With `--poll`, a directory that can't be
  watched is still the `io` error of D92; the poll adds reads, it does not
  replace the watch.
- **The model carries the interval** (`tui.Model.WithPoll`), as it carries
  the undoer (D99), and `tui.Run` hands it to the follower.

*Why*: below about 100 ms the reads cost more than they show, and the only
reason to poll is a mount where a second of lag is fine. Above a minute the
view looks stuck again, which is what `--poll` is there to fix.

*Consequences*: an unchanged rev arriving every tick must leave the screen
alone. `arrive` already keeps a manual zoom and pan, flashes only revs newer
than the last one shown, and kitty mode uploads only a changed image.
`TestAnUnchangedRevChangesNothing` holds the first two for a fresh read, and
`TestKittyUploadsOnlyWhatChanged` the third.

**D101: Release archives hold both binaries, stamped with the tag and the commit date** (2026-12-08)
*Status*: partly overtaken by D174 (archives hold completion scripts, and a release also publishes packages); and by D96: "nothing else publishes" holds for releases; the GitHub Pages job of D96 has its own workflow.
Builds on D15, D21 and D73.
- **Builds**: `.goreleaser.yaml` builds `cmd/pixopher` and `cmd/pxo` for
  linux, darwin and windows on amd64 and arm64, with `CGO_ENABLED=0` and
  `-trimpath`. Each archive (`tar.gz`, `zip` on Windows) holds both
  binaries plus `LICENSE` and `README.md`, with a sha256 checksums file.
- **Version stamp**: `main.version` is the tag with its leading `v`
  (`v0.1.0`), as `go install ...@v0.1.0` reports through the build info
  fallback, not goreleaser's default `.Version` without the `v`.
  `main.date` is the commit date, not the build time, and file times are set
  to the commit time, so rebuilding a tag gives the same binaries.
- **Workflow**: `.github/workflows/release.yml` runs on a `v*` tag push,
  runs the tests, then `goreleaser release --clean`. Nothing else publishes.
- **No shell completion files in the archives.** The `pxo` completion
  question moves to the M11 packages, which are what install completions.
  `pixopher completion <shell>` works from an archive as before.

*Why*: two real binaries, not a symlink, because zip archives and Windows
have no portable symlink, and D73 already keeps the two mains identical.
Matching the `go install` version format means `version` output doesn't
depend on how the binary was installed. A tarball doesn't install anything,
so completion files in it would only be copied by hand.

*Consequences*: Homebrew, nfpm and Docker stay in M11. The config was not
run through `goreleaser check` when it landed; run `goreleaser check` and
`goreleaser release --snapshot --clean` before tagging 0.1.

**D102: The Windows rename retry waits 1s in eight steps, for every atomic write** (2026-12-08)
*Status*: current.
Fills in the rename half of D75.
- **Errors**: only `ERROR_ACCESS_DENIED` and `ERROR_SHARING_VIOLATION`
  from the final rename are retried, and only on Windows. Every other error,
  and every error on other OSes, fails at once with `io` as before.
- **Schedule**: a fixed table of waits, 10, 20, 40, 80, 150, 200, 250 and
  250 ms, so at most nine attempts over one second. If the last attempt
  fails, the write fails with `io` and the temp file is removed.
- **Scope**: the retry sits in the engine's one atomic write, so it covers
  document saves, `new`, exports and the current-file pointer alike.
  Document saves and `new` retry under the document lock; exports and the
  pointer take no lock, so their retry holds nothing up.
- **Message**: a write that gives up on a sharing violation says
  "another process has it open", the same text on every system locale.

*Why*: a fixed table, not a deadline, lets the tests count attempts without
a clock. One second is half the 2s default lock timeout, so a second writer
waiting on the lock while the first one retries still gets in. Image viewers
holding an export open are as common as scanners holding a document.

*Consequences*: a retried save holds the document lock up to one second
longer. The Windows tests that hold a file open run only in CI.

**D103: Doc media are recorded from real terminals by a script, checked in, and refreshed by hand** (2026-12-09)
*Status*: current.
Closes the last M3 item.
- **Source**: `docs/media/record.sh` builds `pxo`, draws the M2 test
  character from `internal/cli/testdata/character` into a scratch document,
  and grabs the windows of a real alacritty (halfblock, under tmux, shell on
  the left and `watch` on the right) and a real kitty (graphics) with
  ImageMagick's `import`. The GIF is the keyframes (typed, flash, settled)
  joined by ffmpeg with one palette.
- **Isolation**: terminals, tmux and bash run with no user config, so no
  prompt, host name or path shows. Input goes through a private tmux server,
  never to a window of the user's.
- **Kitty**: `watch --mode kitty` needs Unicode placeholders, which kitty
  has from 0.28. The script skips the kitty shot on an older kitty, and
  `$KITTY` points it at a newer binary. The committed kitty shot is from
  kitty 0.51.1.
- **Not CI**: the images are screenshots of a desktop, so they are not
  byte-reproducible, and the determinism rule covers command output, not
  docs. Rerun the script by hand when the viewer's look changes.

*Why*: a script keeps the pictures honest and cheap to refresh, and a
screenshot of the real thing is what the 0.1 README needs.

*Consequences*: the distro kitty here is 0.21.2, which draws the
placeholder image as bare lines, so the shot needs a newer kitty from the
official installer. The other checks in "Kitty checks on a real terminal"
stay open.

**D104: The active layer, and the layer group works by restacking cels** (2026-12-09)
*Status*: partly overtaken by D106: the linked-cel refusal.
First slice of M4. It supersedes the "until M4" parts of D55 and D62: the
default target is the active layer and frame 0 (the active frame comes
with the frame group).
- **Storage**: `[meta] active_layer = "<name>"`, by name, so reordering
  can't point it at another layer. The bottom layer is the default and is
  not written, and the model stores it as an empty name, so a state has one
  form and an equal header means an equal state (the undo checks compare
  headers). `ops.Target` reads it, so drawing, `show`, `get`, `stats`,
  `export` and the viewers (the ASCII viewer shows the active layer's
  cel; the other modes show the composite) follow `layer use`. A file whose
  `active_layer` is no layer is `parse_error`. It is additive, so the format
  stays `pixopher = 1`.
- **`info`**: each layer has `"active": true|false` (D52 kept room for
  it). The text form marks `(active)` only with more than one layer, so
  single-layer documents print as before.
- **Ops**: `layer add|rm|rename|mv|dup|use|hide|show|lock|unlock|opacity|
  blend`, in the group `layers`. `<layer>` is a name or index. `use`, the
  property ops and `rename` change the header only. `add` leaves the active
  layer alone, `dup` puts the copy just above the original with its
  settings and the name `<layer>_copy` (then `_copy2`, ...) unless given,
  and `rm` of the active layer makes the layer below it active (the new bottom layer, when it was the bottom one).
- **Restacking** (`rm`, `mv`, `dup`, `add --below/--above`) renumbers the
  cels. It is done with pixel writes through `Ctx.SetAt` for every pixel
  that differs, plus the header change, so the log format is unchanged and
  undo uses the same deltas as any step. The log is larger for these
  steps, in proportion to the pixels that move. `ctx.Layer` (set by `layer
  use` or `@set`) and the active layer follow their layer, so the next
  line of a script still draws where it did.
- **Undo**: the layer bounds check of `history` counts the layers of the
  step's header snapshots, not only the current ones, since undoing a `rm`
  writes pixels to a layer the document doesn't have yet. After a step the
  cels of layers or frames the document no longer has are dropped
  (`Doc.TrimCels`), so the empty cels an inverse write leaves don't make the
  document invalid. Pixel deltas carry layer indices, and plain undo skips
  other authors' later steps, so `history` also checks that the layers are
  the ones the deltas index, as a conflict `--force` can't override (D49
  check 1). A step that changed the layers expects its own result: the
  layers after it for an undo, before it for a redo. Any other step expects
  the layers as the first later layer-changing step recorded them as its
  before state, or the current ones when there is none. So a later
  `layer mv`, `rm`, `add`, `dup` or `rename` by anyone blocks undoing an
  earlier pixel step until that later step is undone.
- **Linked cels**: a restack that would move, copy or overwrite a linked cel
  fails with `in_use`, because the link state is in neither the header
  nor the pixel deltas, so undo couldn't bring it back. Slice 3 (linked
  cels) lifts this by putting links into the undo record.
- **Lock** guards pixels only. `rm` of a locked layer is `layer_locked`
  (it would delete pixels); rename, mv, opacity, blend, hide and dup of it
  are allowed.
- **Errors**: taken name `already_exists` (arg `name` or `to`), the last
  layer `in_use`, `mv` to an index off the stack `out_of_bounds` (arg
  `index`), a bad opacity `usage`. A property set to the value it has
  changes nothing and writes no entry (D32).
- **Blend modes** are stored (`normal`, `multiply`, `add`, `screen`) and
  checked as an enum, but `render` still draws every layer as normal until
  the compositing slice (D58).
*Why*: restacking through pixel deltas reuses the log, the undo checks and
the conflict reports as they are, which the other ways (a cel table in the
log, whole-document snapshots) would not. Refusing linked cels keeps that
honest until links are in the record.
*Consequences*: the M4 slices are: 1 active layer and the layer group (this
one), 2 frames, active frame, tags, `--layer` and `--frame` flags on
mutating ops, 3 linked cels, `layer merge`, `flatten`, 4 `--layer` and
`--composite` for `show`, `get`, `stats` and `fill --sample`, 5 blend modes
in `render`, 6 `watch` solo, playback and onion skin, 7 exports and path
placeholders.
Known costs: `active_layer` is part of the header that undo compares as a
whole, so another author's `layer use` makes undoing an earlier header step
(`layer opacity`, `region set`, ...) a forceable conflict, and `--force`
would revert their `layer use` too. Restacking logs every pixel that moves,
which on a 1024x1024 document with several full layers is millions of
deltas; keep it in mind for the D79 benchmark.

**D105: Frames, tags and the target flags** (2026-12-09)
*Status*: partly overtaken by D106: the linked-cel refusal; D170 extends which
steps count as frame steps.
Second slice of M4.
- **Active frame**: `[meta] active_frame = <index>`, omitted at 0. `ops.Target`
  returns the active layer and frame. A value outside the frames is
  `parse_error`.
- **Ops**: `frame add|rm|mv|use|duration` and `tag add|rm|list`. A frame is an
  index or `tag:<name>` (the first frame of the tag), also in `@set
  frame=`. `frame add` puts the frame after `--after` (default the last)
  and `--dup` copies its pixels, duration and anchors; the active layer and
  frame don't change. Durations are 1..60000 ms (`usage` outside).
- **Restacking frames** works like layers (D104), with the same cel mover
  (`Ctx.moveCels`), and the same `in_use` for linked cels (superseded by D106:
  restacks give linked cels their own pixels). The active frame
  and a script's target frame follow their frame, or fall back to the frame
  before a removed one. `frame rm` is `layer_locked` when a locked layer has
  pixels in the frame, and `in_use` for the last frame.
- **Tags** cover the new positions of the frames they covered, from the first
  to the last, so a frame added inside a tag joins it, one added next to it
  doesn't, a `mv` can widen a tag over the frames in between, and a tag
  whose frames are all removed goes. `tag add <name> <from>-<to>` (or one
  number) takes `--dir forward|reverse|pingpong`; a taken name is
  `already_exists`, `from > to` or a malformed range `usage`, a range past
  the last frame `unknown_frame`. Unknown tags are `unknown_frame` (they
  stand for a frame), also for `tag rm`. Tags keep the order they were added in.
- **`--layer` and `--frame`** are added by the registry to every op that takes
  `--mask`, the ops that write the target cel, and choose the cel for that
  call only. They are in the logged line, so entries replay on their own.
- **Undo**: pixel deltas carry frame indices, and frames have no names to
  compare as layers do (D104), so `history` refuses, with a conflict
  `--force` can't override, to undo a step while a later normal entry in
  effect (not undone since) has a `frame add`, `rm` or `mv` line. The frame
  bounds check counts the frames of the step's header snapshots too.
- **`info`**: frames get `"active"`, and `tags` lists name, from, to and
  direction. The text form adds `, active N` with several frames and a
  `tags` line when there are tags.
*Why*: the same restack path keeps the log format and undo as they are.
*Consequences*: blocking undo by log lines is conservative: an unrelated
later frame step by anyone holds back earlier pixel steps until it is undone.

**D106: Linked cels, and undoing link changes** (2026-12-09)
*Status*: current.
Third slice of M4. It supersedes the linked-cel refusal in D104 and D105.
- **Ops**: `cel link <layer> <frames> <from>` and `cel unlink <layer>
  <frames>`; `<frames>` is a frame, a range `a-b` or `all`. A link is made
  to the cel that holds the pixels, never to another link. `cel link` needs
  pixels in `<from>` (`usage`), refuses a locked layer, and refuses to turn
  a frame into a link while other frames still show its pixels (`in_use`),
  unless they are linked in the same call. It empties the cels it
  replaces through ordinary pixel writes, so they are in the record. Linking
  what is already linked, and unlinking an unlinked cel, change nothing.
- **Writes through a link** go to the cel it points at, and are recorded
  there (`Ctx.SetAt`), so a draw on frame 2 of a linked layer shows in every
  linked frame, and the log and the conflict checks see one cel.
- **Undo record**: a change has `Links`, deltas `[layer, frame, before,
  after]` with -1 for "not linked", in the log as `undo.links` (left out when
  empty, so old entries read as before). A step applies the links it takes
  away before its pixels and the links it makes after them, in both
  directions, so a pixel is never written through a link by mistake. Undo
  and redo check that the cels are linked as the step left them, as a
  conflict `--force` can't override.
- **Restacks** (layer and frame add, rm, mv, dup) no longer refuse linked
  cels: a linked cel that moves, or whose pixels are in a frame that moves, first
  gets pixels of its own (recorded), so the picture stays the same, and
  undo brings the links back. A moved layer's links are lost this way until
  they are made again; that is the price of not remapping links.
- **`layer merge <upper> [--into <lower>]`** (the doc said `[into <lower>]`;
  a flag keeps one spelling for each thing, D34) paints the upper layer's
  pixels on the lower (the one just below by default), frame by frame, over
  its pixels, and removes the upper layer. The upper layer must be visible,
  opacity 255 and `normal` (`usage`): any other would need colors the palette
  doesn't have. Neither layer may be locked (`layer_locked`), and the bottom
  layer needs `--into` (`usage`). Cels of the lower layer that share pixels
  with the frame being painted get their own first.
- **`layer flatten`** moves to slice 5: baking translucent and blended
  layers into palette colors needs the compositing.
*Why*: link deltas next to pixel deltas keep the log additive, and "give it
pixels, then move it" keeps every restack on the one path.

**D107: Blend modes in `render`, and `layer flatten`** (2026-12-09)
*Status*: current.
Fifth slice of M4 (built before the fourth, which shows composites). It
replaces the "drawn as normal, with a warning" of D58: `render.Composite`
returns only the image, and `export` has no blend warning.
- **Math**: with the backdrop pixel (color b, alpha ab) and a layer pixel
  (color s, alpha sa = pixel alpha x layer opacity), the layer is drawn
  source-over at sa with the color `(1-ab)*s + ab*B(b, s)` per channel, where
  B is `normal` s, `multiply` b*s, `screen` b+s-b*s and `add` min(1, b+s).
  Over nothing every mode gives s. All integer, rounded to nearest, so the
  bytes are the same everywhere. A hidden layer, or one with opacity 0, is
  not drawn.
- **API**: `render.CompositeWith(d, frame, Options{Layers, IncludeHidden})`
  draws only some layers, or hidden ones too, for `--layer`, solo and
  export; `Composite` is the default.
- **`layer flatten`** paints each frame's composite on the bottom layer, which
  keeps its name and gets the default settings, and removes the others.
  Hidden layers are dropped. A pixel keeps its palette entry when the
  composite has that entry's exact color, else the first entry with the exact
  color is used (D57), else an auto entry (`auto_<hex>`, as for a raw hex
  color) is added; a full palette is `palette_full`. Cels the bottom layer
  shares with other frames get their own pixels first. Any locked layer is
  `layer_locked`.
*Why*: the textbook formula, so the result matches what other editors show
for the same layers, and "composite colors become auto entries" is how raw
colors already enter a palette.

**D108: `--layer`, `--composite` and `--frame` on observation, `fill --sample`** (2026-12-09)
*Status*: current.
Fourth slice of M4; it finishes D55 and D57.
- `show`, `get` and `stats` take `--layer` (a layer's own cel, hidden or not),
  `--composite` (the visible layers, as `export` draws them) and `--frame`.
  They read the target layer and frame without them. `--layer` with
  `--composite` is `usage`. These are not the mask flags of mutating ops, so
  they never change the stored active layer or frame.
- A composite pixel is mapped to the first palette entry with exactly its
  color; any other opaque or translucent color is *blended*: `+` repeated
  key-width times in `show`, no key or name in `get`, and a `blended` count in
  `stats` (part of `filled`, kept out of `colors`; omitted when 0). The
  `show` legend lists `+` as `blended` without a color.
- `show --ansi --layer` draws that layer alone, over the chosen background.
- `fill --sample composite` floods over the composite's colors, with blended
  pixels as one more color (the seed is never "already the paint color" in
  this mode). Only the target layer is written. `--sample layer` is the
  default and the old behavior.
*Why*: the layer-only default keeps every old transcript stable, and
reading the composite is what a fill needs to cover shapes made of several
layers.

**D109: Viewer settings and animation in `watch`** (2026-12-09)
*Status*: current.
Sixth slice of M4.
- **Stored settings**: `[meta]` gets `solo_layer` (a layer name), `onion_before`
  and `onion_after` (0..8). Ops `layer solo <layer>`, `layer unsolo` and `onion
  on|off [--before n] [--after n]` set them (`on` defaults to 1 and 1, and not
  both 0). They are header-only steps, so they undo like the active layer
  does, and another author changing one is a forceable header conflict for
  an older step (D104). A rename of the soloed layer carries the setting,
  and removing the layer (also by merge or flatten) clears it. Nothing but
  `watch` reads them: `render`, `export` and the observation ops ignore them.
- **Onion skin** is `render.Onion`: each neighbor frame's composite becomes
  one tint (red before, blue after) at 110/255 of its pixel alpha for the
  adjacent frame and 1/n of that n frames away, farthest first, with the
  shown frame drawn on top. Frames past the ends are skipped; nothing wraps.
- **Viewer keys** `space`, `o` and `L` (see live-view.md) change only the
  viewer. The viewer starts from the document's settings and takes the
  document's value again whenever that value changes between two reads.
- **Playback** runs in the viewer, never writes, and ignores the stored
  active frame while it runs. Each frame lasts its `duration_ms`. It plays
  the first tag that holds the active frame in its direction (pingpong goes
  up and back without repeating the end frames), and with no such tag all
  frames forward. It stops when a read of the document no longer has the
  frames it plays. Playback draws no onion skin.
*Why*: settings stored in the document are shared the way "which layer is
active" is, and keeping the keys viewer-only keeps `u`/`U` the only write
from the viewer (D99).

**D110: Animation export, sheets, SVG, JSON and path templates** (2026-12-09)
*Status*: partly overtaken by D179 (the keys of the JSON export), D165 (`--bg`, JPEG, WebP and ICO are built) and
D166 (`--sheet` takes WebP too).
Seventh slice of M4; `export` stays a plain command (D58) and grows these.
- **Choosing what to export**: `--frame n|tag:name`, `--tag name` or
  `--all-frames` (at most one: `usage`). With none, a single image (png,
  svg) is the active frame, and gif, json and sheets are every frame.
  `--layer`, `--composite` (the default) or `--each-layer` (at most one),
  with `--include-hidden`; a layer named with `--layer` is drawn even when
  hidden, `--each-layer` skips hidden layers unless `--include-hidden`. The
  picture of a frame is `render.CompositeWith`, so blend modes apply (D107).
- **Files and placeholders**: png and svg write one file per frame and view;
  gif, json and sheets one per view. The path may hold `{name}`, `{frame}`,
  `{tag}`, `{layer}`, `{variant}` and `{scale}`: `{frame}` is the index in a
  one-frame file and `all` in a file that holds several, `{tag}` is `all`
  without `--tag`, `{layer}` is `composite` without a layer flag, `{variant}`
  is `default` until variants exist. An unknown word in braces is `usage`; two
  files with one path is `usage` and nothing is written. Directories are
  created, files replaced atomically.
- **Several documents**: `--out <template>` plus any number of `.pxo`
  arguments exports each with the template; without it, the old
  `export [doc] <out>` form.
- **GIF** (`export.GIF`): index 0 is transparent and the other colors follow in
  order of first use; at most 255 of them, else `too_large`. A pixel is
  clear below alpha 128 and opaque from 128 (a warning counts the pixels that
  had alpha 1-254 in the art, not the upscaled copy). Delays are `(ms+5)/10`
  centiseconds, at least 1, and a warning lists each frame whose duration
  changed. Frames dispose to the background. `--loop n` plays n times, 0
  forever. `--tag` plays the tag's `Sequence()`, so a pingpong tag goes
  there and back.
- **Sheets**: `--sheet grid|row|col` on png lays the frames out in document
  order with no padding (`--cols`, default the frame count, at most 8).
  `--atlas <path>` writes JSON: pixopher's own (`image`, `size`,
  `frame_size`, `scale`, `frames` with `index`, `rect`, `duration_ms` and
  frame-local scaled `anchors`, and `tags` as positions in `frames`), or
  Aseprite's hash or array layout with `--atlas-format aseprite` or
  `aseprite-array` (frame names `<name> <index>.aseprite`). Tags with a frame
  that is not on the sheet are left out.
- **SVG** (`export.SVG`): one `<g fill>` per color, in order of first use, with
  `<rect>`s from a greedy merge: a run of one color in a row grows down while
  the next row has the same run. `viewBox` is in art pixels, width and
  height are times `--scale`, `shape-rendering="crispEdges"`. Alpha is
  `fill-opacity`. `--css-vars` puts the palette colors in a `<style>`
  `:root` block as `--<entry name>` and fills with `var(...)`.
- **JSON** (`export.Dump`): `w`, `h`, `durations_ms` and `frames[frame][row][col]`
  as `#rrggbb[aa]`, transparent as `#00000000`, one row per line.
- **Not built**: `--bg`, `--crop`, `--padding`, `--size`, `--variant(s)`,
  `packed` sheets, JPEG, WebP, ICO (M9).
*Why*: every format here is a few hundred lines of pure Go, and the options
that make one file per thing say so in the path, so a script never has to
guess which file is which.

**D111: Lint runner, `lint_failed`, and the first rules** (2026-12-09)
*Status*: current.
First slice of M5. The roadmap's M5 bullets became seven slices: lint
runner and first rules, lint thresholds and style rules, `--fix` and
alpha/symmetry rules, the other rules, `diff`, `look`, `look --critique`.
- **Package**: `internal/lint` reads `doc` only. `ops/lint.go` computes the
  pixels (the composite by default, as docs/lint.md says; `--layer` reads one
  cel) with `readView`, and passes them with `lint.Blended` for composite
  colors that are no palette entry. A rule skips pixels it can't compare.
- **Output**: lint.md promised a bare JSON array, but every observer prints
  an object (D52). It is `{"ok","frame","layer"?,"findings","counts"}`.
  Findings are ordered by severity, rule, y, x (no position first). The
  `fix` field waits for `--fix`. `--rule` is a comma-separated list, not a
  repeated flag, because flags are single-valued in the op specs.
- **Exit 5**: `--fail-on` has no default. When a finding is that serious
  the op returns the error `lint_failed` (exit 5, a new code, minor change)
  with the report as `details`. The output contract says an error prints
  nothing on stdout, and an agent still needs the findings, so the
  human form is the one exception: findings on stdout, then the one-line
  error on stderr. `--json` prints only the envelope. The contract test
  allows exactly that.
- **Scope**: the palette rules read the whole document (all layers, hidden
  ones, all frames and parts), so `--fix` can't delete a color that is used
  somewhere the view doesn't show. `orphan-pixel` reads the linted pixels.
- **Semantics**: `orphan-pixel` needs a full ring of eight on-canvas
  opaque neighbors of one other color. `unused-color` is one finding listing
  six names, not one per entry, because a fresh document has fifteen unused
  colors and agents treat each line as work. A rule named by `--rule` runs
  even when `[lint] disable` lists it.
- **Left out**: `--region` and `--all-frames` (slice 3), per-rule thresholds
  (slice 2). The off-palette hint doesn't mention `palette tidy`, which
  isn't built.
*Why*: see each point. Lint is advice, so the defaults avoid noise.

**D112: Lint thresholds, ΔE, and the four style rules** (2026-12-09)
*Status*: partly overtaken by D77, D113, D143 and D162: `max_colors` and `frame_jitter_px` are `[lint]` keys too, and `lint config` and `allow_alpha` are built.
Second slice of M5. It records the numbers D77 asked for.
- **Config keys** in `[lint]`, one per threshold and nothing else:
  `near_duplicate_delta_e` (default 3), `low_contrast_delta_e` (default 8)
  and `jaggy_tolerance` (default 1). A missing key or 0 means the default
  (`lint.Default*`, exported so that `ramp gen`, when built, can reuse the ramp one), and the
  writer omits a 0, so a document that sets none is unchanged and
  `pixopher = 1` stays. They are validated on read and write: ΔE in 0..100,
  tolerance an integer in 0..64. There is no op that sets them yet; they are
  edited by hand (open-questions.md).
- **ΔE** is the OKLab distance times 100 (`color.DeltaE`), so black to white
  is 100 and about 2 is just visible. Measured ΔE in messages is printed
  with `%.2f`, which keeps the bytes the same on every platform even where
  the float math differs in the last bits. The defaults were picked from the
  built-in palettes: the closest pair in `default` is 5.1 apart and its
  closest ramp neighbors are 12.9, so a built-in palette gives no finding
  (a test checks this for every built-in). 3 for duplicates is a little above
  the least visible difference; 8 for ramp steps is where two shades stop
  reading as two.
- **near-duplicate-color** looks at used colors only, so a fresh document's
  untouched palette is silent, and it needs equal alpha. It reports a pair
  that is also a ramp's neighbors a second time as low-contrast-ramp: the
  rules stay independent, so `disable`-ing one can't hide a problem the
  other would have shown. Its hint is `palette set` for a ramp step,
  because `palette rm` refuses a ramp step.
- **doubled-line** ports D69's predicate to pixels. The roadmap's "2-px-thick
  spots" are the same L-corner, so there is no second test. Two things
  were added to the predicate, found by running it on box outlines and T
  junctions: the pixel must have exactly the two arms (a T junction would
  disconnect if the pixel went), and a corner whose two arms both run on
  straight for two more pixels is a deliberate right angle and is kept (D67
  keeps those in `polyline`). A pixel near a blended color is skipped.
- **jaggy-line** measures steps along thin, walkable lines and flags a
  step that is shorter than both neighbors by more than the tolerance, or
  longer than both. Bresenham's own lines differ by at most one, so every
  `line` passes at tolerance 1, and so do `rect`, `ellipse` and `circle`
  outlines (`TestOwnShapesPassTheLineRules` covers many sizes). The more
  literal reading "every adjacent pair differs by at most the tolerance" was
  rejected: it would flag a bend where steps jump from 3 to 1, and a bend is
  not a mistake. The ends of a line and the places a line bends are cut
  short, so they only count as a lower bound. The hint names the length
  that would make the steps regular.
- **Fixtures**: each rule has hand-drawn positive and negative fixtures
  (letter grids and color lists drawn for this): 29 cases for `jaggy-line`, 19 for
  `doubled-line`, 12 for `near-duplicate-color` and 12 for
  `low-contrast-ramp`. A CLI transcript shows all four rules and the
  thresholds end to end, and a test checks every built-in palette gives no
  color-rule finding. The hint of `near-duplicate-color` says to *lower*
  its key to silence it (a pair is flagged when closer than the limit);
  `low-contrast-ramp` also says lower; `palette-overflow` says raise.
- **Left out**: `rect` on findings (no rule here finds a region), `--fix`
  (slice 3), and a way to set thresholds from the command line.
*Why*: see each point. Agents act on every warning, so the defaults lean quiet
and every number can be changed per document.

**D113: `lint fix`, region and all-frames, and the alpha and symmetry rules** (2026-12-09)
*Status*: partly overtaken by D168: `unused-color` also removes unused ramps, and by D176: `lint fix` repeats until nothing is left. Also: `lint fix` now leaves a doubled corner that has color outside its bend: "nothing behind it to paint" was wrong for bands of shading. D143 and D144 settle what it left out: a per-color allow list and `--all-frames` for `lint fix` are built, and `palette tidy` is in M9.
Third slice of M5.
- **`lint fix`, not `lint --fix`.** The roadmap said `--fix`, but an op is
  an Observer or a Mutator and never both (D38, D52), and `lint` is an
  Observer. A flag that makes it write would need a core change to the
  registry, the generated CLI, batch scripts and the schema. So the fix is
  its own mutating op, `lint fix`, with the common `-m`, `--dry-run` and
  `--expect-rev`, `--layer`, `--frame` and `--mask`. The generated CLI lets
  an op that is also a group (`lint`, `lint fix`) take over its group command.
  The user chose this on 2026-12-09.
- **What it writes.** The target cel only (active layer and frame, or
  `--layer`/`--frame`): a composite pixel can't be mapped to one cel.
  Palette fixes change the whole document, so they are skipped under
  `--mask`. A locked layer with something to fix is `layer_locked`.
- **Order and stages.** Merges first (they renumber pixels), then the pixel
  fixes on a snapshot (`stray-alpha`, `orphan-pixel`, `doubled-line`, and a
  pixel is fixed once, by the first of them), then unused-entry removal. The
  merges and removals call `palette rm`'s own code, so renumbering,
  undo and ramps behave as they do there; ramp steps and variant colors are
  skipped, because `palette rm` refuses them.
- **`unused-color` is not fixed by default.** A new document's palette is
  unused. Removing it with a plain `lint fix` would delete the colors a
  person is about to draw with. It is removed only when named with `--rule`.
- **Fixes.** Orphan: take the ring's color. Doubled corner: clear it
  (the rule never flags a corner beside a filled area, since a fill's pixels
  are corners too, so there is nothing behind it to paint). Near-duplicate:
  the later color becomes the earlier. Stray alpha: under 128 erase; from 128
  repaint with the opaque entry of the same RGB, or leave it when there is
  none (adding one would trigger `off-palette`).
- **Not a promise of a fixed point.** A second `lint fix` is a no-op on the
  fixtures and in the tests, but a removed corner can in principle expose
  another one in a long staircase; the rule is then run again.
- **`stray-alpha`**: palette colors with alpha 1..254 on the linted pixels,
  one finding per color at its first pixel with a count (as `unused-color`
  sums its entries up, D111). Blended composite pixels are skipped. "Unless
  allowed" is `[lint] disable`; a per-color list is an open question.
- **`symmetry-break`**: the pixels, mirror maps and axes are the ones drawing
  uses: `doc.Symmetry.Reflections` was moved out of `ops` so lint and `sym`
  share one definition, and a test draws in every mode and checks no finding.
  A pair is reported at its earlier pixel; the axis, a mirror off the canvas
  and blended pixels are skipped. Sixteen are listed, then a first
  positionless finding gives the total.
- **`--region`**: rules see the whole canvas and the findings are kept when
  their `at` is inside (the two rules that count or list pixels, `stray-alpha`
  and `symmetry-break`, honor the region themselves, so a count or a cap
  isn't spent outside it). Findings without a position are dropped: they are
  not about a place. An unknown `%region` is `unknown_region`, a rect off the
  canvas `out_of_bounds`.
- **`--all-frames`**: conflicts with `--frame` (`usage`). The whole-document
  rules run once. Findings get `frame` (a pointer, so frame 0 is written),
  the report gets `frames` and drops `frame`, and the sort key is severity,
  rule, frame, y, x. Single-frame output is byte for byte what it was. The
  `fix` field on findings that D111 held back is dropped: `lint fix`'s own
  result says what changed, and a rule's fixability is in lint.md.
- **Left out**: `--all-frames` for `lint fix`, a fix for `off-palette` (needs
  `palette tidy`), allow lists for `stray-alpha`. See open-questions.md.
*Why*: see each point. The aim is that `lint`, then `lint fix`, then `lint`
is a loop an agent can run without losing work it meant to keep.

**D114: The shape, shading and animation lint rules, and two that wait** (2026-12-09)
*Status*: partly overtaken by D145 and D162: `light-inconsistency` is built, and reads `[meta] region_lights` too. `seam` is built too, with D171.
Fourth slice of M5. The roadmap said "the remaining rules"; seven can be
built now. The user chose on 2026-12-09 to defer the other two and to do all
seven in one slice.
- **Deferred.** `light-inconsistency` reads `[meta] light`, which `shade`
  creates (M6, drawing.md), and `seam` needs tile mode (M10, where
  `lint seam` is already listed). Building either now would pull a later
  milestone's file-format key and drawing mode forward. The lint.md rows are
  marked `[M6]` and `[M10]`, an M6 bullet keeps `light-inconsistency`, and
  M5's "every rule has fixtures" now means every rule that exists by then.
- **Region field.** lint.md promised `rect` "when the first such rule lands".
  None of the seven reports a region: each reports one position (`at`) or
  none, so there is no `rect`, and `--region` keeps using `at`. The promise
  stays for the first rule that needs one.
- **New key.** `[lint] frame_jitter_px` (default 2), the one number
  `frame-jitter` needs, follows D112: a missing key or 0 is the default,
  the writer omits a 0, it is validated to 0..1024 on read and write, and
  `pixopher = 1` stays.
- **empty-layer / empty-frame** are two rules, both about the whole
  document. They follow linked cels to their source (`usage()` skips them
  to avoid double counting colors, which is the wrong thing here), count
  hidden layers, and are silent when nothing is drawn anywhere, so `new`
  then `lint` is not noisier than before (D111). `empty-frame` also needs
  more than one frame. Each is one finding that lists up to six names.
- **frame-jitter** is a rule about the whole document, so `--all-frames`
  runs it once. It uses the bounding box of the visible layers' pixels per
  frame, without compositing, which `internal/lint` could not call. "Without
  intent" is undecidable, so the rule flags a wobble and not movement (the
  same idea as `jaggy-line`): frame *f* is flagged when its neighbors line up
  within the limit, *f* sits farther than the limit from both, and its size is
  within the limit of both. A steady drift, a pose that stretches the box
  and the first and last frames are never flagged.
- **silhouette-noise** reads coverage, so a Blended pixel is solid (the other
  rules skip it). Bump: five empty cells in front and beside, a solid row at
  least five wide behind. Hole: eight solid neighbors and at least 18 of the
  24 around. Both numbers were set by running the rule on pixopher's own
  shapes: a 3x3 ring's hole and the tip of a one-pixel-wide ellipse were
  flagged before. Lone floating pixels are not flagged: stars and sparkles
  are drawn that way (D111 left them for "a later rule"; this is not it, and
  it stays an open question). The list is capped at 16 like `symmetry-break`.
- **outline-gap**: the outline is the most common exposed color, if it is at
  least 80% of them and 70% of its own pixels are exposed; a gap is a run of
  up to three other-colored exposed pixels with outline on both sides that
  don't touch. The 70% test was added when a fill with one darker pixel on
  its edge was reported as a gap. A rounded corner, where the outline stays
  8-connected, is not a gap.
- **banding and pillow-shading** share one analysis on the exact distance
  to the edge: layers (colors that sit at one depth), runs (touching layers
  getting deeper by 0.75 to 3 pixels with lightness changing one way), and
  whether a run goes round the shape (a tenth of each layer's pixels in each
  quadrant). The first version tested the bounding box of a layer against
  the shape's, which rejected real rings (an inner ring is smaller); the
  quadrant test replaced it. Requiring the layers of a run to touch keeps
  cel shading, with a shadow on one side and a highlight on the other, quiet.
  Both are info, as in the table. `shade` (M6) will use the pillow fixtures
  (D78).
- **Tests.** Every rule has positive and negative fixtures; the own-shapes
  tests (lines at every slope, filled and outlined rectangles and ellipses,
  `gradient` in every direction and several sizes, and filled ellipses and
  rectangles with their outline drawn over them in a second color) must find
  nothing; one
  animation fixture shows the rules through `lint`, `--all-frames` and
  `--region`. The old goldens changed in two ways only: the rule list in an
  error hint, and an `empty-layer` finding in the potion fixture, whose
  `shine` layer really is empty.
- **Cost.** On a full 1024x1024 canvas the four pixel rules take about 240
  ms together; `banding` and `pillow-shading` each run the distance transform
  and the flood fill, so that work is done twice. D79's benchmark (M7) should
  start by computing `shadeChains` once per `Input` if `lint` is too slow.
- **Left out**: `light-inconsistency`, `seam`, `rect`, fixes for these rules
  (none is mechanical), and thresholds for the shape rules, which are
  constants in `internal/lint` for now.
*Why*: see each point. Agents act on every line lint prints, so every rule
was tuned until it said nothing about what pixopher itself draws.

**D115: `diff`, and rebuilding a rev from the history log** (2026-12-09)
*Status*: partly overtaken by D134: a server does not forward `Compare`.
Fifth slice of M5. The docs only said "what changed since rev/file" and
"`--grid` shows only the changed cells"; these fill in the rest.
- **The base.** One optional positional, `since`: digits are a rev, anything
  else is a file, and none means the state before the latest transaction
  (the last run of log entries that share a tx id, so a whole `run` or an
  `undo` counts once). A rev above the document's is `out_of_bounds`; a rev
  the log can't reach, or a log that is missing, is `no_history`. To use a
  file named like a number, write `./12`.
- **Which `.pxo` is the document.** The generator takes a leading `.pxo`
  positional as the document, which would make `pxo diff old.pxo` compare
  the old file with itself. For a `Comparer` a `.pxo` positional is the
  document only when a second positional follows (`diff cur.pxo old.pxo`);
  a lone one is the base, and the document comes from `-f`,
  `PIXOPHER_FILE` or the usual fallbacks.
- **`history.At(d, chain, rev)`** reverts the chain's entries above `rev`,
  newest first, by writing each entry's `Before` pixel values back, with
  `SetHeader` for the meta delta and the link deltas in the order D106 uses.
  It does not reuse `Chain.apply` (the undo machinery): that works on one
  entry at a time with conflict checks and palette translation, none of which
  matter when every later entry has already been reverted and the document is
  exactly the state the entry left. Undo and redo entries are reverted like
  any other, since they carry deltas of their own (D50). `TestHistoryAt…`
  checks that `At(r)` is byte for byte the document at rev `r` after a run of
  pixel, palette, layer, frame and link steps, with undo and redo among them,
  and breaking the header or link handling makes it fail. The chain must hold
  every rev above the target once; otherwise `no_history`. Cost is linear in
  the entries between the rev and now.
- **`ops.Comparer`.** An `Observer` only gets the document, and diff also
  needs the history or another file, which `ops` must not read (`history`
  imports `ops`). So `Comparer` adds `ObserveAgainst(d, Base, args)` and
  `BaseArg()`; it still has an `Observe` (a usage error), because the
  registry requires one. `engine.Compare` works out the `Base` from the
  backend's `History` and `Load`, and the CLI calls it before the observer
  branch. A server (M7) forwards `Compare` like the other reads.
- **What is compared.** Pixels by color, not by index, so a palette that was
  reordered, or another file's keys, cause no changes, and a recolored entry
  changes every pixel that uses it. A cost: two keys with the same color
  are one color, so recoloring `a` pixels to `b` where both look the same is
  no change. The view is the target cel (D55) unless `--layer` or
  `--composite` say otherwise, with `--frame` as in D108; layers are matched
  by name and frames by index; a canvas of another size is compared over
  the larger one, with the missing part transparent. The default is the
  target cel, not the composite as in `lint`, because `diff` answers "what
  did my last batch do" and drawing ops write the target cel; a composite
  default says nothing about a batch that drew on a hidden layer or under an
  opaque one. To keep a change elsewhere from being missed, the report
  always lists every cel that differs (`cels`) and the header changes
  (`header`), whatever the view.
- **Output.** `{"from","to","frame","layer"?,"changed","bbox"?,"cells","more"?,
  "cels","header","origin"?,"rows"?}` (docs/cli.md). `cells` is capped at 64
  (`DiffMaxCells`), ordered by row, and `more` counts the rest; `--grid` is
  where a large change is drawn in full, cropped to its bbox and not tiled.
  Every list is built from a sorted walk, never from a map.
  `cels` is by frame, then the document's layer order, then layers only the
  base has. `header` lines are in a fixed order: size, frames, layers,
  palette, tags, ramps, regions, anchors, parts, variants, symmetry, lint
  settings. Symmetry axes are not compared while symmetry is off, because
  they follow the canvas size. The active layer and frame are view state and
  not reported.
- **For M6.** `At` writes pixels back at the document's current size and
  `SetHeader` does not resize cels, so once `resize` or `crop` exist `At`
  has to rebuild cels at the size an entry was written for.
- **Left out.** `--all-frames`; `look --since-look` (slice 6) will keep its
  own last-look rev and can use `engine.Compare` for the changed pixels.
*Why*: see each point. The base has to come from the log because that is the
only record of earlier states, and rebuilding it by plain reversal is simple
enough to check against the real documents rev by rev.

**D116: The `look` preview sheet** (2026-12-10)
*Status*: partly overtaken by D141: the "No labels" bullet; the sheet has labels by default.
And by D168: a frame the last look didn't have is compared with the one before it.
- **Not an op.** `look` changes no document, writes a file and needs the
  history log, which `ops` can't import. Like `export` (D58) it is a plain
  command that reads without the lock, and MCP gets it as its own tool.
- **One base: the last look.** The changes tile always compares with the
  previous `look` of the document, so everything done since the agent last
  saw it is ringed, however many transactions that took. The planned
  `--since-look` flag is dropped; `diff` already answers "what did the last
  transaction do".
- **State.** `.pixopher/state` in the working directory holds
  `{"looks":{"<path>":{"rev":n}}}`, keyed by the path relative to that
  directory, so every spelling of a file is one document. Every successful
  look records its rev. No lock: of two looks at once, one record can be
  lost, which costs a warning on the next look.
- **Never failing for history.** No record, a record above the document's
  rev (made again with `new --force`), a log that can't be read or can't
  reach the rev, and a state that can't be read or written are warnings,
  with no highlights. A record at the current rev needs no log. A document
  made again that has since passed the recorded rev is compared with its own
  state at that rev; the state file doesn't try to tell the two apart.
- **What it shows.** The composite of the visible layers of the active
  frame, or `--frame` (solo and the viewer's other settings don't apply):
  how it looks, where `diff` is about what was written. Changes are by
  color against the same frame of the base, as in D115; a frame the base
  doesn't have, and pixels outside its canvas, count as transparent.
- **Layout.** 8 px around the sheet and between tiles, on #5a6070. Top row:
  dark (#202020), light (#eeeeee), grid, then 1x over 2x. Bottom row:
  silhouette (#000000 on light), changes, strip. Grid, 1x, 2x, changes and
  strip are on #808080. Grid lines, from zoom 4, darken the top and left
  edge of each canvas pixel (black at 96/255), white at 160/255 every 8th.
  In the changes tile unchanged pixels are a third of the way from #808080
  to their color, and changed ones have a #ff00ff ring max(zoom/4, 1) px
  wide on the sides that border unchanged pixels, or are filled below zoom
  3.
- **Size.** The large tiles are at `--zoom` (default 8), lowered until the
  sheet without the strip is at most 1024 px both ways. The strip appears
  with two or more frames, without a flag. It gets the width under the grid
  and the 1x/2x column, at the largest zoom up to the large tiles' at which
  all frames fit no taller than the row; 2x may make the row taller while
  the sheet stays within 1024, and 1x grows as far as needed. A sheet still
  over 1024 px (a canvas over about 300 px, or very many frames) is written
  with a warning.
- **No labels.** There is no font yet (D80), so `--json` names the tiles and
  gives their rects.
- **Output.** The path in text form, `{"path","rev","frame","size","zoom",
  "since"?,"changed"?,"tiles","warnings"}` with `--json` (docs/cli.md). `-o`
  must end in `.png`, so that a slip can't overwrite the document.
*Why*: see each point. One picture that shows the sprite at its real size,
on both backgrounds, and what just changed is what an agent that can see
needs after a batch; failing over a missing log would take that away for no
gain.


**D117: `look --critique`, and floating specks** (2026-12-10)
*Status*: current.
Seventh slice of M5.
- **Where the boxes go**: on the grid tile, not a new tile and not every
  tile. Coordinates can be counted there, the layout and the tile list stay
  as they were, and the other tiles stay clean to judge the art by.
- **The box**: red, a quarter of the zoom thick with a 1-px white edge so it
  shows on red art, drawn around the pixel and never over a marked one, so
  an agent can still tell an eye from noise. Marks that touch share one
  outline. One color for every severity: no finding with a position is an
  error today.
- **Findings**: those of the `lint` op for the frame shown large, composite
  and `[lint]` table included, so the two can't disagree. Findings without a
  position (the palette rules, empty layers and frames, `frame-jitter`) are
  listed and not drawn, and the frames strip is not linted. There is no
  `--rule` or `--fail-on` here; `lint` has them.
- **Output**: `findings` and `counts` as in `lint --json`, only with the
  flag. Without `--json` they follow the path on stdout, since they are the
  result that was asked for and stderr is for warnings and errors.
- **Floating specks**: `silhouette-noise` still leaves a lone pixel alone,
  and there is no `[lint]` allow list. A rule that finds a speck also flags
  every star and sparkle, and the preview sheet shows a speck by eye (dark,
  light and silhouette tiles). Revisit if agents keep leaving specks behind.

**D118: M6 in three slices, and where the light is kept** (2026-12-10)
*Status*: current.
First slice of M6.
- **Slices**: M6 holds four separate families. Slice 1 is what reads a light
  (`outline`, `shade`, `highlight`, `light-inconsistency`), slice 2 ramp
  generation and variants, slice 3 the transforms and `aa`.
- **Light**: a direction name, or degrees clockwise from the top. `[meta]
  light` is written by any op that lights pixels, with the light it used,
  the default `top-left` included, so the lint rule and the next call agree
  with the art. `outline` takes `--light` only with `--selective`, the one
  case where it uses a light. `pixopher = 1` stays.
- **No symmetry** for the three ops: they follow the pixels they read, and
  mirroring a lit half would turn its light around.
- **Outline**: `auto` is the entry named `ink`, else the darkest. Selective
  takes the darkest step of the bordered ramp, one lighter on the lit side
  only while that stays darker than the pixel, so the line never vanishes
  into a fill at the ramp's base. Between several neighbors the darkest wins.
  `--to-layer` adds a missing layer just above the source and replaces that
  cel's pixels, so outlining again doesn't pile up lines. `--inner` counts the
  canvas edge as a border; so does `shade`.

**D119: How `shade` reads form, and what it leaves alone** (2026-12-10)
*Status*: current.
- **Form**: each shape is inflated as a ball over its distance to the edge
  (radius: its largest distance), smoothed, and lit by its normal. A fixed
  bevel width gave rings that follow the outline, which is pillow shading;
  the ball gives one shadow crescent. The transform is the one lint uses,
  now in `internal/raster`. Integer math and `math.Sqrt` only, so output is
  the same on every platform.
- **Default style** is `hard`: three levels read best at sprite sizes. `soft`
  adds two levels and a one-pixel checkerboard band. A band as wide as a
  brightness margin was tried first and combed on flat faces.
- **`--ramp-only`** from the earlier signature is dropped: `shade` only ever
  moves along ramps, so the flag had nothing to switch off.
- **Left alone**: the entry named `ink`, and line pixels (an edge pixel in a
  line color touching a lighter one). Without that, shading after `outline
  --selective` lightens the lit side of the outline.
- **Occluders** (D78): `--occluder %r` casts the pixels of the region, on any
  visible layer, away from the light by `--shadow` pixels. `--region-light
  %r=L` overrides the light. Several are comma-separated, as a flag can't be
  given twice.
- **outline-gap** now skips the short lit runs of a selective outline: it
  flagged `shade` and `outline --selective` output on thin ellipses.

**D120: How `ramp gen` places its steps** (2026-12-10)
*Status*: current.
- **Base**: the given color is one step, byte for byte, and the ramp's base.
  The position is the one that allows the widest even steps inside OKLab
  lightness 0.18 to 0.95 (widened to the base when it is outside), and of
  those the one nearest the middle. A very light or dark base moves to that
  end instead of failing.
- **Spacing**: 0.11 in lightness, or more or less to keep neighbors at least
  `low_contrast_delta_e` apart, checked on the 8-bit colors because that is
  what lint reads.
- **Hue**: `--hue-shift` is per step, toward 285° (darker) or 95° (lighter)
  by the shorter way. Chroma loses a tenth per step, to 0.4 at the least,
  and is cut further where sRGB can't show the color.
- **Determinism**: 8-bit channels come from the table the other direction
  uses, not from `math.Pow`. The hue math uses trigonometry, unlike D119:
  rounding to 8 bits absorbs a difference of a few ULP, and a test freezes
  the bytes.
- **Duplicates**: a base taken from the palette is copied into a new entry,
  as the docs say `ramp gen` makes n entries.

**D121: What `variant` and `recolor` take** (2026-12-10)
*Status*: current.
- **Several overrides**: pairs separated by spaces in one flag value, as
  `grid --legend` does, since a flag can't repeat and ramp colors use commas.
- **`--swap`** stores colors, because the file format holds only colors, so
  it is a copy and not a link to the other ramp.
- **Overlap**: a `--set` override beats a ramp override of the same entry.
  A ramp and an entry of one name can't both be overridden: the file format
  keys both by name in one table, and the writer would keep only one.
- **Ramp or entry**: in a `recolor` pair, two names that are both ramps mean
  the ramps, against the usual entry-first rule, so that `glass=liquid` does
  what the docs say; `name:` picks the entries.
- **`variant rm`** is added: `ramp rm` and `palette rm` refuse what a variant
  overrides, and nothing else could free it.
- **`recolor`** repaints every cel and the parts, in one simultaneous step,
  because "every pixel using ramp glass" can't mean one cel. `--region`
  leaves parts alone. It has no `--layer`, `--frame` or `--mask`.
- **Changing the base palette** is `recolor --variant`. Changing one color is
  already `palette set`.
- **New code** `unknown_variant`, like the other `unknown_*` codes.

**D122: Which variants `export` and `look` render** (2026-12-10)
*Status*: current.
`--variants all` is the named variants only: the plain export already makes
the document's own palette, and `default` in the list adds it. A document
with none is `usage` rather than silently writing the base. `look --variants`
adds tiles below the existing ones, so a sheet without the flag is unchanged.

**D123: A step may change the canvas size** (2026-12-10)
*Status*: current.
- **Same log format.** The entry's header pair already holds both sizes. Its
  pixel deltas are encoded for the wider canvas, and a pixel off one of the
  two canvases is transparent on that side, so what a step cuts off is
  recorded like any change. `changed` and `bbox` count those pixels too, so
  a `bbox` can reach past a canvas that shrank.
- **Cels follow the header**: setting a header with another size lays the
  cels out again, keeping each pixel at its coordinates. This settles D115's
  note for `At`.
- **Undo needs the canvas the step left**, forced or not, so an older step
  can't be undone across a later resize before that resize is. Pixels drawn
  since on a part of the canvas the undo would cut off are an
  `undo_conflict`; `--force` removes them and records them.
*Why*: whole-document snapshots in the log would need a new field and a
second, all-or-nothing way to undo; deltas keep the one that exists.

**D124: How the transforms move pixels** (2026-12-10)
*Status*: current.
- **Lift and place**: a transform picks up the opaque pixels of its area,
  clears it and puts them down. With `--region` they may leave the area, as
  a moved selection does; clipping them to it would lose a nudged part's
  edge. `shift --wrap` stays inside the area.
- **Default area** is the canvas, not the content box, so that the cels of
  all layers and frames move alike.
- **`rotate`** turns about the area's center, rounding the offset toward
  zero so that 90 then 270 is the identity. `--all` swaps the canvas sides.
- **`shear`** keeps the bottom row (`h`) or left column (`v`), and gets
  `--step` (default 1), since a pixel or more on every row is a lean of 45
  degrees or steeper.
- **`scale`** grows around the area's center; `--all` multiplies the canvas.
- **`--mask`** limits which pixels change, as for every op that writes the
  target cel (D89), so a masked pixel is neither cleared nor written.
- **`--all`** changes the pixels of every cel once (linked cels follow), the
  symmetry axes and the light. It goes with no `--layer`, `--frame`,
  `--mask` or `--region`, and a locked layer with pixels stops it.
- **Markers** move with `--move-markers` when they lie wholly in the area,
  and without it under `scale --all` and a quarter turn with `--all`, which
  turns a non-square canvas and so must behave alike on a square one. A
  region becomes the box around its moved pixels, cut to the canvas. A
  marker that would end up off the canvas, or a region that `--wrap` would
  split, is `out_of_bounds` rather than dropped without a word. When only
  some frames show the moved pixels, anchors get per-frame positions and
  regions stay.
*Why*: see each point.

**D125: `resize` and `crop`** (2026-12-10)
*Status*: current.
They change the whole document, so regions, anchors and symmetry axes always
move with the content: a region is cut to the new canvas, and one that would
be left wholly outside, or such an anchor, is `out_of_bounds`. With symmetry
off the axes return to the center. `resize` keeps the top left by default, so
coordinates stay the same, and also takes `t`, `tr`, `l`, `c`, `r`, `bl`,
`b` and `br`. `crop auto` is the box around the pixels of every layer and
frame, hidden ones included; a `crop` rect must lie on the canvas. A locked
layer may move with the canvas but not lose pixels.
*Why*: a marker names a place on the picture, not a number.

**D126: `aa` slips** (2026-12-10)
*Status*: overtaken by D180, which builds it.
`pxo aa` is left for later, as the roadmap allows. Which corners of a curve
to soften, and with which color, is a matter of taste that needs examples to
judge, and a poor pass makes small sprites blurry.

**D127: Emptying a linked cel takes the links away, on the record** (2026-12-10)
*Status*: current.
It completes D106. The document is written without empty cels or links to
them, so a link to an emptied cel was lost without a trace.
- **Recorded**: at the end of a step, each link to a cel the step left empty is
  taken away and added to the step's `links`, so undo, redo and rebuilding an
  earlier rev have it. It goes by step, so each history entry leaves the
  document as it is written; within one step, emptying the cel and drawing on
  it again keeps the link.
- **Pixels drawn since**: a frame that lost its link may get pixels of its
  own. An undo or redo that would link it again over them is an
  `undo_conflict`; `--force` removes them and records them, as it does for
  pixels a resize cuts off (D123).
*Why*: keeping a link to an empty cel instead would need the file to store
empty cels.

**D128: Undo and redo don't empty a cel that others link to** (2026-12-10)
*Status*: current.
It completes D127, which covers the steps ops take; undo and redo write
their pixels without them.
- **Refused**: an undo or redo entry that would leave a linked cel showing an
  emptied one is an `undo_conflict` that `--force` can't override, as removing
  a palette entry still in use is. It takes a change made in between, usually
  another author's `cel link`.
- **Checked per entry**, so every history entry still leaves the document as
  it is written (D127).
*Why*: recording the drop on the undo entry, as D127 does, would not bring
the link back, since a redo applies the original entry; and the author who
linked could no longer undo it.
*Consequences*: a transaction that links a cel and then draws on it can't be
undone once the other pixels of that cel are gone, even though the undo of
the link would follow; nothing is lost by refusing.

**D129: Undo and redo don't drop what others put on a removed layer or frame** (2026-12-13)
*Status*: current.
It completes D123 and D127: they cover pixels a resize cuts off and links to
an emptied cel; this covers the cels of layers and frames that the restored
header no longer has, which were dropped without a check.
- **Conflict**: an undo or redo that restores a header with fewer layers or
  frames (undoing `frame add`, `layer add`, `layer dup` or `frame add --dup`
  at the end, redoing `frame rm` or `layer rm` of the last one) is an
  `undo_conflict` when a cel at an index the header no longer has still holds
  pixels or a link that is not the step's own. The pixels a
  linked cel shows are listed as its pixels, and `blame` names the author
  whose `cel link` or `cel unlink` touched the cel.
- **`--force`** goes through and records it like a cut-off pixel: pixels of
  its own cels as deltas to transparent, links as deltas to "not linked", so
  rebuilding an earlier rev (`At`) brings them back. Such a cel is unlinked
  before the step's pixels are written, so a write never goes through the
  link to a cel that stays.
*Consequences*: after a forced undo, the other author's own undo of that
`cel link` fails, since the cel is outside the document, as for D123; and a
redo replays the original entry, so what was dropped does not come back (as in
D128). The record serves rebuilding earlier revs.
*Limits*: this is about slots at the end. Cels that move to other slots are
D130's.
*Why*: the same silent loss as D127, found for cels that go with a frame or
layer; the second undo then failed with "changed outside the history log"
and the work could not be found.

**D130: Undo and redo don't move cels out from under another author's work** (2026-12-14)
*Status*: current.
A step that restacks layers or frames records pixel writes only where the
pixels differ between a slot's old and new cel, so an undo or redo left what
was drawn there since at its index, on another frame or layer, without a word.
- **Recorded**: the entry holds the slots the restack moved, `undo.shifted`.
  It can't be read off the pixel deltas (identical frames give none) or the
  header (a layer rename changes names without moving anything).
- **Compared with the step's own state**: before an undo or redo of such an
  entry, the cels on those slots, and cels linked into them, are compared
  with the document rebuilt (`At`) at the rev that last applied or reverted
  the step. A difference in a color (by palette key) or a link is an
  `undo_conflict`, listed with the other changed pixels. So work that was
  undone since doesn't count, and neither does work on cels that stay.
- **`--force`** skips the check: a drawing keeps its index, and what the
  step's own pixels overwrite is recorded as always.
- **No rebuild, no undo**: if the log can't reach that rev, it is the same
  `undo_conflict`, and `--force` goes through.
*Why*: refusing keeps to D123, D127 and D129. Moving the drawing along with
its frame would be friendlier, but frames have no identity, so the log would
have to hold the new order and undo would have to restack rather than write
pixels; that can follow if the refusals get in the way.
*Consequences*: entries written before this have no `shifted` and are only
checked as before. A redo of `frame rm` forced over a drawing that should
have moved down still drops it at the end of the stack (D129). Keys that all
changed since, as a wider `key_width` does, make every pixel on those cels
differ, so the undo needs `--force` though nothing was drawn.

**D131: One undo or redo of several entries checks as one at a time would** (2026-12-14)
*Status*: current.
It completes D105: the frame check reads which later steps are in effect, and
it read that from the log, which a run doesn't write until its end.
- **In-run state**: each reverted entry counts as undone, and each re-applied
  one as in effect, for the checks of the entries after it in the same run.
  `blame` reads the same state, so it no longer names a transaction the run
  has already reverted.
*Why*: `undo 2`, and the undo of one `run` with two frame steps, refused with
`undo_conflict`. A `redo 2` that applied a later frame step first went the
other way: it wrote the older step's pixels on renumbered frames without a
word, though the second single `redo` refuses.
*Consequences*: such a `redo n` is now an `undo_conflict` as a whole, and
writes nothing.

**D132: M7 lands in slices** (2026-12-14)
*Status*: partly overtaken by D157: a slice 6 comes before the 0.3 release.
M7 is too large for one session. Its slices are: 1 `serve` with forwarding,
write-through and reload, plus the direct-mode benchmark (this one); 2 the
event stream (SSE) and `--pace`; 3 the embedded web viewer; 4 `checkpoint`,
`restore`, `replay` and `export --timelapse`; 5 `watch` through the server.
The 0.3 release follows slice 5.
*Consequences*: until slice 3, `serve` takes no `--port` or `--open`, and
until slice 2 `--pace` changes nothing with a server either (D63).

**D133: How `serve` is reached** (2026-12-14)
*Status*: partly overtaken by D152: the TCP token guards the socket protocol only.
It fills in D75.
- **One socket per document**, named by the first 16 hex digits of the
  SHA-256 of its absolute path with symlinks resolved, because a Unix socket
  path is limited to about 100 bytes. A client looks in
  `$XDG_RUNTIME_DIR/pixopher` and then in the temp directory's
  `pixopher-<uid>`, so a command run without `XDG_RUNTIME_DIR` still finds a
  server started without it, and uses neither unless only its user can write
  there.
- **TCP fallback**: a port on `127.0.0.1`, named with a random token in a
  `.port` file that only the user can read.
- **Protocol**: one connection per transaction, one JSON line each way. The
  server greets first with its protocol number and build. An op call travels
  as its canonical line (D34), which the server parses again; the client's
  clock sets the log timestamp. The protocol is private, not public API.
- **Fallback**: a client goes direct only when it gets no greeting, so
  nothing was sent. After the greeting every failure is final, because
  running the change again could apply it twice: a broken connection or
  another build is `server_unavailable`.
*Why*: identical output is M7's criterion, and the engine's own log and
errors are the shortest way to it. Another build would run other op code, so
it is refused rather than guessed at.

**D134: What `serve` forwards and holds** (2026-12-14)
*Status*: current.
- **Only writes are forwarded** (`Apply`, `Create`, `Undo`). Reads and `diff`
  read the file and the log, which write-through keeps current, so their
  output can't differ. This supersedes D115's note that a server forwards
  `Compare`.
- **The lock is held** while a document is served, as architecture.md said.
  `--no-server` writes and a second `serve` get `locked`. `watch` undo goes
  through the server like any command.
- **Reload**: the parsed copy is used only when the file still has the bytes
  it was parsed from. Comparing bytes costs under 1 ms on a 3 MB file and
  can't miss an edit, as a modification time can. `fsnotify` comes with the
  event stream, which has to tell viewers on its own.
- **Parse after the answer**: a transaction changes the parsed document in
  place, so each copy is used once and the next one is parsed once the client
  has its answer. A failed call or a dry run leaves nothing behind, and every
  transaction starts from the file, as in direct mode.
*Consequences*: commands sent back to back wait for that parse and gain
little. With the pause an agent leaves, a small edit of a 1024x1024 document
takes about 30 ms served and 85 ms direct.

**D135: What the 1024x1024 benchmark gates on** (2026-12-14)
*Status*: current.
It carries out D79.
- **Timed**: `px`, `line` and `rect` on a few pixels, and their `undo` and
  `redo`, on a full 1024x1024 document. Their time is the load, the save and
  the log. `TestBudget1024` runs like `TestBudget64` (D61) and fails over
  200 ms: about 100 ms is the budget on a current laptop, and CI runners are
  slower. The medians are about 85 ms.
- **Not gated**: commands that change the whole canvas. `clear` takes about
  1.2 s and undoing it 2 s, because their time follows the pixels changed
  (see open-questions.md). The test logs them.
- **Faster writes**: the serializer copies strings that need no escape, which
  is every cel row, instead of building them rune by rune. It took the median
  from about 100 ms to 85 ms with the same output.
*Consequences*: `BenchmarkCommand1024` compares direct and served edits.

**D136: Where the event stream listens** (2026-12-14)
*Status*: current.
- **One HTTP listener** for all served documents, on a free port of
  `127.0.0.1`, printed at start as `events` in the `serve` output. The
  per-document sockets can't carry it: they greet first, and browsers don't
  speak to them. `--port` and its default of 7777 arrive with the web viewer
  (D132).
- **No token**, as writes are what D14 guards and the stream only reads. A
  request whose `Host` isn't the loopback address or `localhost` is refused,
  which stops a web page that points its own name at `127.0.0.1`.
*Consequences*: any local user who finds the port can follow the drawing,
unlike the socket, which only its owner can open (see open-questions.md).

**D137: When a served run is paced** (2026-12-14)
*Status*: current.
It carries out D63.
- **Only for a viewer**: the server sends `op` events, and waits `--pace`,
  only while someone is subscribed to the document. A viewer that connects
  in the middle of a run sees the `tx` events at its end.
- **The server waits, not the engine**, so that stopping `serve` ends the
  waits and the run finishes at once.
- **Dry runs** send nothing.
*Why*: waiting for no one slows the agent for nothing, and a long pace must
not keep Ctrl-C from stopping the server.

**D138: What the events carry** (2026-12-14)
*Status*: current.
The shapes are in live-view.md and are public. Every event names its `file`,
because one stream holds all served documents. An `op` event is per cel and
carries `layer`, `frame`, `size` and the `colors` of its keys, because the
file a viewer could read is older than the run. It lists what the call wrote,
including pixels that kept their color. `op` events are a preview, and every
run whose `op` events don't end in `tx` ends in `reload`.


**D139: Paced runs are capped, and one token guards the event stream** (2026-12-18)
*Status*: current.
Settles two open questions on `serve` (D136, D137).
- **A cap on pacing**: the waits of one run add up to at most about 2
  minutes. After that the rest of the run goes at full speed, and its `op`
  events are still sent. A command queued behind a run then waits for 2
  minutes at the most, well under the 10 minutes after which it gives up
  with `server_unavailable`.
- **One token for reads and writes**: the token of D14 is also needed to
  read the event stream, so the address the web viewer prints is the only
  way in. This replaces the "no token" of D136; the `Host` check stays.
*Why*: a cap is the least that keeps a mistake like 61 calls at
`--pace 10s` from locking a document for 10 minutes, and it needs no new
protocol. A second kind of token would be one more thing to explain, and
another user on the machine should not be able to follow the drawing.
*Consequences*: both land in M7. The stream takes a token when the web viewer
does; until then it still takes none. Docs: live-view.md and cli.md.

**D140: `auto` needs kitty 0.28, and the kitty checks are done once** (2026-12-18)
*Status*: current.
Settles the last open question on kitty (D95, D98, D103).
- **Version check**: under `--mode auto`, a terminal named `kitty(<version>)`
  by XTVERSION is switched to graphics only from 0.28, the first version with
  Unicode placeholders. An older one, like the 0.21 of the Ubuntu package,
  stays on halfblock. A version that can't be read counts as new enough, as
  ghostty does. `--mode kitty` still forces graphics.
- **Manual pass**: one run on real terminals, before the 0.3 release: whether
  kitty flickers when an image is re-sent under the same id, how tmux 3.4 and
  later treat the placeholder cells with `--mode kitty` and
  `allow-passthrough on`, and that alacritty prints no stray characters from
  the `auto` probe. What it finds goes into a decision or a fix, not into
  open-questions.md.
*Why*: 0.21 draws the placeholders as bare lines (D103), and a viewer that
looks broken on a distro's own package is worse than halfblock.

**D141: `look` labels its tiles and numbers its frames** (2026-12-18)
*Status*: current. Built with the zoom on the grid tile's label only (`grid 8x`), not a `zoom 4` label.
Settles the open question on text on the sheet (D80, D116).
- **On by default**: each tile gets a short label (`zoom 4`, `silhouette`,
  `changes`, the variant name) and each cell of the frames strip its number,
  drawn in Spleen 5x8, which M7 vendors for timelapse captions.
- **`--no-labels`** turns them off, for a sheet that should be only pixels.
- Outside the scope here: rulers on the grid tile. `show --rulers` exists.
*Why*: an agent that doesn't read `--json` can then tell the tiles apart
without the guide. The look sheet's bytes change by default, so its golden
files are refreshed in the same commit as the code.
*Consequences*: M7, with the captions.

**D142: Agent-facing tooling ideas** (2026-12-18)
*Status*: current.
Settles the list of candidates in the open questions.
- **Help on demand** joins M8 next to `guide`: `pxo help <op>` prints one
  op's full reference with examples, from the registry.
- **Receipts are done**: the result line of a mutating command already says
  what changed in numbers (`+24px bbox`), and `diff` and `look` cover the
  rest. No more work is planned under this name.
- **Post-1.0**: a named style anchor, asset library tags and projects, and
  export of one asset in every format from one command. They go to the
  post-1.0 list in the roadmap.
*Why*: help-on-demand is cheap once the registry generates the guide, and the
others each change the file format or need libraries that don't exist yet.

**D143: `lint config`, and a per-color allow list for `stray-alpha`** (2026-12-18)
*Status*: current, built as D162 says.
Settles two open questions on the `[lint]` table (D112, D113).
- **`lint config`** is a mutating op that sets one key of `[lint]` (a
  threshold or `max_colors`) or disables or enables a rule. It is undoable,
  because the table is in the history header, and it is in the registry, so
  `schema` and MCP get it. `lint`'s hints name it instead of "raise X in the
  [lint] table".
- **`allow_alpha = ["glass"]`** is a new key of `[lint]` that lists palette
  entries `stray-alpha` skips. `lint config` sets it too. It is a change of
  the file format, so file-format.md changes with it.
*Consequences*: M8, when `schema` and the MCP tools make "an agent can't edit
the file" matter.

**D144: `lint fix --all-frames`, and `palette tidy` in M9** (2026-12-18)
*Status*: current, both built.
Settles the open question on D113's left-out items.
- **`lint fix --all-frames`** walks every frame of the target layer in one
  transaction, as `lint --all-frames` does. It conflicts with `--frame`.
  `--all-layers` is not added: `--layer` and the composite stay as they are.
- **`off-palette` gets its fix from `palette tidy`**, which M9 builds with
  the other palette work (`palette load/save`, `palette widen`). Until then
  `off-palette` has no fix.
*Consequences*: `--all-frames` goes to M8 with `lint config`, as both are
about how an agent runs the lint loop.

**D145: Region lights are stored, and `light-inconsistency` reads them** (2026-12-18)
*Status*: partly overtaken by D168: `highlight` and `outline --selective` follow
the region lights. Built as D162 says.
Settles the open question on `shade --region-light` (D114).
- **`[meta]` stores the lights** that `shade --region-light` was given, by
  region name (the key's exact shape is settled when it is built).
- **The rule** uses them, so art `shade` lit from another side is no longer
  flagged.
- It adds a key to the file format. A document without it reads and writes
  as before, byte for byte.
*Consequences*: M8 (see D144). `TestRegionLightIsNotStored` pins the old
behavior and changes then.

**D146: `completion` takes `--name`** (2026-12-18)
*Status*: current.
Settles the open question on completion for `pxo` (D73, D101).
`pxo completion bash --name pxo` prints the script registered for that
command name; without it the name is `pixopher`. The packages of M11 install
one file for each name, both made by the same command, so no second source
is kept.

**D147: Whole-canvas commands on large documents are left as they are** (2026-12-18)
*Status*: current.
Settles the open question that D135 left (D79).
`clear` takes about 1.2 s and its undo 2 s on a full 1024x1024 layer, and
that stays. Small edits, the case D79 budgets for, meet it, and a whole
canvas on a large document is rare. `TestBudget1024` keeps timing only the
small ones, and logs the others. Revisit only if a real use shows up.

**D148: How the web viewer is built and reached** (2026-12-18)
*Status*: partly overtaken by D156 and D159: Record waited for slice 7, and is the server's timelapse GIF.
It carries out D14, D132 and D139 for slice 3 of M7.
- **One listener**: the viewer and the event stream share the HTTP listener
  of D136, on `--port` (default 7777). With the default, a port that is busy
  is replaced by a free one and the printed address says which, because two
  `serve` runs for two icon sets is an ordinary day; a port named with
  `--port` that is busy is an `io` error. `--port 0` always picks a free
  one.
- **The token**: one random token per `serve` run, sent as the `token` query
  parameter (an `EventSource` can't send headers) and compared in constant
  time. It guards the event stream, every data route and the write. The
  page, its script and its stylesheet hold no document and take none: the
  page reads the token from the address it was opened at. Every answer sends
  `Referrer-Policy: no-referrer` and a Content-Security-Policy that allows
  only the page's own files. The `Host` check stays.
- **The server draws, the page doesn't**: `/frame.png` is `render` and
  `export` output (`?frame=`, `?rev=`, `?onion=`), so the viewer can't drift
  from `export` and the blend modes are written once. The page draws the
  PNG and paints each `op` event over it as a preview, until `tx` or `reload`.
- **The side panels and scrubber call the observations**: `/api/info`,
  `/api/palette`, `/api/lint` and `/api/log` return the `--json` reports of
  `info`, `palette list`, `lint` and `log` byte for byte (`ops.ReportJSON`
  and `history.LogEntry` are shared with the CLI), and each takes `?rev=` for
  the document as it was. Only `/events` is public; the other routes are the
  viewer's own and may change with it.
- **Reads take no lock**, as the reading commands do, so a viewer isn't held
  up by a paced run that holds the document's turn.
- **One write, undo and redo**, as in `watch` (D99): `POST /api/undo`
  (`?redo=1`) undoes the newest change by anyone as author `viewer`, never
  forces, and queues behind a transaction under way. `--read-only` turns it
  off. "Restore to here" arrives with `restore` (slice 4).
- **`--open`** starts the default browser on the printed address; a browser
  that fails to start is a warning, not an error.
- **Left for later**: Record (GIF or WebM of the session) and the button for
  `export --timelapse` come with the timelapse (slice 4).
*Why*: no framework or build step keeps `go install` working, and rendering
on the server keeps one source of pixels.
*Consequences*: the `events` address and `--json` field of `serve` carry the
token, and `--json` gains `viewer`. `internal/webui` holds the embedded files
and `server` imports `render`, `export` and `history`.

**D149: `watch` learns the server's token from the document's socket** (2026-12-18)
*Status*: partly overtaken by D154: D154 took protocol 3 for checkpoint and restore, and slice 5 took 4 for `events` (D157).
Settles the open question on how `watch` gets the token (D139, D148).
- **A new socket request, `events`**, answered with the address of the HTTP
  listener and the token of that run. `watch` finds the server as the
  commands do (D133), asks for them, and reads `/events` like the browser.
- **One stream reader**: `watch` doesn't get a second way to stream events,
  and no token is written to a file.
- **The protocol goes from 2 to 3.** A different build of `pxo` gets
  `server_unavailable`, as for any request the server doesn't know.
- **The reply names the real address**, so a viewer on a port that replaced a
  busy 7777 (D148) is found as well.
- **The token is server-wide**, so any document's socket yields access to
  every served document. All the sockets are in one private directory
  (D133), so whoever can open one could open the others.
*Why*: the socket already proves its caller is the owner, and the TCP
fallback already keeps a token in its private port file. A token file would
need cleaning up after a crash, and events over the socket would break its
one request, one answer shape.
*Consequences*: built with slice 5 of M7 (`watch` connects to the server),
which also bumps `protocol` in `internal/server/wire.go`.

**D150: View-only transactions are not undo targets, and undo leaves view settings alone** (2026-12-18)
*Status*: partly overtaken by D151: "replay needs" the view settings; they stay for D109 and for re-running a script.
Amends D104, D109 and D115, and fixes what D99 meant to do.
- **The problem.** `layer use`, `frame use`, `layer solo|unsolo` and `onion`
  write a history entry (D104, D109), so they are the "latest transaction".
  After `px ...`, `layer add top`, `layer use top`, a plain `undo --any`
  (and the viewer's `u`, D99) reverts the `layer use` and leaves the drawing
  that was meant to go. The same entries make `diff` with no argument show
  nothing after a layer switch, and a later `layer use` by anyone turns the
  undo of an older header step (`layer opacity`, `region set`) into a
  conflict whose `--force` also reverts that `layer use` (D104's known cost).
- **View-only.** A transaction is view-only when every entry in it has no
  pixel deltas, no link deltas and no shifted slots, and its header delta
  differs only in `active_layer`, `active_frame`, `solo_layer`,
  `onion_before` and `onion_after`. It is decided from the deltas, not from
  op names, so a new op that only moves view state is covered. A run that
  also draws is not view-only and is undone whole, as before (D16).
  `light`, `symmetry` and the other header parts are document state, not
  view state.
- **Not targets.** `undo`, `undo --step` and `undo --any` pick the latest
  transactions that are not view-only, and `n` counts only those. `diff`
  with no argument takes the state before the latest transaction that is not
  view-only. A view-only entry never clears an author's redo stack (D50).
  Nothing else to undo is `no_history` as before, and its hint says that
  view changes are skipped. View-only entries stay in the log and in `log`,
  and they still bump the rev, so viewers and `watch` follow them (D92). To
  take one back, run the command again (`layer use main`).
- **Undo leaves view settings alone.** When an undo or redo compares and
  restores the header (D54), the five view keys are not compared and so
  never conflict. A step that changed one as part of other work (`layer rm`
  of the active layer makes the layer below active, D104) gets it back
  only when it still holds the value the step left; otherwise it keeps its
  current value. A key that would name a layer or frame the restored header
  doesn't have falls back: the active layer to the bottom one, solo to none,
  the active frame to the last frame. So apply-then-undo
  stays an identity for every op when nobody touched the view in between.
- **Not changed.** The settings stay in the document and in the log: the
  active layer and frame are inputs to the ops after them, so replay needs
  them (D132 slice 4), and D109 wants them shared between viewers.
*Why*: the alternatives were worse. Moving the settings out of the document,
as `look` keeps its last rev in `.pixopher/state` (D116), changes the file
format and loses them from replay. An `undo --view` flag would only restore
what one `layer use` sets again, and a person pressing `u` should not need to
know it exists.
*Consequences*: built the same day, with a roadmap item in M7 (D99's viewer is
where it shows). `history.Chain` knows which entries are view-only
(`Chain.ViewOnly`), `doc.View` names the five settings, and the engine's
undo identity test expects `no_history` from a step that only changes them.
A redo can move the active frame with its frame (D105) even after a later
`frame use`, since the setting still held what the step started from. Tests: `undo` after `layer use`, `solo` and `onion` reverts the drawing; the
redo stack survives a `layer use`; `diff` after a `frame use`; undoing
`layer opacity` after another author's `layer use` is no conflict; `layer rm`
of the active layer undoes back to the same bytes, with and without a view
change in between. cli.md says so under "Undo and redo rules".

**D151: Replay and timelapse run from deltas; logged lines are for captions** (2026-12-18)
*Status*: current.
Settles which of two replay models the log serves. D34, D42 and D85 describe
replaying the logged lines; D50, D115 and D150 describe rebuilding from
deltas. Only one of them can be the model.
- **Deltas are the model.** `history.At` (D115) rebuilds the document at any
  rev from the entries' `undo` data, and `restore`, `replay` and
  `export --timelapse` (M7 slice 4) walk the chain with it. Undo and redo
  entries have deltas of their own (D50), so a replay shows mistakes and
  their reversal like any other step.
- **Logged lines are text, not code.** `ops` feeds captions (`log`, `watch`,
  the viewer, `--captions`) and tells a person or an agent what was done. No
  command runs them again. A change to how an op draws (D69, D94, D119) or to
  a default (D42) therefore cannot change what an old log replays to.
- **What D42 still guards**: a script someone runs again with `run`, or an
  agent that copies a line from a log. Their result follows the binary that
  runs them, so a default stays public API.
- **A rebuilt rev must equal the saved one.** `TestHistoryAt…` (D115) is the
  check.
*Why*: re-running lines would tie every old log to the code of the day it was
written, and each fix to an algorithm would quietly redraw history. Deltas
carry the pixels themselves. The cost is that a log says what happened and
cannot be run to draw it somewhere else; `export` and `run` scripts cover
that.
*Consequences*: file-format.md and live-view.md say "captions" where they
said the lines power replay. D150's wish to keep the view settings "for
replay" is not needed any more; they stay in the document because D109 shares
them between viewers and because ops read the active layer when a script is
run again.

**D152: Two secrets, with different jobs** (2026-12-18)
*Status*: current.
D14, D133, D139, D148 and D149 each say "the token" for something else.
- **The run token** is made once per `serve` run (D139) and guards the
  HTTP listener: the page's data routes, `/events` and the write (D148). It
  is never written to a file. The `events` request over the socket (D149)
  hands it to `watch`, which is why a client needs to be able to reach the
  socket first.
- **The port-file token** exists only in the TCP fallback (D133). It is made
  for each served document, lives in the `.port` file that only its user can
  read, and each request over that connection carries it. It stands in for
  what the Unix socket gets from its directory's permissions, and it takes no
  part in HTTP.
- **The socket is the proof of the owner.** On a Unix socket nothing is
  sent, and D149's "no token is written to a file" means the run token.
*Why*: a TCP port is open to every local user, so it needs a secret the
socket does not. Making the HTTP token the same secret would put it in a file
that survives a crash.
*Consequences*: docs only. live-view.md and architecture.md name which token
they mean.

**D153: What an op is, and a list of the commands that are not** (2026-12-18)
*Status*: partly overtaken by D160: there is a fourth reason not to be an op.
D5 says every command comes from the registry; D35, D50, D58, D116 and the
rest made exceptions one at a time.
- **An op** reads or changes **one document** through `Apply` or `Observe`,
  and everything it needs is in its arguments. The CLI, `run`, MCP, `schema`
  and `guide` are generated from it.
- **A command is not an op** when it does one of these: it works on the
  history log and not through `Apply` (`undo`, `redo`, `log`), it needs a
  file or process outside the document (`export`, `look`, `use`, `serve`,
  `watch`, `version`), or it runs other commands (`run`).
- **The list** is fixed in `nonOpCommands` in `internal/cli`, and a test fails
  when a command outside the registry is added without it. A new entry needs
  its own decision that names the reason.
- **They are still described by specs.** `undo`, `redo` and `log` parse their
  arguments with `ops.Split` and `ops.Build` (D50), so help, `schema` and
  the guide can list them, and MCP exposes them as `pixopher_history`.
*Why*: "never hand-write a cobra command for something that should be an op"
has no force without a test and a definition. The three reasons are the ones
every past exception used.

**D154: Checkpoints are entries of their own, and restore is a normal step** (2026-12-19)
*Status*: current.
Builds M7 slice 4's `checkpoint` and `restore` (D132) on the delta model of
D151.
- **A checkpoint takes a rev.** `checkpoint <name>` appends one entry with
  `"kind": "checkpoint"`, a new optional `"name"`, `"ops": []` and empty
  deltas. It has to take a rev of its own: `history.Build` keeps an entry
  only when its rev is below the one after it, so an entry that shared the
  rev of the step before would push that step out of the chain. The rev bump
  rewrites the document, as a view-only step does (D150); D32's "a step that
  changes nothing writes no entry" doesn't apply to it. The format stays
  `pixopher = 1` (an optional key).
- **Undo and redo skip it**, like undo and redo entries, and it doesn't clear
  a redo stack. `history.At` reverts it as a no-op.
- **Names**: 1 to 64 printable characters, no space at either end, not only
  digits, so `restore 12` always means a rev; else `usage` with `"arg":
  "name"`. A name used again moves to the new rev with a warning; `restore`
  takes the newest checkpoint of that name in the effective history, so one
  on an abandoned branch is gone with it.
- **No snapshot.** The snapshot every 100 revs in file-format.md is for
  `log --compact`, which drops deltas. `At` walks back from the document, so
  until compaction exists a snapshot only makes the log bigger.
- **Restore is a normal step.** `restore <name|rev>` rebuilds the rev with
  `history.At` and writes one entry with no `kind`, `"ops": ["restore 12"]`
  and the deltas from the document to that rev, made through an `ops.Ctx`
  (links taken away, pixels cleared, the header set, the old pixels and links
  written back, D106) so they are recorded like any op's. Plain `undo` takes
  it back; a new kind would make it impossible to undo. The line is a
  caption (D151): `restore` is not a script command and nothing runs it.
- **View settings stay**, as undo leaves them (D150), with D150's fallback
  when one names a layer or frame the restored rev lacks. Restoring rev n
  therefore gives the document of rev n apart from rev and view settings,
  and undoing the restore gives back the bytes before it (the test).
- **Errors**: a rev above the document's is `out_of_bounds`; an unknown name,
  or a rev the log can't reach, is `no_history`, both with `"arg": "to"`. A
  restore that changes nothing writes nothing, and the result gains
  `"restored"`; a checkpoint's gains `"checkpoint"`.
- **Not ops (D153).** Both work on the history log rather than through
  `Apply`, the first of D153's reasons, so they join `nonOpCommands`.
- **Forwarded.** `engine.Backend` gains `Checkpoint` and `Restore`, the
  socket protocol two requests, and its number goes from 2 to 3; the bump
  D149 planned for `events` becomes 3 to 4. The `tx` event gains `name` for
  a checkpoint.
- **Restore to here** in the web viewer is `POST /api/restore?rev=n`, as
  author `viewer`, off with `--read-only` (D148).
*Why*: an entry of its own keeps every reader of the chain (undo, `At`,
`log`, viewers) working unchanged, and a normal step for restore gets undo,
conflict checks and events for free.
*Consequences*: `log` prints `checkpoint 'name'`, `watch` and the viewer
caption it the same way, and `log --json` has `kind` and `name`.

**D155: What a timelapse shows** (2026-12-19)
*Status*: current.
Settles `export --timelapse` (M7 slice 4) where live-view.md and cli.md
predate D151 or disagree.
- **A step is the finest grain.** The log has deltas per entry, not per op,
  and no command runs the logged lines again (D151), so "one frame per op"
  can't be built. The default is one frame per entry (a step); `--per-tx`
  shows one per transaction, replacing live-view.md's `--per-step`, which
  meant that. The first frame is the document at `--from`.
- **`--per-pixel`** draws a step in up to 32 frames, its pixel deltas a
  group at a time in the log's order (layer, frame, row, column). One frame
  per pixel would make a fill of a 256x256 canvas 65,536 frames.
- **Time**: a frame shows `1/fps`, rounded to the whole hundredths of
  a second a GIF stores, so the default 12 fps gives no rounding warning.
  `--fps` is 1 to 50. A frame that looks exactly like the one before
  (caption included) is merged into it, so checkpoints and view changes
  don't stall the animation. `--hold-last` (default 2s) is added to the last
  frame.
- **`--duration`** (default 20s, `0` for none) caps the frames before the
  hold at `duration × fps`: longer histories keep that many states, evenly
  spread with the first and last among them, and say so in a warning. The
  states are picked before anything is drawn, so a long history costs only
  the frames kept.
- **What is drawn**: the composite of the visible layers of each rev's active
  frame (D105), or `--frame n`; a frame the rev doesn't have is empty. The
  canvas is the largest size of the revs shown, the art at the top left, as
  `resize` keeps it.
- **Captions** (`--captions`): a strip under the art reading the rev and the
  entry's message, else its logged lines (`4 details`, `7 px 1,1 ink`), in
  Spleen 5x8 at a font scale of `--scale / 4`, at least 1, with a font pixel
  of margin, light on dark, cut with `...` to fit. D80's "the same
  `--scale` as the frame" fits about 6 characters under a 32-pixel sprite;
  a quarter keeps glyph edges on the art's pixel grid and fits about 25 at
  `--scale 8`. The colors are fixed, so the bytes don't depend on the
  document.
- **Walking forward.** `history.Walk` rebuilds the start with `At` and then
  applies each entry's After deltas, the mirror of `At`'s revert, so a
  timelapse costs one pass over the log. A test checks every rev it passes
  through against `At`.
- **Font**: `third_party/spleen` holds the unchanged BDF and its license;
  `TestSpleenTable` writes `internal/render/spleen.go` from it with
  `-update` and fails when they drift. Release archives ship the license as
  `LICENSE.spleen`, and the README credits it.
*Why*: these are the readings that D151 leaves possible and that keep the
output deterministic.
*Consequences*: the M7 golden test runs the M2 character scripts and
compares four timelapse GIFs (captions, `--per-pixel` with a short
`--duration`, `--per-tx`, a `--from`/`--to` range). `engine` imports
`render`.

**D156: Replay plays in the terminal; the viewer's Record waits** (2026-12-19)
*Status*: partly overtaken by D157 and D159: Record and a replay in the viewer came in slice 7 of M7, without a flag of `replay`.
Settles `replay` (M7 slice 4) and what of D148's slice-4 list is left.
- **Terminal only.** `replay` hands the model of `watch` (D92) a player that
  walks the history forward with `history.Walk` (D155) and sends the
  document at each rev, with the log up to it for the caption bar, so the
  flash and the captions work as when watching live. It never writes: there
  is no `u`. It needs a terminal, like `watch`.
- **Speed**: at `1x` each step shows for half a second; `--speed` takes `2x`,
  `0.5x` or a bare number, from 0.1 to 100. The entries' timestamps are not
  used: they are whole seconds, and an agent's steps come in bursts.
- **Range**: `--from` defaults to the oldest rev the log reaches and `--to`
  to the document's, checked as `export --timelapse` checks them. `--mode`
  is `watch`'s. A document can be named as the positional argument or `-f`.
- **No `--tui`.** live-view.md had `replay` stream to an open web viewer by
  default and `--tui` force the terminal. Streaming needs a new public
  `/events` type and viewer code, and the user chose to leave it out of this
  slice. When it comes it is a flag of its own, so that `replay` keeps
  meaning the terminal.
- **Deferred, with a roadmap line in M7**: the web viewer's Record (a GIF or
  WebM recorded in the page, or a server route for `export --timelapse`) and
  replay streamed to the viewer. "Restore to here" is built (D154).
- **Not an op (D153)**: it needs a terminal, like `watch` (D153's second
  reason), so it joins `nonOpCommands`.
*Why*: the terminal viewer already does all of it once fed revs, and a
fixed step time gives a replay that reads the same whatever the log's clock
says.
*Consequences*: `tui.Run` and `tui.Replay` share the program setup, and
`tui.Player` is tested without a terminal.

**D157: How `watch` follows the server, `watch --no-server`, and a slice 6 for M7** (2026-12-20)
*Status*: partly overtaken by D158: the flag is `watch --no-stream`, and `u`/`U` still go through the server.
Carries out D149 for slice 5 of M7, and adds to D132's slices.
- **Both sources.** `watch` keeps following the file (D92, D97) and adds the
  event stream on top. Write-through keeps the file current, so a server that
  stops leaves no gap, and a re-read at the same rev changes nothing.
- **Strokes are a preview.** `op` events are painted on a copy of the
  document read; `tx`, `reload` and the end of the stream settle them and
  ask for a read, which replaces the copy. A read of the same rev before
  that keeps them, so a `--poll` tick doesn't wipe a paced run. Strokes for
  a canvas of another size, or a layer or frame the copy lacks, are left to
  that read. Bursts of `op` events reach the model as one message, so they
  cost one redraw.
- **The `events` request is answered without the document's turn**, which a
  paced run holds, and with the same port-file token and path checks as a
  write. Its reply is the stream address of that one document, with the
  run token and `file`. The protocol is 4. The server answers on its
  sockets only once its HTTP listener is up.
- **Reconnect**: while no server is followed `watch` looks again every
  second, so a `serve` started later is found.
- **A server it can't use** (another build, a refused token) leaves `watch`
  on the file, with `restart serve to stream` in the header, rather than
  failing as commands do: reading the file is safe whichever build wrote it.
- **`watch --no-server`** follows the file only and writes `u`/`U` directly,
  as the flag means for every other command. It is how to watch without
  making paced runs wait.
- **Slice 6**: the cap on the pacing of one `run` and the `look` labels,
  then one manual pass on real terminals, and then 0.3. The web viewer's
  Record and a replay streamed to it stay as the last box of M7, which 0.3
  doesn't wait for.
*Why*: the live strokes are what a terminal viewer gains from the server;
the file already updated it within about 30 ms. Following both sources costs
an occasional extra read and needs no switch-over code. Now that `watch`
makes `--pace` take effect, the cap on it matters before a release.
*Consequences*: `server.Stream` reads the event stream and `server.Event`
decodes it; `cli` turns events into `tui` messages, so `tui` imports nothing
new. The `--no-server` undo of a served document is `locked`.

**D158: `watch --no-stream` replaces `watch --no-server`** (2026-12-21)
*Status*: current.
Changes one bullet of D157 before 0.3 ships it.
- **`watch --no-stream`** stops only the event stream: `watch` follows the
  file, and paced runs don't wait for it. `u`/`U` still go through a running
  server, as every write to a served document must. `watch` has no
  `--no-server`.
*Why*: the reason to turn the stream off is to keep paced runs fast, and
D157's flag also sent undo around the server, where the lock refused it
every time. A flag named for the stream says what it turns off; reusing
`--no-server` with another meaning would have made it mean two things.
*Consequences*: a viewer that must never touch the server has `--read-only`
for its writes; its reads of the file never needed the server.

**D159: The viewer records with the server's timelapse, and replays in the page** (2026-12-21)
*Status*: current.
Settles the Record and replay left by D148 and D156, in slice 7 of M7, and
ships them in 0.3.
- **The server makes the recording.** A new route of the viewer's,
  `GET /api/timelapse.gif`, answers the GIF of `export --timelapse` with
  the flags of the same names (`from`, `to`, `per`, `captions`, `scale`,
  `fps`, `duration`). `engine.TimelapseGIF` holds the checks and the
  encoding, and the command and the route both call it, so the bytes are the
  same. The route is a read: no lock, and `--read-only` allows it. Rejected:
  WebM from the canvas with MediaRecorder (video codecs blur the hard edges
  of pixel art, Safari makes MP4, and no Go test can check it) and a GIF
  encoder written again in the page's script (a second encoder that can
  drift from the first).
- **What it covers**: **Record** notes the rev it starts at and **Stop**
  saves from there to the newest rev; **Save timelapse** saves from the rev
  shown, or the whole history when live. A step is the finest grain
  (D155), so a paced run's strokes show as the steps they land in.
- **A replay plays in the page.** The **Replay** button walks the revs of
  the log over the existing `/frame.png?rev=`, flashing the pixels that
  changed and captioning from the log the page holds. `/events` gets no new
  type, the socket protocol stays at 4, and `pxo replay` stays the
  terminal's, with no flag to push to a viewer. Rejected: a `replay` event
  sent to every viewer (public API, and mixed with live strokes and pacing)
  and showing the timelapse GIF in the page (no pause, no step, no flash).
*Why*: one source of pixels, as D148 wants, and a Go test can hold the
route to the golden GIF of the CLI. A replay the page drives needs no
public change and fits the scrubber it already has.
*Consequences*: `engine` imports `export`. An agent can't start a replay in
the viewer; if one should, that is a new event type and an entry of its
own. Each step of a replay rebuilds its rev from the newest one, so a long
history replays more slowly.

**D160: How pixopher describes itself: `schema`, `guide`, `help` and `docs`** (2026-12-22)
*Status*: partly overtaken by D161: `internal/command` assembles the catalogue, not `cli`.
Builds slice 1 of M8 on D5, D42, D96, D142 and D153.
- **`schema` has a shape of its own**, given in cli.md: commands with an
  ordered list of arguments in pixopher's types, each type explained once,
  and the common flags as named sets. Rejected: JSON Schema per op (it has
  no positional order or repeat groups, and is larger), and both at once
  (two public shapes, with no user for the second yet).
- **`schema [command...]`** prints everything, or only the named commands.
  Rejected: always everything (about 70 KB), and an index by default (tools
  would need a flag to get the schema).
- **It covers every command that has a spec**, `run`, `checkpoint`,
  `restore` and `replay` included, not only the five the roadmap named.
- **`docs --markdown <dir>`** keeps the name from D96. The pages are
  committed in `docs/reference`. Rejected: one combined file with the pages
  built in CI, and pages built only in CI, where nothing would show what a
  change does to them.
- **`help <command>`** prints that same page, and `--help` stays short.
- **A fourth reason not to be an op**: the command describes pixopher itself
  and reads no document (`schema`, `guide`, `docs`).
- **Generated files carry a marker**, and `docs` and `guide --install`
  replace only files that have it (`file_exists` otherwise).
*Why*: every form reads one catalogue of specs, so they can't disagree.
`cli` assembles it, since the specs outside the registry live there, and
`internal/guide` renders it, so the MCP server can reuse it.
*Consequences*: renaming a key of `schema` is a breaking change. A golden
test of the whole schema also guards every op's defaults (D42).

**D161: The MCP server: ten tools, typed fields, and `outside_root`** (2026-12-22)
*Status*: partly overtaken by D164 (`pixopher_import` is an eleventh tool) and
D166 (`pixopher_list` is a twelfth, and `pixopher_export` saves palettes), and
extended by D171 (`pixopher_autotile` is a thirteenth).
Builds slice 2 of M8 on D13, D50, D58, D116 and D160.
- **Ten tools**: the eight planned, `pixopher_read` and `pixopher_guide`.
  With eight, an agent could not list the palette or run `diff`, and the
  guide was only a resource, which many clients never show to the model.
  Rejected: only the guide added, with the palette in `info` (the rest stays
  out of reach, and `info` differs from the CLI's), the eight alone, and one
  tool per command (about 80, which fills the context).
- **Typed fields, one per argument**, generated from the specs, with `_` for
  `-`. Rejected: one string of CLI flags (clients can't check it), and a few
  typed fields plus a string (two ways to say the same thing).
- **Results are the `--json` line as text**, errors included; `show` gives
  the grid as text and `look` the image and its line. Rejected for now:
  `structuredContent` with output schemas, which can be added later without
  breaking anything, and the CLI's human text.
- **A new error code, `outside_root`**, for a path outside `--root`.
  Rejected: `usage`, which looks like a typo, and `io`, which looks like
  something to retry.
- **`internal/command`** holds the specs and the work of the commands outside
  the registry, and assembles the catalogue (D160), because `mcp` can't
  import `cli`.
- **`mcp` is not an op** because it needs a process outside the document
  (D153), like `serve`.
*Why*: the tools stay few and are derived from the specs, so they can't drift
from the commands.
*Consequences*: tool names, field names and what they return are public API,
held by a golden test. Renaming an argument of a command now also renames a
field.

**D162: `lint config`, `region_lights` and what `info` says of them** (2026-12-22)
*Status*: partly overtaken by D168: `highlight` and `outline --selective` follow
the region lights.
Builds slice 3 of M8 and settles the shapes D143 and D145 left open. The
user chose all four on 2026-12-22.
- **`lint config <set|reset|disable|enable> <name> [<value>]`** is one op
  whose first argument is the action, because op names have at most two
  words. Rejected: `lint config <key> <value>` (turning one rule off means
  rewriting the list, and "default" becomes a reserved word), and a flag per
  key (every new threshold is a new flag). `set` refuses 0, which the file
  reads as "the default".
- **`allow_alpha` holds palette indices in memory and names in the file**, so
  a rename keeps the permission. Undo merges the palette apart from the rest
  of the header, so it carries the list across by key, and compares it by
  key. A step that added a color someone has allowed since can't be undone
  (`undo_conflict`), as with a ramp's step. The other way round, undo that
  brings back a permission for a color removed since leaves that color out.
- **`region_lights = [["face", "right"], ["hat", "left"]]`** in `[meta]`, a
  list, because `shade` lets the first region win where they overlap.
  Rejected: an inline table or a section of its own, which sort by name and
  lose that order.
- **A later `shade` uses the stored region lights**, as it does the
  document's light, and `--region-light none` forgets them. Rejected: only
  lint reads them (shading again contradicts the file), and storing what the
  last call used (shading the hat's layer forgets the face).
- **`info` gains `region_lights` and `lint`**, left out when empty, so older
  output is unchanged. Without `lint`, an agent on MCP could change the
  settings and never read them.
*Why*: see each point.
*Consequences*: `highlight` and `outline --selective` still know one light.

**D163: Palette files: `load` keeps what is drawn, its line holds the colors, and names are words** (2026-12-22)
*Status*: partly overtaken by D164: how `--remap` finds the closest color; and by
D167: which ramps a load keeps, and that `--remap` matches a ramp as a whole.
Builds slice 1 of M9 on D53, D56, D144 and D153. The user chose the first
three on 2026-12-22.
- **`palette load` replaces the palette and keeps the colors the drawing
  uses**, so nothing changes how it looks; `--remap` repaints the drawing with
  the closest new colors. Rejected: only adding (the 16 default colors would
  stay in every palette), always repainting (one command visibly changes a
  finished drawing), and refusing while the drawing uses other colors.
  The source's names win over the document's: a palette that says `#ffcd75=gold`
  gives you `gold`. What a load takes away unasked (a ramp drawn with, two
  drawn colors that became one) is a warning.
- **The logged and forwarded line holds the colors**, as a list that is also
  a form of the argument: `palette load '#1a1c2c=ink,#b13e53'`. The command
  reads the file. Rejected: the file's name with the colors in a second flag
  (two things that can disagree), and only the path (a server has another
  working directory, `mcp` has a root, and the file can change).
- **Generated names are color words** (`dark_red`, `dark_red_2`), for `tidy`
  and for colors that a file doesn't name. Rejected: the hex value with
  another prefix (says nothing new, and is wrong after `palette set`), and
  numbers (short, but you have to look each one up).
- **`.ase` is read as Adobe swatches or as an Aseprite sprite**, by its first
  bytes, and written as Adobe swatches, which is what palette sites offer
  under that extension.
- **`palette save` is not an op** (D153): it writes a file outside the
  document. It joins `nonOpCommands`, which now lists commands in a group too.
- **Undo reads a doubled key as the key it came from**, so steps from before
  a `palette widen` can be undone after it. D56 gave that up for palette
  steps; carrying the keys over costs a few lines and keeps one author's widen
  from blocking another's undo.
*Consequences*: `import` takes its palettes through the same argument. The
lines of `palette load` are long, about 20 characters per named color.

**D164: Import: two commands, references as a layer field, and a match that favors hue** (2026-12-23)
*Status*: partly overtaken by D166: the logged line holds the image's name, not
its path, and `Creator.Create` returns more than warnings.
Builds slice 2 of M9 on D153 and D163. The user chose the first four on
2026-12-23.
- **The closest color counts lightness half** in OKLab, for `palette load
  --remap` and every import with a given palette. Plain OKLab turned a blue
  into a purple gray because that was as dark. Rejected: plain distance, and
  matching ramp to ramp (needs ramps on both sides, which an image doesn't
  have). *Cost*: two shades of one hue become one color a little more often.
- **`--pixelate` takes the median of each block**, keeps the proportions and
  fits inside the size given. Rejected: the most frequent color (noise in
  photos), and the average (blurs edges and makes up colors). The pixel of the
  block nearest to the median is used, so no color is made up here either.
- **A reference is a layer field**, `reference = true`, set by `layer import
  --reference` and `layer reference`. It also locks the layer. Rejected: a
  locked layer left out of export (would drop finished layers people lock), and
  a naming rule. Viewers show it; exports, lint and `--composite` don't, so
  what an agent measures is what is exported.
- **Two commands**: `import` creates a document, `layer import` adds a layer
  and works in scripts. Rejected: one `import --as-layer`, which is two
  commands in one with flags that exclude each other. MCP gets one new tool,
  `pixopher_import`.
- **The logged line holds the image's path, not its content**, unlike
  `palette load`: an image is too large for a line. The bytes go to a server
  beside the line, which takes the socket protocol to 5. No logged line is run
  again, so nothing needs the file later.
- **`import` takes the document's name as a required argument.** A default can
  be added later without breaking anyone; taking one away could not.
- **Defaults differ**: `import` keeps the image's colors, `layer import`
  matches the document's palette, so adding a layer never grows a palette
  unasked.
*Consequences*: `Creator.Create` returns warnings. `ops.File` is the kind of
argument for anything else that is read from disk and too large to log.

**D165: JPEG at full color resolution, `--bg` everywhere, and ICO sizes that must fit** (2026-12-23)
*Status*: partly overtaken by D166: `--format jpeg` works too, and every warning
comes once per export.
Slice 3 of M9, on D8 and D83. The user chose the first four on 2026-12-23.
- **JPEG has its own encoder**, `internal/jpeg444`, based on Go's `image/jpeg`
  with the color subsampling taken out. It is our code to change, and keeps
  Go's license file. Go's always stores color at half resolution.
  On a noise test at quality 95 the average error was 46 of 255 at scale 1 and
  21 at scale 3, against 1 to 2 at even scales, because an art pixel that is an
  odd number of pixels wide shares its color with its neighbor. Rejected: Go's
  encoder with advice to use an even scale, and refusing odd scales. *Cost*:
  about 800 lines of code to keep, and larger files.
- **`--bg` works in every format**, as one step before encoding, and must be
  opaque. Rejected: JPEG only, and all but svg and json. A timelapse doesn't
  take it.
- **An ICO needs `--sizes`.** A default can be added later, not taken away.
  Rejected: the standard sizes that fit (a 32x32 drawing would silently get no
  16), and the canvas size alone.
- **An ICO needs a square canvas.** Rejected: centering on a square, and
  entries that aren't square, which viewers stretch.
- **A size that isn't a multiple of the canvas is `usage`**, unless
  `--resample nearest` is given, which adds a warning. The flag was in the
  export spec but not in the grammar of cli.md.
- **`--format` says `jpg`**; `.jpeg` works as an extension.
- **`--scale` with an ICO is `usage`**: `--sizes` says the same thing better.
- **The JPEG warning comes once per export**, not once per file.
*Consequences*: nativewebp takes palette colors through premultiplied alpha and
rounds them down, which changed 3% of half see-through colors. `export.WebP`
hands it colors that round back to themselves, and a test checks every value
with every alpha.

**D166: What import reports, listing documents, and small rules of export** (2026-12-23)
*Status*: current.
The first slice of clearing the open questions before 0.5, on D161, D164 and
D165. The user agreed to all of it on 2026-12-23.
- **`import` adds `size`, `scale` and `colors` to its JSON**, and the same to
  its text. `scale` is there only with `--detect-scale`. Rejected: the text
  only (agents read the JSON), and leaving it to `info` (a second call, which
  can't tell the scale).
- **`pixopher_list` is a tool of its own**, `{"ok", "documents", "warnings"}`.
  Rejected: a resource (many clients never show those to the model), and a
  command of `pixopher_read`, which needs a `file`.
- **`pixopher_export` saves a palette** when `out` has an extension that only a
  palette has. `.png` stays the drawing. Rejected: a tool for it, and
  `pixopher_read`, which writes nothing.
- **The guide over MCP is the same one**, after a table that maps commands to
  tools; only the pages of commands differ. Rejected: a second guide, which
  would say everything twice and drift.
- **`pixopher_export` keeps the timelapse.** A tool of its own would save
  nothing, because clients load every tool, and it would break calls.
- **`palette save` writes `.png`**, one pixel per color, which `palette load`
  already read.
- **`--scale` with a json is `usage`**; it was ignored. An option that does
  nothing is `usage` everywhere else.
- **Several documents need `--out`.** Taking the last argument as the output
  would be new grammar, and can still be added.
- **An error about one of several documents starts with its path.**
- **`--format jpeg` is `jpg`**, and **`--sheet` takes WebP**. A JPEG sheet
  stays `usage`, because its blur crosses from one frame into the next.
- **The log has an image's name without its folder.** People share the log with
  the document. Errors about its content say the name only as well, so they are
  the same with and without a server.
- **`import` keeps asking for the new document's name.** Rejected: the image's
  name, which makes a file nobody named.
*Consequences*: `Creator.Create` returns `ops.Made`, with the warnings and what
import reports.

**D167: `changed` is what looks different, undo by parts of the header, and ramps in loads** (2026-12-23)
*Status*: partly overtaken by D168: `run` reports the ramps it made.
The second slice of clearing the open questions before 0.5, on D53, D54, D60,
D163 and D164. The user agreed to the first seven on 2026-12-23.
- **`changed` and `bbox` count the pixels whose color differs**, as `diff`
  does. The undo record still keeps every pixel whose entry moved, so the two
  are separate. This changes what a documented field means, before 1.0.
  Rejected: a second field (two counts to explain), and leaving it (hundreds
  of pixels reported for a drawing that looks the same).
- **`ramp gen` adds `"ramp": {"steps": [keys], "base": n}`**, the form of
  `palette list`.
- **`palette load` keeps a ramp whole when two of its steps are drawn**, and
  `--remap` matches a ramp's steps together so that they stay apart. *Cost*:
  the new palette can hold a few colors nobody drew with.
- **`--remap` takes no pairs.** `recolor` does that, and pairs would be a second
  grammar for it.
- **`tidy --unused` removes ramps too**, without a flag of its own.
- **Generated names are not renumbered**, and stay unique per document.
- **A file's name is the caption of its `palette load`** when nothing else is.
- **Undo compares and restores each ramp, part and variant on its own**, and
  the lint settings, for every step and not only for `palette load`. Layers,
  frames and the rest stay one part, because they depend on each other.
- **What was made since and names something the step moved is a conflict**: a
  variant whose ramp or entry would be another one, and pixels, ramps and parts
  with a key that a load gave to another color. Without this, an undo changed
  colors silently. `--force` overrides it, unlike the clash of a key or a name
  in D54: the refusal names what would change, and the document stays valid.
- **An order of the palette is never a conflict.** It can't be seen, and a
  refusal over it could only be forced. Undo restores it while it is the one
  the step left.
- **`run`, and so MCP, doesn't report ramps.** One run can make several, which
  needs a list; that can be added later.
*Consequences*: the `bbox` of a log entry is the box of the undo record, and can
be larger than the one the command printed. Undoing a load that reused the key
of a color still compares the whole header.

**D168: What `lint fix` and `run` report, checkpoints in `diff`, and one light on request** (2026-12-23)
*Status*: current.
The last slice of clearing the open questions before 0.5, on D113, D116, D145,
D162 and D167. The user agreed to all of it on 2026-12-23, and chose what `run`
reports.
- **`lint fix` adds `"fixed": [{"rule": "orphan-pixel", "count": 3}]`**, `[]` when
  it changed nothing. The count is of what changed (pixels, or colors for the
  palette rules) and not of findings, because one finding of `stray-alpha` can be
  a hundred pixels.
- **`run` adds `"ramps": {"gem": {"steps": [keys], "base": 1}}` and `fixed`**, both
  left out when empty. `ramps` is read from the document at the end, so its
  keys are the ones to draw with next. A lone `ramp gen` keeps `ramp`.
  Rejected: nothing (one more call after each script), and a list per line (the
  largest shape to keep stable, and it would list ramps that a later line
  removed).
- **`lint` adds `"disabled": ["banding"]`**, left out when empty and with
  `--rule`; `look --critique` has it too.
- **`diff` takes a checkpoint's name.** It wins over a file of that name, unless
  the name ends in `.pxo` and the file exists. A base that is neither stays
  `no_file`, as before, and `from` stays `rev <n>`.
- **`--no-region-lights`** on `shade`, `highlight` and `outline --selective` leaves
  the stored region lights out of one call. Rejected: tying a light to a layer,
  a new form in the file that older versions could not open.
- **`lint fix --rule unused-color` removes unused ramps too**, as D167 decided for
  `tidy --unused`. `unused-color` no longer reports a color that is as the default
  palette has it, but the fix still removes it.
- **Turned down:**
  - `--/flag value`, to switch a flag off without deleting it: permanent grammar
    that agents gain little from, because they write each command from scratch.
  - `layer list`: `info` lists the layers, and the error says so.
  - Adding or removing one color of `allow_alpha`: the list is short, and the hint
    of `stray-alpha` spells it out.
  - Dropping the doubled cells of `diff --grid --json`: `cells` have both keys of a
    pixel, and `rows` only the new one.
*Consequences*: `light-inconsistency` still judges by the stored lights, so it can
report a layer that was lit with `--no-region-lights`.

**D169: The palette library: what ships, `palette library`, and `many-colors`** (2026-12-24)
*Status*: current.
First slice of M10, on D76, D82, D87 and D88. The user chose these on 2026-12-24,
except the last one, which was decided while building.
- **All ten candidates ship, with credit**: `pico8`, `axulart32`, `db16`, `db32`,
  `aap64`, `resurrect64`, `endesga32`, `endesga64`, `apollo` and `na16`. Only the
  first two have a license (CC0, CC BY 4.0). For the others the author's words are
  an invitation to use the palette, or there are none; `license` then says `free to
  use` or `none stated`, in the command as in `palettes/README.md`. A palette goes
  if its author objects. Rejected: only those with a license (nothing with 64
  colors, no muted one), and those plus the two whose author invites everyone.
- **Five of our own**: `gameboy` and `1bit`, and three moods of 8 colors, `ember`,
  `frost` and `pastel`.
- **`palette library [name]`**: without a name every palette in short (`name`,
  `title`, `colors`, `tags`, `good_for`, `by`, `source`, `license`, `ramp_names`),
  with one that palette with `key_width`, `entries` and `ramps` as `palette list`
  has them. `ramp_names` and `ramps` are two keys because they have two types.
  `pixopher://palettes` is the second form for all of them. Rejected: always
  everything (about 430 colors in each answer), and a `--full` flag.
- **`many-colors`** (info) starts above 1.5 times the side of a square with as many
  pixels, and always accepts 16 colors. When `max_colors` is set it replaces the rule, so there is no new
  key in the file. *Cost*: to loosen it you have to set a hard limit. Rejected: a
  key under `[lint]`, which older versions could not open, and no rule.
- **`shade` takes a color in several ramps as a step of the one whose base it is**,
  and only then of the first by name. Palettes share their light and dark colors
  between ramps, and white fur took the pink shadow of whichever ramp came first.
*Consequences*: names and keys of the built-in palettes are what scripts draw
with, so changing one later breaks scripts.

**D170: The animation helpers: grammar, missing frames, and `compared` in `look`** (2026-12-24)
*Status*: current.
Second slice of M10. The user chose the first four on 2026-12-24.
- **One grammar**: layers are positional and may be several, the way is `<dx,dy>`,
  and `--frames` is always a set of frames that exist (`0-3`, `2`, `tag:walk`,
  `all`). `anim blink` takes the part and then every eye. Rejected: a count of
  frames for `anim` and a range elsewhere (one flag with two meanings, one eye per
  call), and adding the frames that are missing (a typo makes many, and the step
  can't be undone under a later frame step). An error can become a feature later.
- **`anim breathe` sinks the upper part by a pixel**. Rejected: also growing a
  column wider (doubles an eye on a character), and rising (needs room above and
  thickens lines).
- **`layer import --frames` adds the frames the document lacks**, empty and with the
  GIF's timing, and a shorter reference repeats. Rejected: holding the last
  picture (a cycle freezes), never adding (a new document would get one picture),
  and requiring equal lengths.
- **`look --json` has `compared: {"rev", "frame"}`**, and frames are paired by
  their picture when their number changed. The rev is there because a new frame is
  compared with one of the same document. Rejected: following the log (exact, but
  it has to follow undo, redo and tags), and only naming the frame.
- **`tag:<name>` in a set of frames is all frames of the tag**, for `cel link` and
  `cel unlink` too, where it was the first one. Decided while building, and the
  user confirmed it.
- **`tween` starts from the first frame's picture**, the other helpers from what each
  frame has. Decided while building: a tween is tuned by running it again, and the
  others are combined.
- **A step that changed the number of frames is a frame step for undo**, whatever its
  lines are. `layer import --frames` is always a layer step, and also a frame step
  when it added some: a step before it then stays blocked after its layer is
  removed. Decided while building; it extends D105.

**D171: Tile mode, and what `tileset autotile` reads and makes** (2026-12-24)
*Status*: current; extended by D173 (`--preview`).
Third slice of M10. The user chose the first four on 2026-12-24. It replaces the
sketch `new --tile` with `tile = true` that drawing.md had.
- **`[meta] tile` is a direction**, `"x"`, `"y"` or `"xy"`, set by `new --tile` or
  the op `tile <off|x|y|xy>`. Ground seen from the side repeats left to
  right only, and a yes or no can't say that. Older versions can't open a file that
  has the key. Rejected: on or off (`true`), and two keys, `tile_x` and `tile_y`.
- **Autotile reads five tiles in a row**: island, column, row, cross, fill. Rejected: one
  big island with a cross beside it (its sides must also repeat with themselves), 13
  separate pieces (over twice the drawing), and 4 pieces that are turned (the light
  turns with them).
- **Its result is a new `.pxo`**, which can be touched up, linted and viewed. Rejected: a PNG with
  a JSON map (none of these), and tagged frames in the same document (the pieces would
  have to be frames, and lint takes the tiles for an animation).
  *Cost*: running it again replaces the touch-ups, so that needs `--force`.
- **`wang16` is the 4 sides**, and a corner between two of them comes from the cross. It
  can't know the diagonal neighbor, so either bends or wide areas are wrong. The user first
  chose `fill`, which broke the outline inside every bend, and changed it on seeing a map.
  *Cost*: a wide area has a notch where four tiles meet; `blob47` is for those. Rejected: the 4 corners, for which a game must draw its
  tiles half a tile off its map, and both, as `edge16` and `corner16`. A corner template can
  still be added under its own name.
- **Masks** go clockwise from the top with `n` as bit 0, the tiles are in the order of
  their masks, and `--json` names the neighbors of each. Decided while building; there is no
  single standard, and the names spare a reader from the bits.
- **`tileset autotile` is outside the op registry**, like `export`: it reads one
  document and makes another, which no op does. `new` and `import` read none, and
  an op changes the one it is run on. Over MCP it is a tool of its own,
  `pixopher_autotile`.

**D172: `changed_frames` in `look`, and flags for markers, a breath's row and ramps by name** (2026-12-24)
*Status*: current.
From the open questions settled before 0.6. The user agreed to each fix, and the shapes and
names were chosen while building.
- **`look --json` has `changed_frames`**, a list of frame numbers beside `compared`: every frame
  that looks different than at the last look, and new ones. `[]` means none, and it is absent
  when there is nothing to compare with. Rejected: objects with a pixel count for each frame (nothing
  needs the count, and `look --frame` gives it), and making `changed` a total (it would stop
  matching the picture beside it). It uses the same pairs of frames as `compared`, so
  after frames were added it is the same guess.
- **`--move-markers` on `frame shift-layer`, `tween`, `anim bob` and `anim breathe`** means what
  it does on the transforms: all anchors in the area that moves, whatever layer they are for.
  Rejected: a flag that names the anchors (another meaning for the same need), and moving
  them always (scripts that set them by hand would break).
  *Cost*: two calls that move one figure move the anchors twice when both have it.
  `tween` sets the anchors from the first frame, because it does that with the picture.
- **`anim breathe --split-row`** is a row of the canvas, as every other coordinate is. Rejected:
  counting from the top of the figure, which nothing else does, and the name `--row`, which doesn't
  say what the row is for (the user renamed it before 0.6).
- **`palette load --remap --match-ramps`** is a flag of its own that needs `--remap`.
  Rejected: `--remap ramps` (`--remap` takes no value today, and scripts use it so), and making it the
  default (one name doesn't always mean the same colors).

**D173: `tileset autotile --preview`** (2026-12-25)
*Status*: current. It extends D171.
From the open questions settled before 0.6. The user agreed to a flag that writes a map; the
rest was chosen while building.
- **`--preview map.png` writes a PNG** beside the sheet, and `--json` has its path as `preview`, only
  when it was asked for. Rejected: a tile in `look` (which doesn't know that a document
  is a sheet, and forgets the masks), and a command of its own (it would have to read
  them back from the sheet).
  *Cost*: a sheet that was touched up by hand can't be shown as a map.
- **The map is always the same**, 18x11 cells, and has every tile of either template. Rejected:
  a map that the caller draws (a second file format for one picture), and a random one
  (output is deterministic).
- **Over MCP the map comes back as an image**, as the sheet of `look` does.

**D174: What the packages are called, and how each one installs** (2026-12-25)
*Status*: current. It carries out D15 and D146, and overtakes two parts of D101.
The user chose the first three.
- **Homebrew is a cask that removes the quarantine mark on macOS.** The
  binaries have no Apple signature, so macOS would refuse to start them.
  Rejected: a formula built from source (needs Go and our own publishing step;
  goreleaser has deprecated its formulas), a cask that only prints the
  `xattr` command (the first run fails), and signing (a yearly fee).
  *Cost*: the recipe skips a macOS check, and Apple may close that way.
- **The tap is `CeyhunBoran/homebrew-tap`**, so the command is
  `brew install --cask ceyhunboran/tap/pixopher`. Rejected: `homebrew-pixopher`
  (a repetitive command, and one tap per tool).
- **Packages name a GitHub noreply address** as maintainer. *Cost*: nobody can
  write to it; the homepage leads to the issues.
- **Names**: `pixopher` for the cask, deb and rpm, `pixopher-bin` in the AUR
  (its rule for prebuilt binaries), `ghcr.io/ceyhunboran/pixopher` for the image.
- **The archives hold completion scripts** for bash, zsh and fish under both names,
  because the cask and the AUR package install from the archive.
- **In the deb, rpm and AUR packages `pxo` is a link**, which halves them. Archives and the
  image keep two binaries.
- **The image is Alpine with `pxo` as entrypoint and `/work` as directory.** Rejected:
  `scratch` (a CI job that runs inside the image needs a shell).
- **A missing token skips the tap or the AUR** and doesn't fail the release.
- **`completion` is a command of its own in `cli`, not an op** (D153): like `version`, it is about the
  program and not a document. It replaces cobra's, which can only complete the root command's name.

**D175: Links, a log that can't be written, and edits from outside during a run** (2026-12-25)
*Status*: current. It extends the rules for writes and the log tail in D32.
Found by testing before 0.7. The user chose the first three.
- **A change through a symbolic link goes to the file it leads to**, with one lock and one log
  for every name. Rejected: refusing links (a shared sprite couldn't be edited where it is
  used), and replacing the link with a warning (the drawing splits in two).
  *Cost*: the log is not next to the link.
- **When a change to a document fails, nothing was written.** The log is checked before the document is written. If
  the append still fails, the command succeeds with a warning. Rejected: putting the old
  document back (that can fail on a full disk too), and an error with a detail that the
  document was written (a retry would make the change twice). *Cost*: the warning can be missed.
- **A file that another program changed while the command ran is `rev_conflict`**, and its change
  stays. Rejected: applying the script again on top (not what viewers saw), and
  keeping the other version in a backup file (more files to clean up).
  *Cost*: a paced run has to be repeated.
- **Undo entries with the wrong canvas width are refused, not repaired.** 0.3 to 0.6 wrote them when one
  undo went past a resize. They could be worked out from the step they undid, but nobody
  used those versions yet. *Cost*: such a log can't go back to the revs before the entry.

**D176: Repeated lint fixes, five ramp steps, and stricter reading** (2026-12-25)
*Status*: current. It overtakes "Not a promise of a fixed point" in D113, and settles the error code that D86 left open.
Found by testing before 0.7. The user chose the first two.
- **`lint fix` repeats until nothing is left to fix**, as one step, for at most 100 rounds.
  Rejected: saying in the docs that a second run can find more, and only a warning.
  *Cost*: a pixel can change further than the first finding asked for. It counts once.
- **`ramp gen` makes five steps by default**, not four, so there are two below the base and a
  selective outline stays darker than the shadow. Rejected: a lint rule for it, and only a
  better guide. *Cost*: one more color per material, and scripts without `--steps` give other colors.
- **`anchor rm --frame` on a frame without its own position is `unknown_anchor`**, naming `frame`.
- **A key of a `.pxo` file in another case, and an unknown `blend`, are `parse_error`.** Before, which of
  two such keys counted was random. *Cost*: a hand-edited file that opened before may not now.
- **Checkpoint names and authors must be UTF-8**, else `usage`: the log is JSON and would keep another name.
- **`mcp` answers a line that is no message** with JSON-RPC -32700 or -32600 and goes on, batches included.
  The end of the input ends it only once every call is answered.

**D177: `lint` lists ten findings of a rule** (2026-12-25)
*Status*: current. The user chose it.
A finished scene of 192x128 with 8 frames gave 55 KB of findings, mostly the same ones in every frame.
- **`--limit <n>` is per rule, 10 by default, and 0 lists all**, like `log --limit`. `counts` and `--fail-on`
  cover every finding, and a new key, `omitted`, has the number left out by rule. `look --critique`
  has the same limit for its list, and still boxes every finding.
  *Cost*: a script that needs every finding must pass `--limit 0`.
- **Findings that differ come before repeats of other frames**, so the ten say as much as they can.
- Rejected: one finding with a list of frames (it changes `frame`, and doesn't help a single frame),
  each hint once per rule (it takes `hint` out of the finding, and many name a color), and both
  the limit and merged frames (the same break, for little more).
- **The web viewer asks for all of them**, so `/api/lint` is `lint --limit 0 --json`.

**D178: What 1.0 promises, and a history log from a newer version** (2026-12-26)
*Status*: current. The user chose the first four. [stability.md](stability.md) has the rules.
- **The promise is written now and binds from the 1.0 tag**, which waits for testers, but not for the AUR
  or tileset files. Rejected: binding in the next 0.x (what testers trip over would need a 2.0), the file format
  now and the rest later (two dates to explain), and writing nothing yet (breaks go unnoticed).
- **Every version reads earlier files; an older one may refuse a newer file.** Rejected: keeping unknown keys with a
  warning (typos only warn, and an old version may draw the picture wrong), and a key with the version a file
  needs (0.7 and older would refuse it). *Cost*: people who share files need similar versions.
- **An unknown field or `kind` in the log is `parse_error` for everything that reads the history.** Before, it was
  accepted, and undo could skip such an entry and undo the one before it. Rejected: refusing only at that entry
  (more cases in undo and restore), and a warning (a wrong picture). *Cost*: one newer entry blocks the
  whole history in an older version. 0.7 and older don't have the check.
- **Shapes keep their pixels, effects may improve.** Rejected: everything (bad shading could not be fixed before
  2.0), and nothing (nobody could build art from scripts).
- **Tests hold it**: documents drawn by each release, and baselines of the interface that `-update` can only add to.
  Shapes have only the ordinary golden files.

**D179: The JSON export has `size` and `version`** (2026-12-29)
*Status*: current. The user chose it. It overtakes the JSON keys in D110.
- **`"size": [w, h]` replaces `w` and `h`**, as in all other output, while a break is still allowed.
  Rejected: both (the same fact twice for all of 1.x), and leaving it (no fix before 2.0).
  *Cost*: a script that reads `w` and `h` breaks.
- **`version` says which pixopher wrote the file.** *Cost*: the file changes with an upgrade, also when the
  drawing doesn't.

**D180: `aa`, one pixel per step** (2026-12-29)
*Status*: current. The user chose the look, the colors and the grammar from rendered examples.
- **Look**: one in-between pixel in the notch of each step. Rejected: half of each step (blurry at 16 and 32 px),
  and every corner (45-degree lines look twice as thick).
- **Only steps of 3 px or more**, chosen after a test on real sprites. Rejected: from 2 px (a 5 px dot loses 8 of its 12
  pixels, and thin lines look like ropes), and from 2 px but not on small shapes (an arbitrary size, and lines stay ropes).
- **Colors**: from ramps, then the palette, else the edge stays. Rejected: only a ramp that holds both
  colors (an ink outline is often in none), and adding colors (the palette would grow by itself).
- **Grammar**: `aa` with the usual `--layer`, `--frame` and `--mask`. A flag can still be added. Rejected: `--strength`
  (kept forever, and it invites blur), and `outline --aa` (it can't soften an edge between two fills).

**D181: `ramp gen --if-missing`, an empty `lint`, and warnings in `version`** (2026-12-31)
*Status*: current. From using the CLI for the art of a game.
- **`--if-missing` keeps any ramp of that name**, and warns when the number of steps or the keys differ.
  Rejected: failing when the steps differ (scripts would still stop at many built-in palettes), and keeping it
  silently. *Cost*: `steel:4` can be another shade than the script's author saw. There is no `--replace`:
  what happens to pixels and variants that use the old steps is open.
- **`lint --json` has `"empty": true` only when nothing is drawn**, as with `disabled` and `omitted`. Rejected: always
  writing it, and a text in `warnings` (a program would have to read prose). It is no finding, so a
  new document still passes `--fail-on`.
- **`version --json` has `warnings`**, always, as other commands do. `commit` and `date` keep `none` and `unknown` there.

**D182: `look --on` and `--at`** (2027-01-01)
*Status*: current. The user chose the grammar and the look.
- **One flag takes a color or an image**, told apart by a dot or a slash. Rejected: a flag for each (two that
  exclude each other), and only colors (a sprite is used on a scene). *Cost*: an image file without an extension needs `./`.
- **A scene has the art in the middle, or at `--at`.** Rejected: always in the middle (to try another place, the
  image has to be cut first). An image smaller than the canvas repeats, because that is what ground tiles do.
- **Two more tiles, 1x and 2x, with some background around.** Rejected: a large one as well (the sheet grows, and
  the question is how it reads at real size), and in place of the dark and light tiles (the sheet would lack those).

**D183: `variant add` with `--tint`, `--darken`, `--hue-shift` and `--from`** (2027-01-01)
*Status*: current. The user chose the look from a rendered scene, and `--from`.
- **A tint mixes lightness as well as hue, in OKLab.** Rejected: multiplying, as the light of a game engine does
  (dark steps and outlines sink into black), and mixing only the hue (steps stay further apart, but the picture is gray).
- **`--from` starts with another variant**, so 4 seasons x 3 times of day take 12 short lines. Rejected: only `--swap`
  before the adjustment (an autumn made with `--hue-shift` can't get a night), and none. *Cost*: it copies, so a later
  change to the first variant doesn't reach the second.
- **The file has the resulting colors, not the rule**, so the format stays as it is and every version can read it.
  *Cost*: colors added later are not in the variant.
- **The warning about close steps starts at the limit of near duplicates, 3**, not at the 8 of `low-contrast-ramp`: at 8, the
  night that the user chose would get 49 findings in a palette of 61 colors.
- **`--hue-shift` up is red, yellow, green, blue**, as in CSS and most editors. So an autumn is a negative number.

**D184: The apt and dnf repositories are on the documentation site** (2027-01-01)
*Status*: current. The user chose the address, and both apt and dnf.
- **`ceyhunboran.github.io/pixopher/apt` and `/rpm`**, made again from the releases at each deploy. Rejected: a repository of
  their own on GitHub (one more token that expires) and a hosted service (an account, a quota, and its address in the
  settings of every user). *Cost*: the addresses and the signing key can't change without every user adding them again.
- **Only the index is signed**, which has the checksums. Rejected: signing each rpm, which would make it another file than the one on the releases page.
- **The five newest releases**, because a site can have 1 GB and a release takes about 27 MB.

**D185: Packed sheets, and data for the game in the document** (2027-01-01)
*Status*: current. The user chose what can be packed, where data lives, the shape of the atlas, and one atlas for all variants.
- **`--sheet packed` takes frames, regions or parts** (`--pack`). Rejected: only documents (hundreds of files for hundreds of small
  pictures).
- **Parts have anchors of their own**, which may lie outside them. First left out, then added after a try with the 766 pictures
  of a real game: each has a foot, and many have lights. Rejected: plain values such as `foot_x`, and only points inside (12 feet are not). *Cost*:
  0.9 and older refuse these files as well.
- **Sprites are an object by name.** Rejected: a list like `frames` in the plain atlas (every game builds its own table from it),
  and frames nested under a name (longer to reach for the pictures that have one). *Cost*: names must be unique on a sheet.
- **One atlas lists the image of every variant.** Rejected: an atlas for each (12 files that differ in one line) and no image names.
  *Cost*: a reader looks for `image` or `images`.
- **Data is in the `.pxo` file**, under `[data]`. Rejected: a JSON file given to `export` (names kept in two places). *Cost*: 0.9 and older
  refuse a file that has data, and its history.
- **Values are text, numbers and booleans.** A value that starts with `[` or `{` is refused, not taken as text, so that lists can come later.
- **Padding is 1 by default**, because a game that scales or rotates a sheet without it shows a line of the next picture.

**D186: Parts and colors of another document** (2027-01-02)
*Status*: current. The user chose the copy that remembers its source, `house.pxo:door`, the closest color by default, and `palette sync`.
- **A part is copied, and `from` in the file says where it is from.** Rejected: a copy that forgets (every part is renewed by
  hand) and a live link (undo, replay and export would depend on a file that can change or go). *Cost*: 0.9 and older refuse the file.
- **`from` has the file's name without its folder**, like the history log. Rejected: the path as typed (it is relative to where
  the command ran, and tells where things are on someone's disk). *Cost*: two files of one name are not told apart.
- **`part import house.pxo:door`, as in `stamp`.** Rejected: `part import house.pxo door` (a first `.pxo` is the document to change),
  and only `stamp`. *Cost*: one part in a call. The new name is `--name`, because `--as` is the author.
- **`part sync <file>` renews what came from one document.** Rejected: one that finds all the files itself (the op runs where the
  files may not be, and only names are stored).
- **Without a match, the closest color and a warning; `--add-colors` adds it.** Rejected: always adding (the shared palette drifts
  apart), no flag, and failing. Names come first, so that a part takes the colors of the document it goes to.
- **`palette sync` only changes colors that match.** Rejected: `palette load style.pxo`, which replaces a palette and keeps an old
  color beside the new one of its name.

**D187: `-` is stdout for `export` and stdin for `import`** (2027-01-02)
*Status*: current. The user chose pipes over an error for `-`.
- **Nothing but the file goes to stdout**, not even a path. Rejected: a status line on stderr (it says nothing that the exit code doesn't).
- **`--format` is needed.** Rejected: png by default (a script would depend on a default that a reader can't see).
- **`--json` is refused**, also from `PIXOPHER_JSON`. Rejected: the answer on stderr, because with `--json` it is always on stdout.
  *Cost*: agents that set the variable need `--json=false`.
- **A terminal is refused**, except for svg and json, which are text.
- **Only as commands of their own.** In a script stdin may be the script itself, and over MCP it is the protocol.
- *Cost*: `export - --format png` used to write a file called `-`. That is now `./-`.

**D188: `-v` is `--version`** (2027-01-02)
*Status*: current. Before, `-v` was refused on purpose. People try it first, and nothing here is verbose.
Like `--version`, only `pxo` itself has it. *Cost*: the letter is taken if a verbose mode ever comes.
