# Open questions

Questions that are not decided yet. When one is resolved, write the answer into
the spec doc it belongs to, or into [decisions.md](decisions.md) when it is hard
to reverse, and delete it here.

There are none right now.

## Known weak spots

Found while building or trying things out, and not fixed yet. Delete a line
when it is fixed or turned down.

- **The macOS cask depends on removing the quarantine mark**.
  If Apple or Homebrew closes that way, the options are signing (a yearly fee) or a
  formula built from source.
- **There is no apt or dnf repository.** deb and rpm users download each new version by hand.
  Options: a hosted package repository, one on GitHub Pages (needs a signing key), or leave it.
- **One lost log entry cuts off every earlier rev.** `log` and `restore` say so, but only full snapshots
  of the document in the log would bring those revs back.
- **Memory grows with the pixels a step changes**: replacing or undoing a million takes about 0.35 GB.
- **A timelapse holds every frame at the size of the drawing**, 4 bytes a pixel: about 1.3 GB for 250 frames
  of 1024x1024, but 34 MB for 64x64. The scale doesn't matter.
- **On a file system that ignores case, `--atlas S.png` can overwrite the sheet `s.png`.**
- **`mcp` refuses JSON-RPC batches**, which only the 2025-03-26 version of the protocol has.
- **`watch` doesn't say when it can't read the history log**, damaged or from a newer version: the caption
  bar is just empty. Options: show the error there, show it for a few seconds, or leave it.
- **The contract test misses three kinds of break**: a shape that comes out different (only ordinary golden
  files show it, and `-update` rewrites them), a default that only the help text states (`shade --shadow`), and a
  JSON key that is there less often than before. Options: a baseline of what each drawing command draws; give those flags a real default in their spec (`schema`
  then shows it), list the keys that are always there, or leave it to review.
- **`lint --fail-on` in a build can start to fail after an upgrade**, when a rule is new or finds more. Options: leave
  it as documented, a flag that pins the rules of a version, or only new rules that start as `info`.
- **The atlas files don't say which version wrote them**, unlike the JSON export. A key can be added in any version.
- **`aa` skips the steps of an outline where a shadow or light begins beside it**, because three colors meet there. Options:
  leave it, or count every color on the fill's side as one (then a second `aa` would soften more).
- **`aa` leaves long, shallow steps visible**, with one pixel for each. Options: leave it, or a flag that softens part of
  the step (smoother on large art, blurry on small).
- **`aa` can leave a lone darker pixel on a small sprite**, such as one at each end of a hairline, and looks patchy where the
  palette has a color between for one edge and not for the next. Options: leave it to the eye, or skip an edge with only one or two such steps.
- **`aa` says nothing when there was nothing it could soften**: edges against transparent pixels, short steps, or colors that
  are neighbors in a ramp, as in a 1-bit palette. Options: a warning that says which, or leave it at `+0px`.
