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

Leaning towards leaving it out until someone tuning commands by hand asks.

## Known weak spots

Found while building or trying things out, and not fixed yet. Delete a line
when it is fixed or turned down.

Commands:

- `import` needs the new document's name. It could default to the image's
  (`hero.png` makes `hero.pxo`), at the cost of a surprise file.
- `layer import` takes one frame. An animated reference to draw over frame by
  frame would need `--frames` there, and a rule for frames the document lacks.
- `import --frames` doesn't link frames that are equal, so a long GIF makes a
  large file.
- `--detect-scale` needs whole blocks from the left and top edge. A screenshot
  with a margin, or art enlarged 2.5 times, isn't found. Options: search for
  an offset too, or `--scale N --offset x,y` by hand.
- The log line of an import has the path as it was typed, which can name a
  folder of the user's in a file they share. It could keep the file name only.
- Color profiles in images are ignored, so a wide-gamut photo comes in a
  little dull.
- `palette save` doesn't write the PNG strip that `palette load` reads.
- `import` doesn't report the new canvas size, the scale found or the number
  of colors; `info` does. Options: a `size` field in its JSON (a new public
  shape), a line in the text output only, or leave it.
- `--pixelate` drops lines thinner than half a block and can leave specks of
  them, depending on how they fall on the blocks. Options: favor thin
  high-contrast lines, remove lone specks, or leave it to cleaning by hand.
- `diff` doesn't take the name of a checkpoint, while `restore` does.
- `ramp gen` doesn't say which step is the base, so `gold+2` can be off the
  ramp.
- The changes tile of `look` marks the whole sprite for a frame that was just
  added; comparing with the frame it was copied from would show more.
- `undo` with nothing by this author to undo doesn't say whose the latest
  change is.
- A misspelled flag or group command (`ramp gne`) gets no "did you mean".
- There is no `layer list`; `info` lists the layers.
- `lint fix` doesn't list what it changed, nor say that a finding it left is
  on another layer: `lint` reads all visible layers, `lint fix` one.
- `palette rm` counts every pixel whose index moved as changed, so its
  result, and that of undoing it, is larger than what `diff` shows. `diff` in turn calls the ramps
  after it changed.
- `lint` doesn't say that rules are switched off.
- `changed` counts a pixel whose color only moved to another place in the
  palette, so `palette load`, `tidy` and `rm` report hundreds of pixels though
  the drawing looks the same. Options: count a pixel when its key or color
  differs (changes what a documented field means), add a second field, or
  leave it. They also don't say which colors stayed, went or got which name;
  `diff` does.
- Generated names say `dark_green_2`, not which of two is darker. Numbering a
  word's colors from dark to light would, but a color added later breaks the
  order.
- `palette load --remap` moves each color to its closest one alone. With hue
  counting more than lightness, two shades of one ramp can become one color
  more often. Matching a whole ramp at once would keep its steps apart, and
  letting the user give pairs would settle the rest.
- `--ramps auto` looks at the colors only, so it can join two materials of one
  hue, and leaves out colors with no neighbor (the greens of a small palette
  can be too far apart). Options: also read which colors touch in the drawing,
  or offer looser limits.
- Without `--remap`, a ramp the drawing uses goes when one of its steps isn't
  drawn. Keeping every step of such a ramp would save it, but leaves colors
  nobody sees in the new palette.
- `ramp add` accepts steps in any order, and `lint` doesn't report a ramp that
  isn't dark to light, so `shade` can light the wrong side.
- With two entries of one color, `show --composite` and `lint` name the first,
  not the one that was drawn. `ramp gen` makes such a pair when its base color
  is in the palette already; it could use that entry.
- The log line of `palette load` doesn't show the file's name.
- Undoing a `palette load` compares the whole header, because it reorders the
  palette, so a later change by anyone to the header (a tag, a region) blocks
  it until `--force`. Matching the entries by key would let it through.
- `palette tidy --unused` keeps the colors of ramps nobody draws with, such as
  those of the default palette. A `--ramps` flag could drop those ramps too.
- `palette tidy` keeps a ramp step over an equal color outside the ramps, so a
  generated name (`gem_1`) can win over one you chose (`ruby`). The step could
  take the chosen name.
- Generated names avoid the names a document has, so one file without names
  can give `blue` in one document and `blue_2` in another.
- The hint for an unknown palette in `new` doesn't mention `none`.
- A speck in empty space is never reported, only one inside a color.
- `highlight` and `outline --selective` ignore the region lights, so a glint
  can land on the wrong side of a part lit by a lamp.
- A stored region light applies to every layer, so a face region that reaches
  into the hat cuts a hard line through it. For now the guide says to keep
  the region tight. Other ways: skip the stored lights for one `shade` call,
  or tie each light to a layer, which changes the file format.
- `lint config set allow_alpha` replaces the whole list; there is no way to
  add or remove one color.
- `unused-color` repeats in every lint for the default palette, which nobody
  chose.
- `diff --grid --json` gives the changed cells twice, as cells and as rows.
- An ICO comes from one drawing, so 16x16 and 32x32 can't each have their own,
  though small icons are best drawn by hand. Options: several documents into
  one `.ico`, one frame per size, or leave it to other tools.
- `--sheet` is for png only. A lossless WebP sheet is smaller and web games
  read it; allowing it is a small change, JPEG sheets should stay out.
- A WebP with more than 256 colors is slow at a large scale, about 35 seconds at
  8192 px, because the encoder tries 14 filters on every block of the enlarged
  picture. Options: a warning, a lower limit for that case, or our own encoder
  that uses the repetition.
- `export a.pxo b.pxo out.png` is refused as an unexpected argument, though the
  usage line reads as if it worked; several documents need `--out`. Options:
  take the last argument as the output, or name `--out` in the error.
- `export x.json --scale 3` ignores the scale.
- The help of `--variants all` doesn't say that it leaves out the document's own
  palette.
- When one of several documents can't be exported, the error doesn't name it.
- `--format jpeg` is refused; only `jpg` is a format name.
- The warnings of `--resample nearest` and of a GIF come once per file, so an
  export of many files repeats them. The JPEG one comes once.
- Animated WebP: the encoder can write it, and it would keep half see-through
  pixels, which a GIF can't.

MCP:

- An agent can't list the documents in the root.
- `palette save` has no tool. `pixopher_export` could take the palette
  extensions, or `pixopher_read` could run it, though that one writes nothing.
- The guide shows shell commands after a table that maps them to tools, and
  command pages list flags that only the command line has. Hiding those
  flags is the first step; a guide of its own is the larger one.
- `pixopher_export` has 32 fields, the most of any tool. Splitting off
  the timelapse would make it smaller.
