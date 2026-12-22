#!/usr/bin/env bash
# Draws the castle in the README, and writes ../castle.gif,
# ../castle-night.gif and ../castle-timelapse.gif.
#
#   docs/media/castle/draw.sh          draw and export
#   docs/media/castle/draw.sh --live   the same, stroke by stroke in the web viewer
#
# The document stays in a scratch folder. Exports are deterministic, so
# running this again gives the same files.
set -euo pipefail
case "${1:-}" in '' | --live) ;; *) sed -n '2,9p' "$0"; exit 2 ;; esac

here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
srv=
cleanup() {
  if [ -n "$srv" ]; then kill "$srv" 2>/dev/null || true; wait "$srv" 2>/dev/null || true; fi
  rm -rf "$work"
}
trap cleanup EXIT

(cd "$here/../../.." && go build -o "$work/pxo" ./cmd/pxo)
export PATH="$work:$PATH" PIXOPHER_FILE="$work/castle.pxo" PIXOPHER_AUTHOR=agent

pxo new "$PIXOPHER_FILE" --size 192x128 --palette none
if [ "${1:-}" = --live ]; then
  pxo serve "$PIXOPHER_FILE" --open &
  srv=$!
  read -rp $'Press Enter once the viewer shows the empty canvas...\n'
fi

pxo run "$here/1-setup.pxs"
for step in 2-sky-and-mountains 3-castle 4-bridge-and-woods 5-foreground; do
  pxo run "$here/$step.pxs" --pace 30ms
done
still=$(pxo info --json | sed -n 's/.*"rev":\([0-9]*\).*/\1/p')
pxo run "$here/6-animate.pxs"
pxo run "$here/7-night.pxs"

pxo export "$here/../castle.gif" --tag day --scale 4
# The light is on hidden layers, so only the night export shows it.
pxo export "$here/../castle-night.gif" --tag day --scale 4 --variant night --include-hidden
# From rev 2, after the palette and the layers, to the finished still.
pxo export --timelapse "$here/../castle-timelapse.gif" --from 2 --to "$still" \
  --scale 4 --fps 2 --duration 0 --captions

if [ -n "$srv" ]; then read -rp $'Done. Enter stops the viewer.\n'; fi
