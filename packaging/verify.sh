#!/bin/bash
# Checks an installed package: bash, zsh and fish files must be
# at the paths in $1 $2 $3, licenses in $4, palette credits in $5, and the bash ones must complete a command.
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
