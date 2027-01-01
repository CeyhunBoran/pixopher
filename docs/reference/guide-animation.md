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
- **Many drawings on one image for a game**: `pxo export *.pxo --out art.png --sheet packed --atlas art.json`. The atlas finds each by name, with its anchors and what `data set anchor:flame radius=24` keeps for the game.
- An anchor can sit in another place in each frame: `anchor set hand 11,9 --frame 1`. Then `stamp sword @hand --frame 1` follows it.

## Ready-made motions

They work on frames that exist, so copy the first one as often as you need.

```sh
pxo new imp.pxo --size 16x16
pxo run -f imp.pxo -m "an imp that breathes and blinks" <<'EOF'
layer rename main body
rect 5,8 6,7 coral
layer add head
layer use head
rect 4,2 8,6 red
px 6,4 ink 6,5 ink 9,4 ink 9,5 ink
part add eye_closed r,o
anchor set eye_l 6,4
anchor set eye_r 9,4
frame add --dup
frame add --dup
frame add --dup
anim blink eye_closed @eye_l @eye_r --frames 3
anim breathe body head --move-markers
frame duration 0 400
frame duration 1 200
frame duration 2 300
frame duration 3 150
EOF
pxo look -f imp.pxo
```

- `anim breathe body head` lowers the upper part by a pixel in half of the frames, and one row of the body goes. Give each frame 200 ms or more for 4 frames, or it pants. **Name every layer of the figure**, or the head comes off. Something stiff in its hands keeps its shape with `anim bob sword --by 0,1`, which has the same rhythm. If the row that goes cuts a belt, choose another: `--split-row 18`.
- **`--move-markers` takes the anchors along** when you move what they mark, so `stamp sword @hand --frame 1` still fits. When several calls move one figure, give it to one of them.
- `anim bob ghost` moves whole layers up and back down; `--by 0,-2` goes farther. A second `breathe` or `bob` adds to the first, so `undo` before you try another.
- `anim blink PART AT...` puts a closed eye over each eye, in the last frame unless `--frames` says otherwise. The part must cover the open eye; it is made of palette keys, which `palette list` shows. Blink first, then breathe or bob, so that the closed eyes move along.
- `tween sword 8,0 --frames 0-4 --ease out` moves the picture of the first frame, to 8 px farther right in the last. Run it again with other numbers to change it.
- `frame shift-layer arm 1,0 --frames 2-3` moves a layer in those frames only, also when frames share its pixels.
- `--frames` takes `2`, `0-3`, `tag:hop` or `all`.
- To draw over an animation, `layer import walk.gif ref --reference --frames` puts one picture of the GIF under each frame and adds the frames you lack.

## A walk in four frames

Seen from the side: legs apart, legs together, apart the other way, together again. Three layers do it: the far arm and leg, the body, the near arm and leg.

```sh
pxo new walker.pxo --size 24x24
pxo run -f walker.pxo -m "a walk" <<'EOF'
ramp gen shirt #3f6fb5 --steps 5
ramp gen pants #8a5a3c --steps 5
ramp gen skin #d09870 --steps 5
layer rename main far
layer add body
layer add near
@set layer=body
rect 9,10 6,6 shirt
ellipse 12,6 4,4 skin
px 14,6 ink
outline
frame add --dup
frame add --dup
frame add --dup
--- 0: near leg in front, near arm behind
@set layer=far frame=0
line 11,15 8,19 pants-1 --width 3
rect 5,19 3,3 pants-1
line 12,11 16,14 shirt-1 --width 2
outline
@set layer=near frame=0
line 12,15 15,20 pants --width 3
rect 14,21 4,2 pants
line 11,11 7,14 shirt+1 --width 2
outline
--- 1: near leg carries, far foot lifted
@set layer=far frame=1
rect 12,14 3,4 pants-1
rect 8,17 5,3 pants-1
outline
@set layer=near frame=1
rect 11,14 3,8 pants
rect 11,21 4,2 pants
rect 11,10 2,5 shirt+1
outline
--- 2: far leg in front, near arm with it
@set layer=far frame=2
line 12,15 15,20 pants-1 --width 3
rect 14,21 4,2 pants-1
line 11,11 7,14 shirt-1 --width 2
outline
@set layer=near frame=2
line 11,15 8,19 pants --width 3
rect 5,19 3,3 pants
line 12,11 16,14 shirt+1 --width 2
outline
--- 3: far leg carries, near foot lifted
@set layer=far frame=3
rect 11,14 3,8 pants-1
rect 11,21 4,2 pants-1
outline
@set layer=near frame=3
rect 12,14 3,4 pants
rect 8,17 5,3 pants
rect 11,10 2,5 shirt+1
outline
--- rise when the legs pass
frame shift-layer body 0,-1 --frames 1
frame shift-layer body 0,-1 --frames 3
tag add walk 0-3
EOF
pxo look -f walker.pxo
```

- **Each arm swings against the leg of its side.** Arms that hang still make a walk look stiff.
- **Far limbs are one ramp step darker**, or nobody can tell which leg is in front.
- **Legs apart must read as an open triangle.** Make a leg 3 px wide: a 1-px leg vanishes between its outlines.
- The body is highest when the legs pass. What a hand holds moves with its arm.
- Lift the back foot clear off the ground in frames 1 and 3, or the figure seems to stand.

## Timing and motion

- Small sprites need few frames: 2 for a bob or a blink, 4 for a walk, 3 to 5 for an attack.
- **Hold the key poses longer.** `frame duration N MS`: 80 to 120 ms for motion, 200 ms or more for a pose.
- Move in whole pixels, by 1 or 2 px per frame at 16 to 32 px. Give heavy things fewer, slower steps.
- **Keep the volume.** When a body squashes by a row, make it a column wider. A breath of one row can do without.
- Lead with the body, and let hair, cloth and tails follow a frame later.
- Make the last frame lead back into the first. `tag add NAME 0-3 --dir pingpong` plays it back and forth.
- `lint --all-frames` checks every frame, and `frame-jitter` finds one that jumps out of line. `look` shows all frames side by side.

<!-- generated by pixopher, do not edit -->
