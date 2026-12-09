#!/usr/bin/env bash
# Records the screenshots and the GIF in docs/media from real terminals.
#
#   docs/media/record.sh
#
# It opens an alacritty window (halfblock, inside tmux: commands on the left,
# `pxo watch` on the right) and a kitty window (graphics), draws the M2 test
# character into a scratch document with the same scripts the golden test
# uses, and grabs the window contents with ImageMagick. Nothing is typed into
# any window of yours: input goes through a private tmux server only.
#
# Needs: go, alacritty, kitty, tmux, xdotool, ImageMagick (import, convert)
# and an X display. Run it by hand when the viewer's look changes; CI does not.
# The files are screenshots, so they are not byte-reproducible.
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
out=$root/docs/media
work=$(mktemp -d)
sock=pxodemo
cleanup() {
  tmux -L "$sock" kill-server 2>/dev/null || true
  [ -n "${term_pid:-}" ] && kill "$term_pid" 2>/dev/null || true
  rm -rf "$work"
}
trap cleanup EXIT

mkdir -p "$work/bin" "$work/frames"
(cd "$root" && go build -o "$work/bin/pxo" ./cmd/pxo)
cp "$root"/internal/cli/testdata/character/*.pxs "$work/"
export PATH="$work/bin:$PATH" PIXOPHER_AUTHOR=agent
cd "$work"

# grab <name>: save the demo window as frames/<name>.png
grab() {
  local id
  id=$(xdotool search --sync --class pxodemo | sed -n 1p)
  import -window "$id" "$work/frames/$1.png"
}

# ---- 1. GIF and halfblock still: alacritty + tmux -------------------------
cat >"$work/tmux.conf" <<'CONF'
set -g status off
set -g default-terminal tmux-256color
set -ga terminal-features ',*:RGB'
set -g pane-border-style fg=colour238
set -g pane-active-border-style fg=colour238
CONF
pxo new hero.pxo --size 32x32 >/dev/null

tmux -L "$sock" -f "$work/tmux.conf" new-session -d -x 118 -y 40 -s demo \
  "env PS1='\$ ' bash --norc --noprofile"
tmux -L "$sock" split-window -h -l 76 -t demo "pxo watch --mode halfblock hero.pxo"
tmux -L "$sock" select-pane -t demo.0
alacritty --config-file /dev/null --class pxodemo \
  -o 'window.dimensions.columns=118' -o 'window.dimensions.lines=40' \
  -o 'font.size=11' -e tmux -L "$sock" attach -t demo &
term_pid=$!
sleep 3
# The terminal's start-up replies can land in the prompt; wipe the line first.
tmux -L "$sock" send-keys -t demo.0 C-u
tmux -L "$sock" send-keys -t demo.0 "clear" Enter
sleep 0.5
grab 00

frame=1
for step in 1-structure:structure 2-body:body 3-texture:texture 4-details:details; do
  file=${step%%:*}.pxs msg=${step##*:}
  tmux -L "$sock" send-keys -t demo.0 "pxo run $file -m $msg"
  sleep 0.4
  grab "$(printf %02d $frame)-typed"
  tmux -L "$sock" send-keys -t demo.0 Enter
  sleep 0.15
  grab "$(printf %02d $frame)-flash"
  sleep 1.2
  grab "$(printf %02d $frame)-done"
  frame=$((frame + 1))
done
cp "$work/frames/04-done.png" "$out/watch-halfblock.png"

# Hold times in seconds: the typed command, the flash, and the settled view.
# ffmpeg builds one palette from all frames; ImageMagick's GIF writer greyed
# the colors out.
list=$work/frames.txt
{
  echo "file '$work/frames/00.png'"; echo "duration 0.8"
  for f in 01 02 03 04; do
    echo "file '$work/frames/$f-typed.png'"; echo "duration 0.9"
    echo "file '$work/frames/$f-flash.png'"; echo "duration 0.4"
    echo "file '$work/frames/$f-done.png'"; echo "duration 1.6"
  done
  echo "file '$work/frames/04-done.png'"
} >"$list"
ffmpeg -v error -y -f concat -safe 0 -i "$list" -vf \
  "fps=10,scale=900:-1:flags=lanczos,split[a][b];[a]palettegen=stats_mode=full[p];[b][p]paletteuse=dither=none" \
  -loop 0 "$out/watch-live.gif"

tmux -L "$sock" kill-server
kill "$term_pid" 2>/dev/null || true
wait "$term_pid" 2>/dev/null || true
term_pid=

# ---- 2. kitty still: real pixels, no tmux ----------------------------------
# watch --mode kitty uses Unicode placeholders, which need kitty 0.28 or newer
# (or Ghostty). Older kitty rejects them and draws garbage, so skip then.
# Point KITTY at a newer binary if the one on PATH is old.
kitty=${KITTY:-kitty}
ver=$("$kitty" --version 2>/dev/null | sed -n 's/^kitty \([0-9]*\.[0-9]*\).*/\1/p')
if [ -n "$ver" ] && [ "$(printf '0.28\n%s\n' "$ver" | sort -V | head -n1)" = 0.28 ]; then
  "$kitty" --config NONE --class pxodemo \
    -o initial_window_width=100c -o initial_window_height=36c \
    -o font_size=11 -o remember_window_size=no \
    bash --norc --noprofile -c 'pxo watch --mode kitty hero.pxo' &
  term_pid=$!
  sleep 4
  grab kitty
  cp "$work/frames/kitty.png" "$out/watch-kitty.png"
else
  echo "skipping the kitty screenshot: kitty ${ver:-not found} is older than 0.28" >&2
fi

ls -l "$out"
