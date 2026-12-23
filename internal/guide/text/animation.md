# Animation

How to build frames, keep them steady and export them.

Finish one good frame first. Then copy it and move parts, so everything that should stay still does.

```sh
pxo new slime.pxo --size 16x16
pxo run -m "first frame" <<'EOF'
ramp gen slime #6abe30 --steps 5
ellipse 8,10 6,4 slime
outline --selective --light top-left
shade --light top-left
px 6,9 ink 10,9 ink
EOF
pxo frame add --dup
pxo frame use 1
pxo shift 0,-1 -m "hop"
pxo frame duration 0 200
pxo tag add hop 0-1
pxo look
pxo export slime.gif --tag hop --scale 8
pxo export slime.png --sheet row --atlas slime.json
```

- Frames count from 0. `frame use N` picks the one you draw on; `--frame N` does it for one call.
- `frame add --dup` copies the last frame and puts the copy after it; `--after N` copies frame N instead.
- **Put moving parts on their own layers** (`layer add arm`), then move one with `shift 1,0 --layer arm --frame 1`. `shift 0,-1 --region %head` moves part of a layer.
- **Share what doesn't move.** `cel link body all 0` shows frame 0's body in every frame, so a fix to it appears in all of them.
- An anchor can sit in another place in each frame: `anchor set hand 11,9 --frame 1`. Then `stamp sword @hand --frame 1` follows it.

## Timing and motion

- Small sprites need few frames: 2 for a bob or a blink, 4 for a walk, 3 to 5 for an attack.
- **Hold the key poses longer.** `frame duration N MS`: 80 to 120 ms for motion, 200 ms or more for a pose.
- Move in whole pixels, by 1 or 2 px per frame at 16 to 32 px. Give heavy things fewer, slower steps.
- **Keep the volume.** When a body squashes by a row, make it a column wider.
- Lead with the body, and let hair, cloth and tails follow a frame later.
- Make the last frame lead back into the first. `tag add NAME 0-3 --dir pingpong` plays it back and forth.
- `lint --all-frames` checks every frame, and `frame-jitter` finds one that jumps out of line. `look` shows all frames side by side.
