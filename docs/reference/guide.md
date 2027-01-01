# pixopher guide

pixopher (`pxo`) draws pixel art from the command line. A document is one `.pxo` file with a palette, layers and frames; every change is one undoable step. This is all you need to draw; `pxo help <command>` has the details of one command.

## The loop

Plan the shapes, block them in with one script, look, fix, repeat, export:

```sh
pxo new potion.pxo --size 16x16
pxo run -m "block in" <<'EOF'
# one op per line, without pxo; --- starts a captioned step
ramp gen glass #3fa9a0 --steps 5
ellipse 8,10 6,5 glass
rect 6,2 4,4 glass
rect 6,1 4,2 coral
--- light it
outline --selective --light top-left
shade --light top-left
px 5,8 white
EOF
pxo show --composite --rulers --legend
pxo look
pxo lint
pxo export potion.png --scale 8
```

- **Send many ops per `run`**, not one command per pixel. A run is one transaction: if a line fails nothing is written, and one `pxo undo` takes all of it back. `pxo guide scripts` has the syntax.
- **See your work after every batch.** `pxo look` writes a PNG preview sheet and prints its path: open it if you can view images. `pxo look --on '#38b764'`, or `--on scene.png`, also shows the art at real size on the background it is for. `pxo show --composite --rulers` prints the pixels as palette keys, with coordinates you can copy into the next command. `pxo diff --grid` shows only what the last change did.
- **Run `pxo lint` before you call it done.** It names common mistakes with their coordinates. Read `info` findings as advice: unused palette colors are fine. `lint fix` repairs the simple ones, on the active layer only (`--all-frames` for every frame of it), says how many, and warns about those it left on other layers; look again after it. When a finding is deliberate, tell the document: `lint config set allow_alpha glass,smoke` for colors that are see-through on purpose (it replaces the list, so name them all), `lint config disable banding` for a whole rule.
- **Step back freely.** `pxo undo` takes back your last run or command, `pxo redo` brings it back, and `pxo log` lists what was done, with the rev of each step. `pxo restore 12` returns to rev 12.
- Add `-m "caption"` to say what you are doing. The human watching sees it live.
- `--json` on any command that prints a result gives one line of JSON; an error has a stable `code`, and often a `hint`.

## Which document, layer and frame

- **Document**: `-f file.pxo`, or the first argument after the command (`pxo info file.pxo`), or `$PIXOPHER_FILE`, or the one set by `pxo use file.pxo`, or the only `.pxo` here.
- **Drawing** goes to the active layer and frame. `layer use` and `frame use` change them, `--layer` and `--frame` do it for one call, and `@set layer=NAME frame=N` for the lines after it in a script. `layer add` does not make the new layer active. A new document has one layer, `main`. `pxo info` lists layers and frames.
- **Starting from an image**: `pxo import` makes a document from a picture, and `pxo layer import sketch.png sketch --reference` adds one to draw over; see `pxo guide palettes`.
- **Reading**: `look`, `lint` and `export` see all visible layers together. `show`, `get`, `stats` and `diff` read only the active layer unless you add `--composite`, so `show` is empty when you drew on another layer.
- **Exporting**: a `.png` holds the active frame, or `--frame N`. A `.gif` holds every frame. An icon is `pxo export app.ico --sizes 16,32,48,256`, best from a 16x16 canvas; a `.jpg` blurs, so use it only when asked.

## Values

- **Point** `x,y`: no space, `0,0` is the top-left pixel. `-2,-2` is fine; shapes are clipped to the canvas, or wrap around it in tile mode (`pxo guide tiles`).
- **Rect** `x,y w,h`: top-left and **size**, not two corners. In a flag, write it as one token: `--region 2,2,12,8`.
- **Centers** of `ellipse`, `circle` and `poly` name pixel edges: `8,8` is the middle of a 16x16 canvas and gives an even width, `8.5,8.5` is the middle of pixel 8,8 and gives an odd one. `ellipse` takes `rx,ry` and `circle` one number, all whole: for an odd height use a `.5` center, not a `.5` radius.
- **Color**: a palette key `o`, a name `ink`, a ramp `green` (its base step), a step `green:0` (darkest) or `green:-1` (lightest), a neighbor `green+1` (lighter) or `green-1` (darker), or `.` for transparent. Hex works, quoted in a shell: `'#ff8800'`. A color name wins over a ramp of the same name.
- **Names for places**: after `region set head 4,2 8,8` and `anchor set eye 6,5`, use `%head`, `%head.center` and `@eye+1,0` wherever a rect or point goes.
- **Grid**: rows of palette keys, `.` leaves a pixel alone, `_` erases it. Best for faces, hands and other small detail:

```sh
pxo grid 6,8 <<'EOF'
w..w
.oo.
EOF
```

## Commands

`<required>`, `[optional]`. A line ending in `*` also takes `--mask %region|layer`, `--layer` and `--frame`. Every op that changes the document can go in a `run` script.

```
document:
  clear [color] *
  import <image> <file> [--palette keep] [--pixelate size] [--detect-scale] [--frames] [--sheet size] [--ramps none|auto]
  info
  lint config <set|reset|disable|enable> <name> [value]
  lint fix [--rule string] [--all-frames] *
  new <file> [--size 32x32] [--bg color] [--palette default] [--ramps none|auto] [--tile x|y|xy]
  tile <off|x|y|xy>
draw:
  circle <center> <radius> <color> [--outline] *
  dither <area> <a> <b> [--pattern checker|bayer2|bayer4|bayer8] [--level 0.5] *
  ellipse <center> <radius> <color> [--outline] *
  erase <area> *
  fill <at> <color> [--contiguous=false] [--8] [--sample layer|composite] *
  gradient <rect> <ramp> [--dir down|up|right|left] [--dither none|checker|bayer2|bayer4|bayer8] *
  grid <at> <grid> [--legend string] [--opaque] *
  line <from> <to> <color> [--width 1] *
  poly <point> <point> <point> [<point> ...] <color> *
  polyline <point> <point> [<point> ...] <color> [--closed] [--raw] *
  px <at> <color> [<at> <color> ...] *
  rect <rect> <color> [--outline] *
  replace <from> <to> [--region rect] *
  stamp <part> <at> [--flip h|v] [--rot 90|180|270] [--align tl|c|bc] [--opaque] [--add-colors] *
symmetry:
  mirror <h|v> [--region rect] [--from left|right|top|bottom] *
  sym <off|x|y|xy> [--axis-x number] [--axis-y number]
parts:
  part add <name> <grid>
  part import <part> [--name string] [--replace] [--add-colors]
  part list
  part rm <name>
  part save <name> <area> [--layer string]
  part show <name> [--legend]
  part sync <source> [--add-colors]
markers:
  anchor list
  anchor rm <name> [--frame string] [--part string]
  anchor set <name> <at> [--frame string] [--part string]
  data list
  data rm <on> [<key> ...]
  data set <on> <value> [<value> ...]
  region list
  region rm <name>
  region set <name> <rect>
effects:
  aa *
  highlight [--light string] [--no-region-lights] *
  outline [--color auto] [--outer] [--inner] [--corners] [--selective] [--light string] [--no-region-lights] [--to-layer string] [--each] *
  shade [--light string] [--style hard|soft|rim] [--strength 1] [--region-light string] [--no-region-lights] [--occluder string] [--shadow int] *
transforms:
  crop <area>
  flip <h|v> [--region rect] [--all] [--move-markers] *
  resize <size> [--anchor tl|t|tr|l|c|r|bl|b|br]
  rotate <90|180|270> [--region rect] [--all] [--move-markers] *
  scale <n> [--region rect] [--all] [--move-markers] *
  shear <h|v> <k> [--step 1] [--region rect] [--all] [--move-markers] *
  shift <by> [--wrap] [--region rect] [--all] [--move-markers] *
palette:
  palette add <key> <color> <name>
  palette library [name]
  palette list
  palette load <palette> [--remap] [--match-ramps] [--ramps none|auto]
  palette rename <entry> <name>
  palette rm <entry> [--replace color]
  palette save <out>
  palette set <entry> <color>
  palette sync <source>
  palette tidy [--unused]
  palette widen
  ramp add <name> <step> [<step> ...] [--base string]
  ramp gen <name> <base> [--steps int] [--hue-shift 10] [--keys string] [--if-missing]
  ramp rm <name>
  recolor [<pair> ...] [--region rect] [--variant string]
  variant add <name> [--ramp string] [--set string] [--swap string] [--from string] [--tint color] [--amount number] [--darken number] [--hue-shift number] [--keep string] [--only string]
  variant list
  variant rm <name>
layers:
  layer add <name> [--below string] [--above string]
  layer blend <layer> <normal|multiply|add|screen>
  layer dup <layer> [name]
  layer flatten
  layer hide <layer>
  layer import <image> <name> [--at 0,0] [--palette doc] [--pixelate size] [--detect-scale] [--frames] [--reference] [--opacity int] [--below string] [--above string]
  layer lock <layer>
  layer merge <layer> [--into string]
  layer mv <layer> <index>
  layer opacity <layer> <value>
  layer reference <layer> [state]
  layer rename <layer> <to>
  layer rm <layer>
  layer show <layer>
  layer solo <layer>
  layer unlock <layer>
  layer unsolo
  layer use <layer>
frames:
  anim blink <part> <at> [<at> ...] [--frames string] [--layer string] [--align tl|c|bc]
  anim bob <layer> [<layer> ...] [--by 0,-1] [--frames all] [--move-markers]
  anim breathe <layer> [<layer> ...] [--frames all] [--split-row int] [--move-markers]
  frame add [--after string] [--dup]
  frame duration <frame> <ms>
  frame mv <frame> <to>
  frame rm <frame>
  frame shift-layer <layer> [<layer> ...] <by> [--frames all] [--move-markers]
  frame use <frame>
  onion <on|off> [--before int] [--after int]
  tween <layer> [<layer> ...] <by> [--frames all] [--ease linear|in|out|in-out] [--move-markers]
cels:
  cel link <layer> <frames> <from>
  cel unlink <layer> <frames>
tags:
  tag add <name> <range> [--dir forward|reverse|pingpong]
  tag list
  tag rm <name>
observe:
  diff [since] [--grid] [--layer string] [--composite] [--frame string]
  get <at> [--layer string] [--composite] [--frame string]
  lint [--rule string] [--fail-on error|warn|info] [--layer string] [--composite] [--frame string] [--all-frames] [--region rect] [--limit 10]
  show [--grid] [--rulers] [--legend] [--full] [--region rect] [--ansi] [--bg checker|dark|light] [--zoom int] [--layer string] [--composite] [--frame string]
  stats [--layer string] [--composite] [--frame string]
batch:
  run [script] [--pace string] [--continue-on-error]
history:
  checkpoint <name>
  log [--limit 20]
  redo [n] [--step] [--force]
  replay [--from int] [--to int] [--speed 1x] [--mode auto|halfblock|kitty|ascii]
  restore <to>
  undo [n] [--step] [--any] [--force]
output:
  export [doc.pxo] <out> [flags: pxo help export]
  look [-o string] [--zoom int] [--frame string] [--critique] [--variants] [--on string] [--at point] [--no-labels]
  tileset autotile <layer> -o <out.pxo> [--template blob47|wang16] [--preview string] [--frame string]
```

## Pixel art rules

1. **Silhouette first.** Fill the whole shape with flat color and make it readable before any detail. The silhouette tile of `look` tests it.
2. **Use few colors, in ramps.** A ramp is one material from dark to light. 4 to 16 colors are enough for a small sprite. `ramp gen` makes a ramp whose hue shifts as it gets darker, which looks livelier than adding black. The color you give it is the base, usually a middle step; a very light or dark one lands at the end, with no `+1` or `-1` beyond it, so start from the middle tone of the material.
3. **Pick one light and keep it**, usually `top-left`. Shade by form: light on the side that faces it, dark on the other. Shading that follows the outline evenly on all sides ("pillow shading") looks flat. `shade` lights every shape like a ball, and `highlight` adds a glint where it faces the light: right for heads, bottles and fruit, wrong for boxes, walls and furniture. Shade those by plane, with `wood+1` on the top and `wood-1` on the far side.
4. **Draw clean lines.** One pixel thick, no doubled corner pixels, and steps whose length stays the same or changes steadily: 2-2-2 or 1-2-3, not 1-3-1.
5. **Clusters, not noise.** Every pixel belongs to a patch of its color. Lone pixels read as dirt, except an eye or a glint.
6. **Outline with purpose.** Dark ink all around is bold; `outline --selective` uses each material's own dark steps, lighter toward the light, and is softer. It needs a ramp with two steps below the base (`ramp gen --steps 5`), or the shadow swallows it.
7. **Judge it at 1x.** Detail that can't be seen at real size is noise. Remove it.
8. **Mirror what is symmetric.** `sym x` mirrors every draw op, so you draw half. Turn it off (`sym off`) for the details that make it alive.
9. **One style per game.** Sprites that will stand next to each other share ramps, light and one kind of outline. `pxo guide shading` shows how to keep them together.

## More

`pxo guide scripts`, `pxo guide palettes`, `pxo guide shading`, `pxo guide animation`, `pxo guide tiles`. `pxo help layer` lists a group. `pxo schema <command> --json` describes a command for programs; without a name it prints all of them, about 70 KB.

<!-- generated by pixopher, do not edit -->
