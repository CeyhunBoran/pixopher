#!/bin/bash
# Installs the packages of a snapshot release in containers, the way a user
# would, and checks both commands, their completions and the licenses.
#
#	goreleaser release --snapshot --clean --skip=docker
#	packaging/check.sh                 # all, at the same time
#	packaging/check.sh deb aur         # or some: deb rpm aur cask docker
#
# Needs docker, and amd64. Nothing is published, and the containers have no
# access to the working tree. macOS is not covered: the cask is installed on
# Linux.
set -uo pipefail
cd "$(dirname "$0")/.."
dist=$PWD/dist
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# Runs in each container after the install: bash, zsh and fish files must be
# at the paths in $1 $2 $3, licenses in $4, palette credits in $5, and the bash ones must complete a command.
cat >"$work/verify.sh" <<'V'
set -E
trap 'echo "line $LINENO failed: $BASH_COMMAND"; exit 1' ERR
for name in pixopher pxo; do
	"$name" version
	grep -q "^#compdef $name\$" "$2/_$name"
	grep -q "complete -c $name " "$3/$name.fish"
	grep -q "__start_$name $name\$" "$1/$name"
	(
		source "$1/$name"
		# What bash-completion would fill in for "NAME outl<TAB>".
		_init_completion() { cur=outl prev=$name words=("$name" outl) cword=1; }
		__ltrim_colon_completions() { :; }
		compopt() { :; } # only works inside a real completion
		COMP_WORDS=("$name" outl) COMP_CWORD=1 COMP_LINE="$name outl" COMP_POINT=$((${#name} + 5)) COMP_TYPE=9
		"__start_$name"
		[[ ${COMPREPLY[*]} == outline* ]]
	)
done
[[ $(grep -lis copyright "$4"/LICENSE* "$4"/copyright | wc -l) -eq 3 ]]
grep -q CC-BY "$5/PALETTES.md" # a palette that asks for credit
cd "$(mktemp -d)"
pxo new a.pxo --size 8x8 >/dev/null
pxo rect 1,1 6,6 blue >/dev/null
pxo export a.png >/dev/null
[[ -s a.png ]]
V

run() { docker run --rm --platform linux/amd64 -v "$dist:/dist:ro" -v "$work:/check:ro" "$@"; }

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
	run -e HOMEBREW_NO_AUTO_UPDATE=1 -e HOMEBREW_NO_ANALYTICS=1 ghcr.io/homebrew/brew:latest bash -ec '
		brew tap-new --no-git check/tap >/dev/null
		tap=$(brew --repository check/tap)
		mkdir -p "$tap/Casks"
		sed "s|https://github.com/.*/|file:///dist/|" /dist/homebrew/Casks/pixopher.rb >"$tap/Casks/pixopher.rb"
		brew install --cask check/tap/pixopher
		p=$(brew --prefix)
		bash /check/verify.sh "$p/etc/bash_completion.d" "$p/share/zsh/site-functions" "$p/share/fish/vendor_completions.d" "$p"/Caskroom/pixopher/*[0-9a-z] "$p"/Caskroom/pixopher/*[0-9a-z]
		brew uninstall --cask pixopher && ! command -v pxo'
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

[[ $# -gt 0 ]] || set -- deb rpm aur cask docker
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
