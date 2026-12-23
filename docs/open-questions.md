# Open questions

Questions that are not decided yet. When one is resolved, move the answer to
[decisions.md](decisions.md) and delete it here.

## Switching off one flag without deleting it

Should `--/flag value` act as if the flag wasn't given? It would help a person
trying variations of a long command, such as an image import or an export. The
flag and its value would still be checked, so a typo in a switched-off flag
stays an error.

- For: options go on and off in place, without cutting and retyping values.
- Against: agents write each command from scratch and gain little. It becomes
  part of the CLI grammar, so it is hard to take back. It likely needs a step
  before flag parsing that knows which flags take a value.
- To settle: whether it covers short flags (`-/m`), and whether batch scripts
  take it too.

**Agreed:** turn down (slice 3). It would be permanent grammar that agents gain
little from.

## Known weak spots

Found while building or trying things out, and not fixed yet. Delete a line
when it is fixed or turned down. **Agreed** is the verdict of 2026-12-23. The
work comes in three slices: 1 is export, import and MCP, 2 palettes and ramps,
3 the rest.

Commands:

- `import` needs the new document's name. It could default to the image's
  (`hero.png` makes `hero.pxo`), at the cost of a surprise file.
  **Agreed:** turn down (slice 1). Saves typing, but creates a file nobody
  named.
- `layer import` takes one frame. An animated reference to draw over frame by
  frame would need `--frames` there, and a rule for frames the document lacks.
  **Agreed:** plan for M10, with the animation helpers.
- `import --frames` doesn't link frames that are equal, so a long GIF makes a
  large file.
  **Agreed:** turn down (slice 1). Drawing on one linked frame changes them
  all, which would surprise after an import.
- `--detect-scale` needs whole blocks from the left and top edge. A screenshot
  with a margin, or art enlarged 2.5 times, isn't found. Options: search for
  an offset too, or `--scale N --offset x,y` by hand.
  **Agreed:** fix the margin (slice 1): with `--detect-scale`, also look for
  blocks that start further in. Turn down 2.5 times: `--pixelate` with the
  real size gets nearly every pixel right.
- The log line of an import has the path as it was typed, which can name a
  folder of the user's in a file they share. It could keep the file name only.
  **Agreed:** fix (slice 1): `layer import` logs the file name only. `import`
  logs nothing.
- Color profiles in images are ignored, so a wide-gamut photo comes in a
  little dull.
  **Agreed:** turn down (slice 1). Only wide-gamut photos are affected.
- `palette save` doesn't write the PNG strip that `palette load` reads.
  **Agreed:** fix (slice 1): `palette save` writes `.png`.
- `import` doesn't report the new canvas size, the scale found or the number
  of colors; `info` does. Options: a `size` field in its JSON (a new public
  shape), a line in the text output only, or leave it.
  **Agreed:** fix (slice 1): `"size":[32,32],"scale":4,"colors":12` in the
  JSON, and the same in the text.
- `--pixelate` drops lines thinner than half a block and can leave specks of
  them, depending on how they fall on the blocks. Options: favor thin
  high-contrast lines, remove lone specks, or leave it to cleaning by hand.
  **Agreed:** turn down (slice 1). Favoring thin lines keeps the noise of
  photos too.
- `diff` doesn't take the name of a checkpoint, while `restore` does.
  **Agreed:** fix (slice 3): a checkpoint's name works as in `restore`.
- `ramp gen` doesn't say which step is the base, so `gold+2` can be off the
  ramp.
  **Agreed:** fix (slice 2): `"ramp":{"steps":["b","c"],"base":1}` in the
  JSON, and the ramp in the text, as `palette list` shows it.
- The changes tile of `look` marks the whole sprite for a frame that was just
  added; comparing with the frame it was copied from would show more.
  **Agreed:** fix (slice 3): compare a new frame with the one before it.
- `undo` with nothing by this author to undo doesn't say whose the latest
  change is.
  **Agreed:** fix (slice 3): name the author of the latest change in the hint.
- A misspelled flag or group command (`ramp gne`) gets no "did you mean".
  **Agreed:** fix (slice 3): suggest the closest flag or command.
- There is no `layer list`; `info` lists the layers.
  **Agreed:** turn down (slice 3). The error for `layer list` points at
  `info`.
- `lint fix` doesn't list what it changed, nor say that a finding it left is
  on another layer: `lint` reads all visible layers, `lint fix` one.
  **Agreed:** fix (slice 3): `"fixed":[{"rule":"orphan-pixel","count":3}]` in
  the JSON, the same in the text, and a warning for a finding that is on
  another layer.
- `palette rm` counts every pixel whose index moved as changed, so its
  result, and that of undoing it, is larger than what `diff` shows. `diff` in turn calls the ramps
  after it changed.
  **Agreed:** fix with `changed` below (slice 2). The part about ramps no
  longer happens.
- `lint` doesn't say that rules are switched off.
  **Agreed:** fix (slice 3): `"disabled":["banding"]` in the JSON, left out
  when empty, and a line in the text.
- `changed` counts a pixel whose color only moved to another place in the
  palette, so `palette load`, `tidy` and `rm` report hundreds of pixels though
  the drawing looks the same. Options: count a pixel when its key or color
  differs (changes what a documented field means), add a second field, or
  leave it. They also don't say which colors stayed, went or got which name;
  `diff` does.
  **Agreed:** fix (slice 2): `changed` and `bbox` count the pixels that look
  different, as `diff` does. So `palette rm`, `tidy` and `load` without
  `--remap` report 0, and `palette set` reports what it recolors. The undo
  record must keep the pixels whose entry moved, so the count is separate from
  it.
- Generated names say `dark_green_2`, not which of two is darker. Numbering a
  word's colors from dark to light would, but a color added later breaks the
  order.
  **Agreed:** turn down (slice 2). Renumbering breaks scripts, and ramps show
  the order.
- `palette load --remap` moves each color to its closest one alone. With hue
  counting more than lightness, two shades of one ramp can become one color
  more often. Matching a whole ramp at once would keep its steps apart, and
  letting the user give pairs would settle the rest.
  **Agreed:** fix (slice 2): match a ramp the drawing uses as a whole, so its
  steps stay apart. Turn down pairs: `recolor` does that.
- `--ramps auto` looks at the colors only, so it can join two materials of one
  hue, and leaves out colors with no neighbor (the greens of a small palette
  can be too far apart). Options: also read which colors touch in the drawing,
  or offer looser limits.
  **Agreed:** turn down (slice 2). It is a guess from the colors alone, and
  easy to correct.
- Without `--remap`, a ramp the drawing uses goes when one of its steps isn't
  drawn. Keeping every step of such a ramp would save it, but leaves colors
  nobody sees in the new palette.
  **Agreed:** fix (slice 2): keep a ramp whole when at least two of its steps
  are drawn.
- `ramp add` accepts steps in any order, and `lint` doesn't report a ramp that
  isn't dark to light, so `shade` can light the wrong side.
  **Agreed:** fix (slice 2): `ramp add` warns when the steps don't go from
  dark to light.
- With two entries of one color, `show --composite` and `lint` name the first,
  not the one that was drawn. `ramp gen` makes such a pair when its base color
  is in the palette already; it could use that entry.
  **Agreed:** fix (slice 2): `ramp gen` warns that an entry with the base
  color exists. Turn down telling the two apart in the composite: they look
  the same, and `tidy` merges them.
- The log line of `palette load` doesn't show the file's name.
  **Agreed:** fix (slice 2): the file's name is the caption when `-m` gives
  none.
- Undoing a `palette load` compares the whole header, because it reorders the
  palette, so a later change by anyone to the header (a tag, a region) blocks
  it until `--force`. Matching the entries by key would let it through.
  **Agreed:** fix (slice 2): match the entries by key. Needs careful undo
  tests.
- `palette tidy --unused` keeps the colors of ramps nobody draws with, such as
  those of the default palette. A `--ramps` flag could drop those ramps too.
  **Agreed:** fix (slice 2): `--unused` also removes a ramp when none of its
  steps is drawn and no variant recolors it. No new flag.
- `palette tidy` keeps a ramp step over an equal color outside the ramps, so a
  generated name (`gem_1`) can win over one you chose (`ruby`). The step could
  take the chosen name.
  **Agreed:** fix (slice 2): a step with a generated `<ramp>_<n>` name takes
  the other entry's name.
- Generated names avoid the names a document has, so one file without names
  can give `blue` in one document and `blue_2` in another.
  **Agreed:** turn down (slice 2). Names must be unique in a document.
- The hint for an unknown palette in `new` doesn't mention `none`.
  **Agreed:** fix (slice 2).
- A speck in empty space is never reported, only one inside a color.
  **Agreed:** turn down (slice 3). Stars and sparkles look the same.
- `highlight` and `outline --selective` ignore the region lights, so a glint
  can land on the wrong side of a part lit by a lamp.
  **Agreed:** fix (slice 3): both follow the region lights.
- A stored region light applies to every layer, so a face region that reaches
  into the hat cuts a hard line through it. For now the guide says to keep
  the region tight. Other ways: skip the stored lights for one `shade` call,
  or tie each light to a layer, which changes the file format.
  **Agreed:** fix (slice 3): a `--no-region-lights` flag for `shade`,
  `highlight` and `outline`. Turn down tying a light to a layer: older
  versions could not open the file.
- `lint config set allow_alpha` replaces the whole list; there is no way to
  add or remove one color.
  **Agreed:** turn down (slice 3). The list is short, and the hint of
  `stray-alpha` spells it out.
- `unused-color` repeats in every lint for the default palette, which nobody
  chose.
  **Agreed:** fix (slice 3): don't report colors that are as the default
  palette has them. The hint also names `lint fix --rule unused-color`, which
  removes nothing while the colors are ramp steps.
- `diff --grid --json` gives the changed cells twice, as cells and as rows.
  **Agreed:** turn down (slice 3). The cells have both keys, the rows only the
  new one.
- An ICO comes from one drawing, so 16x16 and 32x32 can't each have their own,
  though small icons are best drawn by hand. Options: several documents into
  one `.ico`, one frame per size, or leave it to other tools.
  **Agreed:** plan for after 1.0.
- `--sheet` is for png only. A lossless WebP sheet is smaller and web games
  read it; allowing it is a small change, JPEG sheets should stay out.
  **Agreed:** fix (slice 1).
- A WebP with more than 256 colors is slow at a large scale, about 35 seconds at
  8192 px, because the encoder tries 14 filters on every block of the enlarged
  picture. Options: a warning, a lower limit for that case, or our own encoder
  that uses the repetition.
  **Agreed:** turn down (slice 1). It takes noise at the largest size; a
  drawing of flat colors is fast.
- `export a.pxo b.pxo out.png` is refused as an unexpected argument, though the
  usage line reads as if it worked; several documents need `--out`. Options:
  take the last argument as the output, or name `--out` in the error.
  **Agreed:** fix (slice 1): name `--out` in the error, and correct the usage
  line. The last argument as the output can still be added later.
- `export x.json --scale 3` ignores the scale.
  **Agreed:** fix (slice 1): refuse it, as for an ico.
- The help of `--variants all` doesn't say that it leaves out the document's own
  palette.
  **Agreed:** fix (slice 1).
- When one of several documents can't be exported, the error doesn't name it.
  **Agreed:** fix (slice 1).
- `--format jpeg` is refused; only `jpg` is a format name.
  **Agreed:** fix (slice 1): `jpeg` works too.
- The warnings of `--resample nearest` and of a GIF come once per file, so an
  export of many files repeats them. The JPEG one comes once.
  **Agreed:** fix (slice 1): each warning once.
- Animated WebP: the encoder can write it, and it would keep half see-through
  pixels, which a GIF can't.
  **Agreed:** planned already, after 1.0.

MCP:

- An agent can't list the documents in the root.
  **Agreed:** fix (slice 1): a `pixopher_list` tool.
- `palette save` has no tool. `pixopher_export` could take the palette
  extensions, or `pixopher_read` could run it, though that one writes nothing.
  **Agreed:** fix (slice 1): `pixopher_export` takes the palette extensions.
- The guide shows shell commands after a table that maps them to tools, and
  command pages list flags that only the command line has. Hiding those
  flags is the first step; a guide of its own is the larger one.
  **Agreed:** fix the first step (slice 1): leave those flags out. Turn down a
  second guide.
- `pixopher_export` has 32 fields, the most of any tool. Splitting off
  the timelapse would make it smaller.
  **Agreed:** turn down (slice 1). Clients load every tool, so a split saves
  nothing, and it breaks calls.
