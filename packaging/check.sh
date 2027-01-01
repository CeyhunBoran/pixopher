#!/bin/bash
# Installs the packages of a snapshot release in containers, the way a user
# would, and checks both commands, their completions and the licenses.
#
#	goreleaser release --snapshot --clean --skip=docker
#	packaging/check.sh                 # all, at the same time
#	packaging/check.sh deb aur         # or some: deb rpm aur cask docker repo
#
# Needs docker, and amd64. Nothing is published, and the containers have no
# access to the working tree. CI installs the cask with check-cask.sh instead,
# on a Mac and on Linux; the image for it here is a 2 GB download.
set -uo pipefail
cd "$(dirname "$0")/.."
dist=$PWD/dist
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

run() { docker run --rm --platform linux/amd64 -v "$dist:/dist:ro" -v "$PWD/packaging:/check:ro" "$@"; }

check_deb() {
	run debian:stable-slim bash -ec '
		rm -f /etc/dpkg/dpkg.cfg.d/docker # drops /usr/share/doc on install
		dpkg -i /dist/pixopher_*_linux_amd64.deb
		bash /check/verify.sh /usr/share/bash-completion/completions /usr/share/zsh/vendor-completions /usr/share/fish/vendor_completions.d /usr/share/doc/pixopher /usr/share/doc/pixopher
		dpkg -r pixopher && ! command -v pxo'
}

# dnf, because rpm -i refuses a package that is not signed.
check_rpm() {
	run fedora:latest bash -ec '
		dnf install -y --disablerepo="*" /dist/pixopher_*_linux_amd64.rpm
		bash /check/verify.sh /usr/share/bash-completion/completions /usr/share/zsh/site-functions /usr/share/fish/vendor_completions.d /usr/share/licenses/pixopher /usr/share/doc/pixopher
		rpm -e pixopher && ! command -v pxo'
}

# makepkg takes a source it finds next to the PKGBUILD instead of downloading.
# Its two tools from base-devel go into an image, which docker keeps for the
# next time.
check_aur() {
	docker build -t pixopher-check-aur - <<<"FROM archlinux:latest
RUN pacman -Sy --noconfirm fakeroot debugedit" || return 1
	run pixopher-check-aur bash -ec '
		useradd -m build && cd /home/build
		cp /dist/aur/pixopher-bin.pkgbuild PKGBUILD
		source PKGBUILD
		cp /dist/pixopher_*_linux_amd64.tar.gz "${source_x86_64%%::*}"
		chown -R build . && su build -c "makepkg --nodeps"
		pacman -U --noconfirm pixopher-bin-*.pkg.tar.*
		bash /check/verify.sh /usr/share/bash-completion/completions /usr/share/zsh/site-functions /usr/share/fish/vendor_completions.d /usr/share/licenses/pixopher-bin /usr/share/licenses/pixopher-bin
		pacman -R --noconfirm pixopher-bin && ! command -v pxo'
}

check_cask() {
	run ghcr.io/homebrew/brew:latest bash /check/check-cask.sh /dist
}

# The image without buildx: the context goreleaser would make, for amd64.
check_docker() {
	local c=$work/context image=pixopher-check:$$ status=0
	mkdir -p "$c/linux/amd64" "$c/third_party/spleen" "$c/internal/jpeg444" "$c/palettes" "$work/out"
	tar -xzf "$dist"/pixopher_*_linux_amd64.tar.gz -C "$c/linux/amd64" pixopher pxo &&
		cp LICENSE "$c" &&
		cp third_party/spleen/LICENSE "$c/third_party/spleen" &&
		cp internal/jpeg444/LICENSE "$c/internal/jpeg444" &&
		cp palettes/README.md "$c/palettes" &&
		docker build -q --build-arg TARGETPLATFORM=linux/amd64 -t "$image" -f packaging/Dockerfile "$c" || return 1
	# As the calling user, so the files are theirs and not root's.
	pxo() { docker run --rm --user "$(id -u):$(id -g)" -v "$work/out:/work" "$image" "$@"; }
	{ pxo version && pxo new a.pxo --size 8x8 && pxo rect 1,1 6,6 blue -f a.pxo &&
		pxo look a.pxo && pxo export a.pxo a.png &&
		[[ -s $work/out/a.png && -O $work/out/a.png ]] &&
		docker run --rm --entrypoint sh "$image" -c 'pixopher version && ls /usr/share/licenses/pixopher && grep -q CC-BY /usr/share/doc/pixopher/PALETTES.md'; } || status=1
	docker rmi "$image" >/dev/null
	return $status
}

# The apt and dnf repositories, with a key made for the check, from files and
# not from a web server. An index that another key signed must be refused.
check_repo() {
	docker build -t pixopher-check-repo - <<<"FROM debian:stable-slim
RUN apt-get update && apt-get install -y --no-install-recommends apt-utils gnupg createrepo-c" || return 1
	mkdir "$work/repo"
	run -v "$work/repo:/repo" pixopher-check-repo bash -ec '
		trap "chown -R '"$(id -u):$(id -g)"' /repo" EXIT
		gpg --batch --quiet --passphrase "" --quick-gen-key check rsa3072 sign never
		/check/repo.sh /dist /repo file:///repo
		gpg --batch --quiet --passphrase "" --quick-gen-key other rsa3072 sign never
		cp -r /repo/apt /repo/bad-apt && cp -r /repo/rpm /repo/bad-rpm
		cd /repo/bad-apt/dists/stable && rm Release.gpg
		gpg --batch --yes -u other --clearsign -o InRelease Release
		cd /repo/bad-rpm/x86_64/repodata && gpg --batch --yes -u other --armor --detach-sign -o repomd.xml.asc repomd.xml' || return 1
	local image
	for image in debian:stable-slim ubuntu:22.04; do
		run -v "$work/repo:/repo:ro" "$image" bash -ec '
			rm -f /etc/dpkg/dpkg.cfg.d/{docker,excludes} /etc/apt/sources.list
			rm -f /etc/apt/sources.list.d/*
			sed "s#/repo/apt#/repo/bad-apt#" /repo/apt/pixopher.sources >/etc/apt/sources.list.d/pixopher.sources
			if apt-get update --error-on=any; then echo "took another key"; exit 1; fi
			cp /repo/apt/pixopher.sources /etc/apt/sources.list.d/
			apt-get update --error-on=any
			apt-get install -y pixopher
			bash /check/verify.sh /usr/share/bash-completion/completions /usr/share/zsh/vendor-completions /usr/share/fish/vendor_completions.d /usr/share/doc/pixopher /usr/share/doc/pixopher' || return 1
	done
	run -v "$work/repo:/repo:ro" fedora:latest bash -ec '
		sed "s#/repo/rpm/.basearch#/repo/bad-rpm/\$basearch#" /repo/rpm/pixopher.repo >/etc/yum.repos.d/pixopher.repo
		if dnf install -y --repo=pixopher pixopher; then echo "took another key"; exit 1; fi
		cp /repo/rpm/pixopher.repo /etc/yum.repos.d/
		dnf clean all
		dnf install -y --repo=pixopher pixopher
		bash /check/verify.sh /usr/share/bash-completion/completions /usr/share/zsh/site-functions /usr/share/fish/vendor_completions.d /usr/share/licenses/pixopher /usr/share/doc/pixopher'
}

[[ $# -gt 0 ]] || set -- deb rpm aur cask docker repo
declare -A pids
for kind in "$@"; do
	(set -e; "check_$kind") >"$work/$kind.log" 2>&1 &
	pids[$kind]=$!
done
failed=0
for kind in "$@"; do
	if wait "${pids[$kind]}"; then
		echo "ok   $kind"
	else
		failed=1
		echo "FAIL $kind"
		tail -n 25 "$work/$kind.log" | sed 's/^/     /'
	fi
done
exit $failed
