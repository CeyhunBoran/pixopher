#!/usr/bin/env bash
# Draws an animated sunset lake live in the web viewer, then exports it.
#
#   demo.sh          serve and open the viewer, draw on Enter, export
#   demo.sh draw     only draw into lake.pxo (paced if a viewer is connected)
#   demo.sh export   only write out/
#
# PACE=30ms demo.sh draws faster. Every run starts lake.pxo over.
set -euo pipefail
cd "$(dirname "$0")"
bin=$(mktemp -d); trap 'rm -rf "$bin"; [ -z "${srv:-}" ] || kill "$srv" 2>/dev/null || true' EXIT
(cd ../.. && go build -o "$bin/pxo" ./cmd/pxo)
export PATH="$bin:$PATH" PIXOPHER_FILE=$PWD/lake.pxo PIXOPHER_AUTHOR=agent
pace=${PACE:-60ms}

fresh() { pxo new lake.pxo --size 160x96 --palette none --force; pxo run 1-setup.pxs; }
draw() {
  for f in 2-sky-and-mountains 3-lake 4-shore-and-cabin; do pxo run "$f.pxs" --pace "$pace"; done
  pxo checkpoint still
  pxo run 5-animate.pxs
  pxo run 6-variants.pxs
  pxo checkpoint finished
}
export_all() {
  mkdir -p out
  local still
  still=$(pxo log --json | python3 -c 'import json,sys
def walk(v):
    if isinstance(v, dict):
        if v.get("name", v.get("checkpoint")) == "still" and "rev" in v: print(v["rev"]); sys.exit()
        v = list(v.values())
    if isinstance(v, list):
        for x in v: walk(x)
walk(json.load(sys.stdin))')
  pxo export 'out/lake-{variant}.png' --variants default,night,winter --frame 0 --scale 8
  pxo export 'out/lake-{variant}.gif' --variants default,night,winter --tag evening --scale 6
  pxo export --timelapse out/timelapse.gif --from 2 --to "$still" --scale 6 --fps 2 --duration 0 --captions
}
case "${1:-all}" in
  draw) fresh; draw ;;
  export) export_all ;;
  all)
    fresh
    pxo serve lake.pxo --open & srv=$!
    read -rp $'Press Enter once the viewer shows the empty canvas...\n'
    draw; export_all
    read -rp $'Done. Scrub, replay or play the loop in the viewer; Enter stops the server.\n' ;;
  *) sed -n '2,8p' "$0"; exit 2 ;;
esac
