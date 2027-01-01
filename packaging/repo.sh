#!/bin/bash
# Makes an apt and a dnf repository of the .deb and .rpm files in a folder, to
# be served under a URL as they are:
#
#	packaging/repo.sh <folder with packages> <output folder> <URL of the output folder>
#
# Signs with the only secret key in the gpg keyring. Needs apt-utils, gnupg and
# createrepo-c, as on Debian and Ubuntu. check.sh runs it in a container.
set -euo pipefail
in=$(realpath "$1") url=${3%/}
mkdir -p "$2"
out=$(realpath "$2")
mkdir "$out/apt" "$out/rpm" # fails if there is one already

key=$(gpg --list-secret-keys --with-colons | awk -F: '$1 == "fpr" { print $10; exit }')
[[ $key ]] || { echo "no secret key in the gpg keyring" >&2; exit 1; }
sign() { gpg --batch --yes --local-user "$key" --digest-algo SHA256 "$@"; }
gpg --armor --export "$key" >"$out/apt/pixopher.asc"
cp "$out/apt/pixopher.asc" "$out/rpm/pixopher.asc"

cd "$out/apt"
mkdir pool
cp "$in"/*.deb pool/
for arch in amd64 arm64; do
	dir=dists/stable/main/binary-$arch
	mkdir -p "$dir/by-hash/SHA512" # the strongest one in Release, which apt asks for
	apt-ftparchive --arch "$arch" packages pool >"$dir/Packages"
	[[ -s $dir/Packages ]] || { echo "no .deb for $arch in $in" >&2; exit 1; }
	gzip -9nk "$dir/Packages"
	# A cache can hold an older Packages than Release. A name made from the
	# content can't be out of date.
	for f in "$dir/Packages" "$dir/Packages.gz"; do
		cp "$f" "$dir/by-hash/SHA512/$(sha512sum "$f" | cut -d' ' -f1)"
	done
done
release=$(mktemp)
apt-ftparchive \
	-o APT::FTPArchive::Release::Origin=pixopher \
	-o APT::FTPArchive::Release::Label=pixopher \
	-o APT::FTPArchive::Release::Suite=stable \
	-o APT::FTPArchive::Release::Codename=stable \
	-o APT::FTPArchive::Release::Architectures="amd64 arm64" \
	-o APT::FTPArchive::Release::Components=main \
	-o APT::FTPArchive::Release::Acquire-By-Hash=yes \
	release dists/stable >"$release"
mv "$release" dists/stable/Release
chmod 644 dists/stable/Release
sign --clearsign --output dists/stable/InRelease dists/stable/Release
sign --armor --detach-sign --output dists/stable/Release.gpg dists/stable/Release
{
	printf 'Types: deb\nURIs: %s/apt\nSuites: stable\nComponents: main\nArchitectures: amd64 arm64\nSigned-By:\n' "$url"
	sed 's/^$/./; s/^/ /' pixopher.asc
} >pixopher.sources

# The signed index has the checksum of every package, so the packages
# themselves need no signature and stay the files of the releases page.
cd "$out/rpm"
for arch in amd64:x86_64 arm64:aarch64; do
	dir=${arch#*:}
	mkdir "$dir"
	cp "$in"/*_linux_"${arch%:*}".rpm "$dir/"
	createrepo_c --quiet "$dir"
	sign --armor --detach-sign --output "$dir/repodata/repomd.xml.asc" "$dir/repodata/repomd.xml"
done
cat >pixopher.repo <<REPO
[pixopher]
name=pixopher
baseurl=$url/rpm/\$basearch
enabled=1
gpgcheck=0
repo_gpgcheck=1
gpgkey=$url/rpm/pixopher.asc
REPO
