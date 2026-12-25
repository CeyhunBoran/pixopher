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
