#!/bin/sh
# Writes the shell completion scripts that the release archives and packages
# hold, one per shell and command name, into packaging/completions.
# goreleaser runs it before it builds.
set -eu
cd "$(dirname "$0")/.."
out=packaging/completions
mkdir -p "$out"
for name in pixopher pxo; do
	for shell in bash zsh fish; do
		go run ./cmd/pxo completion "$shell" --name "$name" >"$out/$name.$shell"
	done
done
