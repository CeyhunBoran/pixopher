#!/bin/bash
# Draws a small document with a released pxo and keeps the files, so that a
# test can check that later builds still open them, show the same picture and
# go back through the history. Run it once per release:
#
#	testdata/releases/make.sh <pxo of that release> v0.7.0
#
# Commands that the release doesn't have yet fail and are skipped. shot saves
# the picture of the moment as the release itself draws it. Never run it again
# for a release that is already here: the files are the evidence.
set -uo pipefail
pxo=$(realpath "$1")
dir=$(cd "$(dirname "$0")" && pwd)/$2
mkdir "$dir" || exit 1
cd "$dir" || exit 1
unset PIXOPHER_JSON PIXOPHER_AUTHOR
p() { "$pxo" "$@" >/dev/null 2>&1; }
shot() {
	local rev
	rev=$("$pxo" info | awk '$1 == "rev" { print $2 }')
	local out=${PIXOPHER_FILE%.pxo}.rev$rev.png
	p export "$out" --frame 0 || p export "$out" # 0.1 has no frames
}

export PIXOPHER_FILE=hero.pxo
p new hero.pxo --size 16x16
p sym x
p rect 3,3 5,8 blue
p sym off
p region set head 3,3 10,4
p anchor set hand 12,9
p part add eye <<'GRID'
bb.
.bb
GRID
p stamp eye @hand
shot
p undo
p redo
p run - <<'SCRIPT'
--- step "a belt"
line 3,8 12,8 red
--- step "a buckle"
px 7,8 #ffcc00 8,8 #ffcc00
SCRIPT
p palette rename auto_ffcc00 gold
p ramp gen gem '#38b764'
p circle 8,12 2 gem
p shade --light left
p outline --selective
p shade --region-light %head=right
p highlight
shot
p checkpoint dressed
p layer add glow
p layer use glow
p rect 5,5 6,2 '#ffffff80'
p layer blend glow add
p layer opacity glow 200
p frame add --dup
p frame add --dup
p frame duration 1 250
p shift 0,1 --frame 1
p anchor set hand 12,10 --frame 1
p tag add idle 0-1 --dir pingpong
p cel link main 2 0
p tween glow 3,0 --frames 0-2
p onion on
p layer solo glow
p layer unsolo
p variant add night --ramp 'gem=#102030,#203040,#304050,#405060,#506070'
p variant add dusk --set gold=#aa7700
p lint config set max_colors 40
p lint config disable banding
p lint config set allow_alpha auto_ffffff80
p tile x
shot
p resize 20x18 --anchor c
p flip h --all
p layer dup main copy
p layer mv copy 0
p layer rm main
p frame mv 2 0
shot
p restore dressed
p undo
shot

# A wide document: rows of counted keys, and keys of two characters.
export PIXOPHER_FILE=wide.pxo
p new wide.pxo --size 200x6
p rect 0,0 150,3 red
p line 0,5 199,5 blue
shot
p palette widen
p rect 160,1 30,2 green
shot
# Frames that share the pixels of another one, still linked when saved. The
# picture is of frame 0, which is a link.
export PIXOPHER_FILE=links.pxo
p new links.pxo --size 8x8
p rect 1,1 4,4 red
p frame add --dup
p frame add --dup
p px 6,6 blue --frame 1
p cel link main 0 1
p cel link main 2 1
shot

rm -rf .pixopher ./*.lock
