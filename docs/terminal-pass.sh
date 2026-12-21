#!/usr/bin/env bash
# Drives the manual pass on real terminals before a release; the checklist
# is docs/terminal-pass.md. You open the terminals and panes yourself and
# run one step at a time; nothing is typed into any window for you.
#
#   docs/terminal-pass.sh setup      build pxo and make a fresh hero.pxo
#   docs/terminal-pass.sh draw       draw the test character, one step a second
#   docs/terminal-pass.sh paced      redraw it with --pace 40ms (needs serve)
#   docs/terminal-pass.sh flicker    60 one-pixel changes, 0.15 s apart
#   docs/terminal-pass.sh cap        a paced run that reaches the 2-minute cap
#   docs/terminal-pass.sh look       write look sheets with and without labels
#   docs/terminal-pass.sh env        print the lines that put pxo on PATH,
#                                    go to the work directory and define
#                                    `pass`, so `pass draw` works from there
#   docs/terminal-pass.sh clean      remove the work directory
#
# Everything happens in $PXO_PASS_DIR (default /tmp/pxo-pass), so every pane
# can share it: run `eval "$(docs/terminal-pass.sh env)"` in each one.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
work=${PXO_PASS_DIR:-/tmp/pxo-pass}
export PATH="$work/bin:$PATH" PIXOPHER_AUTHOR=agent

need() {
  if [ ! -x "$work/bin/pxo" ]; then
    echo "run '$0 setup' first" >&2
    exit 1
  fi
  cd "$work"
}

# An empty hero.pxo. --force replaces it through a running serve too, so
# the viewers stay on it.
fresh() {
  rm -rf "$work/.pixopher"
  (cd "$work" && pxo new hero.pxo --size 32x32 --force >/dev/null)
}

case ${1:-} in
setup)
  mkdir -p "$work/bin"
  (cd "$root" && go build -o "$work/bin/pxo" ./cmd/pxo)
  cp "$root"/internal/cli/testdata/character/*.pxs "$work/"
  fresh
  echo "ready in $work"
  echo "versions: $(command -v kitty >/dev/null && kitty --version || echo 'kitty missing')," \
    "$(command -v tmux >/dev/null && tmux -V || echo 'tmux missing')," \
    "$(command -v alacritty >/dev/null && alacritty --version || echo 'alacritty missing')"
  echo "in each pane: eval \"\$($0 env)\""
  ;;
env)
  echo "export PATH=\"$work/bin:\$PATH\" PIXOPHER_AUTHOR=agent; cd \"$work\""
  echo "pass() { \"$root/docs/terminal-pass.sh\" \"\$@\"; }"
  ;;
draw)
  need
  fresh
  sleep 1
  for step in 1-structure:structure 2-body:body 3-texture:texture 4-details:details; do
    pxo run "${step%%:*}.pxs" -m "${step##*:}" >/dev/null
    echo "drew ${step##*:}"
    sleep 1
  done
  ;;
paced)
  need
  fresh
  sleep 1
  for step in 1-structure:structure 2-body:body 3-texture:texture 4-details:details; do
    pxo run "${step%%:*}.pxs" -m "${step##*:}" --pace 40ms >/dev/null
    echo "drew ${step##*:}"
  done
  ;;
flicker)
  need
  for i in $(seq 0 59); do
    x=$((i % 32)) y=$((i / 32 * 31))
    if [ $((i % 2)) -eq 0 ]; then c='#f4f4f4'; else c='#ef7d57'; fi
    pxo px "$x,$y" "$c" >/dev/null
    sleep 0.15
  done
  echo "done: 60 changes"
  ;;
cap)
  need
  # 16 calls at 10 s would wait 150 s; the cap stops the waits at 120 s.
  s=$(mktemp)
  for x in $(seq 0 15); do echo "px $x,16 #73eff7"; done >"$s"
  echo "started $(date +%T); expect it to end about 2 minutes later"
  start=$(date +%s)
  pxo run "$s" --pace 10s >/dev/null
  rm -f "$s"
  echo "ended $(date +%T), after $(($(date +%s) - start)) s"
  ;;
look)
  need
  pxo look -o look-labels.png >/dev/null
  pxo look --no-labels -o look-plain.png >/dev/null
  echo "$work/look-labels.png"
  echo "$work/look-plain.png"
  ;;
clean)
  rm -rf "$work"
  ;;
*)
  sed -n '2,19p' "$0" | sed 's/^# \{0,1\}//'
  exit 2
  ;;
esac
