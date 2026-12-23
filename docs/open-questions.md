# Open questions

Questions that are not decided yet. When one is resolved, write the answer into
the spec doc it belongs to, or into [decisions.md](decisions.md) when it is hard
to reverse, and delete it here.

There are none right now.

## Known weak spots

Found while building or trying things out, and not fixed yet. Delete a line
when it is fixed or turned down.

- `lint` judges light by the stored lights, so `light-inconsistency` can report
  a layer that was lit with `--no-region-lights`.
- The changes tile of `look` pairs frames by number. After a frame was inserted
  in the middle, the ones behind it are compared with their neighbor.
- `look --json` doesn't say which frame a new one was compared with; only the
  label in the picture does (`vs frame 0`).
