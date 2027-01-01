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
| apt and dnf repositories | `sudo apt install pixopher`, `sudo dnf install pixopher`, after [adding the repository](../README.md#install) | `REPO_KEY` |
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
- The apt and dnf repositories are part of the documentation site, under
  `https://ceyhunboran.github.io/pixopher/apt` and `/rpm`.
  [`pages.yml`](../.github/workflows/pages.yml) makes them with `packaging/repo.sh`
  from the packages of the five newest releases, after each release and whenever
  the site changes. These addresses are in the settings of everyone who added
  them, so they must keep working.
- The index of each repository is signed and has the checksum of every package.
  Without `REPO_KEY` the site is published without the repositories.
- The packages themselves are not signed. `dnf install ./file.rpm` accepts that;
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
`packaging/check.sh deb aur`. `repo` makes the apt and dnf repositories with a
key of its own, installs from them on Debian, Ubuntu and Fedora, and expects an index signed
with another key to be refused. CI does the same on every push, and installs the
cask with `packaging/check-cask.sh` on a Mac and on Linux.
After a release, add documents drawn with it, so that later versions are tested
with them: `testdata/releases/make.sh <its pxo> v0.10.0`.
Leave out `--skip=docker` where `docker buildx` is installed.

Not covered: the arm64 deb, rpm, AUR package and image, Macs with an Intel
processor, and the uploads: a snapshot never reaches the tap or the AUR, so
a mistake in their settings shows only in a release. The upload to the
tap works since 0.8.0; the one to the AUR has not run yet. The Mac job sometimes gets no machine from GitHub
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
4. **apt and dnf**: make a key without a passphrase that only signs the
   repositories, and save its secret half as the Actions secret `REPO_KEY`:

   ```sh
   gpg --batch --passphrase '' --quick-gen-key 'pixopher packages <CeyhunBoran@users.noreply.github.com>' rsa4096 sign never
   gpg --armor --export-secret-keys 'pixopher packages' | gh secret set REPO_KEY --repo CeyhunBoran/pixopher
   ```

   Then run the `pages` workflow. Keep a copy of the key somewhere safe: GitHub
   doesn't show a secret again, and with a new key everyone has to add the
   repository again.
