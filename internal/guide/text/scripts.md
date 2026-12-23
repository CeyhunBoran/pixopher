# Scripts

How `pxo run` reads a batch of ops, and what to do when a line fails.

A script holds one op per line, written as on the command line without `pxo`. It comes from a file or from stdin, and is applied as **one transaction**.

```sh
pxo new face.pxo --size 16x16
pxo run -m "a face" <<'EOF'
# a comment
sym x
circle 8,8 7 warm
--- eyes
region set face 2,2 12,12
anchor set eye 5,6
rect @eye 2,2 ink
--- mouth
sym off
grid 6,10 <<
o..o
.oo.
>>
@set layer=0 frame=0
px 5,6 #ffffff
EOF
```

- `--- caption` starts a new step. All steps still land or fail together, and one `undo` reverts the run; `undo --step` reverts only the last step. Lines before the first `---` use the `-m` caption.
- `#` starts a comment at the start of a line or before a space. `#ff8800` is a color, and needs no quotes in a script.
- `<<` at the end of a line starts a grid block, and a line `>>` ends it.
- `@set layer=NAME frame=N` changes the target of the lines after it, for this run only.
- Only ops that change the document can run. `new`, `show`, `look`, `lint` (but not `lint fix`), `undo` and `export` are commands to use before or after.
- `--dry-run` reports what a run would change without writing it.

## When a line fails

Nothing is written, and the error names the line:

```
error[script_error]: line 7: unknown_color: unknown color "inc"
hint: did you mean "ink"?
```

Fix that line and send the whole script again. With `--continue-on-error` the failing lines are skipped with a warning and the rest lands.

## Working with others

- `--as NAME` labels your steps, and `undo` then takes back only your own.
- `--expect-rev N` makes a write fail with `rev_conflict` when someone changed the document since rev N. Use it when you read, think and then write.
- `pxo checkpoint NAME` before a risky idea, `pxo diff NAME` to see what changed since, and `pxo restore NAME` to come back.
- When a human is watching through `serve`, `run --pace 40ms` shows the strokes one by one.
