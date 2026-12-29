# Contributing

Bug reports and feedback are the most useful help right now:
[open an issue](https://github.com/CeyhunBoran/pixopher/issues/new/choose).
Security problems go [here](SECURITY.md) instead.

For a small fix, open a pull request. For a new feature or a change to a
command, a flag, `--json` output or the file format, open an issue first, as
[those are meant to stay stable](docs/stability.md).

## Building and testing

You need the Go version named in [go.mod](go.mod), and
[golangci-lint](https://golangci-lint.run) v2 for the last line.

```sh
go build ./cmd/pixopher
go test ./...                 # add -update to refresh golden files
go vet ./... && golangci-lint run
```

## Pull requests

- [AGENTS.md](AGENTS.md) has the rules for the code, for people and agents
  alike. [docs/architecture.md](docs/architecture.md) shows how it fits together.
- Add a test, and change the docs in the same commit as the code.
- Commit messages are one lowercase line with a prefix, such as
  `fix: keep the palette order on import`.
- Draw test fixtures yourself. Don't add art that others made.
