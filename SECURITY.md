# Security

Please report security problems privately with GitHub's
[report form](https://github.com/CeyhunBoran/pixopher/security/advisories/new),
not in a public issue. Say what you did, what happened and which version
(`pxo version`) you used.

Fixes go into the latest release. Older versions don't get their own fixes.

Problems of most interest:

- `pxo serve`: it should be reachable only from your own computer, and
  should not show or change a document without its token
  ([how it works](docs/live-view.md)).
- `pxo mcp --root <dir>`: it should not read or write outside that directory.
- Opening or importing a file from someone else: it should not run code, or
  write anywhere you didn't ask for.
