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
- **The macOS cask depends on removing the quarantine mark**, and has not been tried on a Mac.
  If Apple or Homebrew closes that way, the options are signing (a yearly fee) or a
  formula built from source.
- **There is no apt or dnf repository.** deb and rpm users download each new version by hand.
  Options: a hosted package repository, one on GitHub Pages (needs a signing key), or leave it.
- **`mcp` drops the answer when its input closes right after the request.** Agent applications
  keep it open, but a one-off pipe prints nothing. Options: finish the running calls
  first, or leave it.
