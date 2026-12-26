# Packaging

What a release publishes, how to check it before tagging, and what has to be
set up once by the owner of the repository. The config is
[`.goreleaser.yaml`](../.goreleaser.yaml); a `v*` tag starts
[`release.yml`](../.github/workflows/release.yml), which does the rest.

## What a release publishes [wip]

The deb, rpm, AUR package and image install in containers. The Homebrew cask
installs on macOS and Linux. All but the AUR
package are published since 0.7. The AUR package waits until the AUR, which has paused
new accounts, takes them again; releases skip it until then.

| Where | Install | Needs |
| --- | --- | --- |
| GitHub releases | archives for linux, macOS and Windows, amd64 and arm64 | nothing |
| deb, rpm | `sudo apt install ./pixopher_<version>_linux_amd64.deb`, `sudo dnf install ./...rpm` | nothing; on the same releases page |
| Homebrew | `brew install --cask ceyhunboran/tap/pixopher` | the tap and `HOMEBREW_TAP_TOKEN` |
| AUR | `pixopher-bin`, with any AUR helper | an AUR account and `AUR_KEY` |
| Docker | `ghcr.io/ceyhunboran/pixopher:<version>` and `:latest` | nothing |

- Every one has both commands, `pxo` and `pixopher`, and the licenses of what
  is built in, with the credits of the palettes. In the deb, rpm and AUR packages `pxo` is a link to `pixopher`.
- All but the image install [shell completion](cli.md#misc-done) for both
  names. `packaging/completions.sh` writes the scripts before the build. The
  archives hold them in `completions/`, where the cask and the AUR package
  take them from.
- A prerelease tag (`v1.0.0-rc1`) leaves the tap, the AUR and `:latest` alone.
- Without its secret, the tap or the AUR is skipped and the release goes on.
- The binaries have no Apple signature. The cask removes the quarantine mark
  from them after the download, because macOS would refuse to start them.
- The packages are not signed. `dnf install ./file.rpm` accepts that;
  `rpm -i` refuses it on newer systems.

## The Docker image

For CI jobs and agents without a desktop. `pxo` is the entrypoint and `/work`
the working directory:

```sh
docker run --rm --user "$(id -u):$(id -g)" -v "$PWD:/work" ghcr.io/ceyhunboran/pixopher look hero.pxo
docker run --rm -i --user "$(id -u):$(id -g)" -v "$PWD:/work" ghcr.io/ceyhunboran/pixopher mcp --root /work
```

Without `--user`, the files it writes belong to root. It is Alpine and has a
shell, so a CI job can also run inside it (with the entrypoint emptied, where
the CI system asks for that).

## Checking before a tag

```sh
goreleaser check
goreleaser release --snapshot --clean --skip=docker
packaging/check.sh
```

`check.sh` installs each package in a container of its own, all at the same
time, then runs both commands, completes a command with the bash script, draws
and exports a sprite, and uninstalls. Name some to run only those:
`packaging/check.sh deb aur`. CI does the same on every push, and installs the
cask with `packaging/check-cask.sh` on a Mac and on Linux.
After a release, add documents drawn with it, so that later versions are tested
with them: `testdata/releases/make.sh <its pxo> v0.8.0`.
Leave out `--skip=docker` where `docker buildx` is installed.

Not covered: the arm64 deb, rpm, AUR package and image, Macs with an Intel
processor, and the uploads: a snapshot never reaches the tap or the AUR, so
a mistake in their settings shows only in a release. The cask of 0.7.0 was
put into the tap by hand for that reason; 0.7.1 or later is the first to test
the upload. The Mac job sometimes gets no machine from GitHub
and is cancelled after 15 minutes; run it again.

## One-time setup

1. **Tap**: create a public repository `CeyhunBoran/homebrew-tap` with a
   README, so it has a branch. Make a fine-grained token for that repository
   alone, with *Contents: read and write*, and save it as the Actions secret
   `HOMEBREW_TAP_TOKEN` of `pixopher`. It expires; a release after that fails
   at the tap.
2. **AUR**: create an account on aur.archlinux.org, add the public half of a
   new SSH key without a passphrase, and save the private half as the Actions
   secret `AUR_KEY`. The first release creates `pixopher-bin`.
3. **Docker**: nothing. The image became public with the first release.
