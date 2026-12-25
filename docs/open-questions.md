# Open questions

Questions that are not decided yet. When one is resolved, write the answer into
the spec doc it belongs to, or into [decisions.md](decisions.md) when it is hard
to reverse, and delete it here.

There are none right now.

## Known weak spots

Found while building or trying things out, and not fixed yet. Delete a line
when it is fixed or turned down.

- **Completion doesn't offer the flags of drawing commands**, only command names. Packages
  install completion, so more people will notice. Options: complete flags from the op registry;
  also values such as layer and palette names; or leave it.
- **The macOS cask depends on removing the quarantine mark**.
  If Apple or Homebrew closes that way, the options are signing (a yearly fee) or a
  formula built from source.
- **There is no apt or dnf repository.** deb and rpm users download each new version by hand.
  Options: a hosted package repository, one on GitHub Pages (needs a signing key), or leave it.
- **`mcp` drops the answer when its input closes right after the request.** Agent applications
  keep it open, but a one-off pipe prints nothing. Options: finish the running calls
  first, or leave it.
- **One lost log entry cuts off every earlier rev**, and `log` stops warning about it after the
  next write. The hint of `restore` can name a rev that can't be reached either.
- **`mcp` ends at one malformed line** instead of answering with a JSON-RPC error.
- **A client without `XDG_RUNTIME_DIR` can't find a server that has it**, and is told `locked`
  after 2 seconds. The hint could name the variable.
- **A client that stops reading a long answer blocks the other writers of a served document** for up
  to 30 seconds, because the answer is sent while the document is held.
- **Parallel `look` commands lose each other's records** in `.pixopher/state`, so a later look
  has no changes to show.
- **Keys of a `.pxo` file that differ only in case are both accepted**, and which one wins is random.
  They should be `parse_error`.
- **`--atlas ./s.png` can overwrite the sheet `s.png`**: the paths are compared as written.
- **Memory has no bound in a few places**: a GIF export holds every enlarged frame (1.6 GB for 24 frames of
  64x64 at scale 64), a crafted log entry or a file with too many RLE rows is
  unpacked before it is checked, `restore` rewrites the whole document for one pixel, and
  `undo` and `--all` transforms of millions of pixels keep a record of each (0.7 GB and 4 s for 2 million).
- **Deleting the `.lock` file of a served document lets `--no-server` write beside the server**, for
  example with `git clean -x`.
- **`log` can warn about an entry above the document's rev while someone writes**, because the two files are
  read one after the other.
- **`new --force` can fail after it replaced the document**, when the old history log can't be removed.
- **A second `lint fix` can still find something**, because the fixes of a pass don't see each
  other's results. [lint.md](lint.md) says it changes nothing.
- **`anchor rm --frame` doesn't exist**, though [cli.md](cli.md) names it.
- **`log` prints control characters of captions and authors as they are.**
- **Names that are not UTF-8 are accepted** for checkpoints and authors, and then not found again.
- **Small ones**: a script that starts with a BOM fails, `--loop` above 65535 wraps around, a
  GIF delay above 655 seconds wraps too, and an unknown `blend` in a file is accepted.
- **The default ramp has one step below its base**, so a selective outline melts into the shadow that
  `shade` draws. Options: five steps by default, a lint rule, or only a better guide.
- **`shade`, `highlight` and `outline` say nothing on an empty layer**, which is easy to be on by mistake.
