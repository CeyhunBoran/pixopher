#!/bin/bash
# Installs the cask of a snapshot release with the brew of this machine, checks
# it like the other packages and uninstalls it. CI runs it on macOS and Linux.
#
#	packaging/check-cask.sh dist
set -euo pipefail
dist=$(cd "$1" && pwd)
here=$(cd "$(dirname "$0")" && pwd)
export HOMEBREW_NO_AUTO_UPDATE=1 HOMEBREW_NO_ANALYTICS=1

brew tap-new --no-git check/tap >/dev/null
tap=$(brew --repository check/tap)
mkdir -p "$tap/Casks"
sed "s|https://github.com/.*/releases/download/.*/|file://$dist/|" "$dist/homebrew/Casks/pixopher.rb" >"$tap/Casks/pixopher.rb"
brew install --cask check/tap/pixopher

prefix=$(brew --prefix)
staged=$(echo "$prefix"/Caskroom/pixopher/*[0-9a-z])
if [[ $(uname) == Darwin ]]; then
	# The other files show that the download was marked, so that the binaries
	# are clean because the cask cleaned them.
	xattr -p com.apple.quarantine "$staged/README.md"
	for name in pixopher pxo; do
		if xattr -p com.apple.quarantine "$staged/$name" 2>/dev/null; then
			echo "$name is still in quarantine"
			exit 1
		fi
	done
fi
bash "$here/verify.sh" "$prefix/etc/bash_completion.d" "$prefix/share/zsh/site-functions" "$prefix/share/fish/vendor_completions.d" "$staged" "$staged"
brew uninstall --cask pixopher
brew untap check/tap
if command -v pxo; then
	echo "pxo is still there"
	exit 1
fi
