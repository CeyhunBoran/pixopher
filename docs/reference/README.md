# pixopher command reference

pixopher (`pxo`) is a pixel art command line for AI agents to draw with while humans watch live.

Start with the [guide](guide.md). `pxo schema --json` has the same facts for programs, and `pxo help <command>` prints one page.
`use`, `serve`, `watch`, `version`, `completion`, `schema`, `guide` and `docs` have no page here; see their `--help`.

## Guide

- [guide](guide.md): the agent manual
- [guide scripts](guide-scripts.md): How `pxo run` reads a batch of ops, and what to do when a line fails
- [guide palettes](guide-palettes.md): How to choose colors, build ramps and make variants
- [guide shading](guide-shading.md): How to give flat shapes volume with a light direction, by command and by hand
- [guide animation](guide-animation.md): How to build frames, keep them steady and export them
- [guide tiles](guide-tiles.md): How to draw a tile that repeats without a visible edge, and all the tiles a terrain needs in a game

## Document

- [clear](clear.md): Clear the target cel, or fill it with one color
- [import](import.md): Create a document from an image
- [info](info.md): Show the document's size, rev, palette size, symmetry, light, tile mode, layers, frames, regions, anchors and lint settings
- [lint config](lint-config.md): Set a lint threshold, allow a see-through color, or turn a lint rule off or on for this document
- [lint fix](lint-fix.md): Fix what the fixable lint rules find: merge near-duplicate colors, absorb orphan pixels, clear doubled corners, snap stray alpha
- [new](new.md): Create a document
- [tile](tile.md): Set tile mode: the canvas repeats, and drawing wraps around its edges

## Draw

- [circle](circle.md): Draw a filled circle, or its 1-px border, clipped to the canvas, or wrapped around it in tile mode
- [dither](dither.md): Fill an area with an ordered dither of two colors
- [ellipse](ellipse.md): Draw a filled ellipse, or its 1-px border, clipped to the canvas, or wrapped around it in tile mode
- [erase](erase.md): Make a rectangle or one pixel transparent, clipped to the canvas, or wrapped around it in tile mode
- [fill](fill.md): Flood fill the area around a pixel that has its color
- [gradient](gradient.md): Fill a rectangle with the steps of a ramp, darkest first along a direction
- [grid](grid.md): Paint a letter grid of palette keys with its top-left at a point
- [line](line.md): Draw a Bresenham line, clipped to the canvas, or wrapped around it in tile mode
- [poly](poly.md): Fill a polygon (even-odd rule, pixel centers), clipped to the canvas, or wrapped around it in tile mode
- [polyline](polyline.md): Draw lines joining points, without L-corners at the joints, clipped to the canvas, or wrapped around it in tile mode
- [px](px.md): Set pixels, each to its own color
- [rect](rect.md): Draw a filled rectangle, or its 1-px border, clipped to the canvas, or wrapped around it in tile mode
- [replace](replace.md): Replace one color with another on the target cel
- [stamp](stamp.md): Paste a part at a point, optionally flipped and rotated

## Symmetry

- [mirror](mirror.md): Copy one half onto the other, mirrored, across the symmetry axis or a rect's center
- [sym](sym.md): Set the document's symmetry: draw ops are mirrored across the axes

## Parts

- [part add](part-add.md): Add a named part from a letter grid of palette keys
- [part import](part-import.md): Copy a part of another document into this one, with its anchors and data
- [part list](part-list.md): List the parts with their sizes
- [part rm](part-rm.md): Remove a part; pixels stamped with it stay
- [part save](part-save.md): Save the pixels of a rect as a named part, transparent ones included
- [part show](part-show.md): Print a part as a grid of palette keys
- [part sync](part-sync.md): Copy the parts again that part import took from a document; pixels stamped before stay

## Markers

- [anchor list](anchor-list.md): List the anchors with their positions, where frames move them, and those of parts
- [anchor rm](anchor-rm.md): Remove an anchor and every frame's position for it, or one frame's position
- [anchor set](anchor-set.md): Name a point, adding the anchor or moving it
- [data list](data-list.md): List the values kept for the program that uses the art
- [data rm](data-rm.md): Remove values, or all that something has
- [data set](data-set.md): Keep values for the program that uses the art, such as a light's radius; a packed atlas passes them on
- [region list](region-list.md): List the regions with their rects
- [region rm](region-rm.md): Remove a region; its pixels stay
- [region set](region-set.md): Name a rect, adding the region or moving it

## Effects

- [aa](aa.md): Soften jagged edges between two colors with one in-between pixel per step
- [highlight](highlight.md): Put the lightest ramp step on the edge pixels that face the light most directly
- [outline](outline.md): Draw a 1-px line around the content of a layer, or on its border pixels
- [shade](shade.md): Light the shapes of a layer, moving each pixel along its own ramp

## Transforms

- [crop](crop.md): Cut the canvas down to a rect, or to what is drawn
- [flip](flip.md): Mirror pixels left to right (h) or top to bottom (v)
- [resize](resize.md): Change the canvas size, keeping the pixels of every layer and frame
- [rotate](rotate.md): Turn pixels clockwise by a quarter, half or three quarters
- [scale](scale.md): Enlarge pixels n times, around the area's center; --all enlarges the canvas
- [shear](shear.md): Lean pixels: h moves rows sideways, v moves columns up or down
- [shift](shift.md): Move pixels by dx,dy; what leaves the canvas is lost unless --wrap

## Palette

- [palette add](palette-add.md): Add a palette entry at the end
- [palette library](palette-library.md): List the built-in palettes, or show one with its colors and ramps
- [palette list](palette-list.md): List the palette entries (key, color, name) and the ramps
- [palette load](palette-load.md): Replace the palette with another one; colors the drawing uses stay, unless --remap repaints them
- [palette rename](palette-rename.md): Rename a palette entry
- [palette rm](palette-rm.md): Remove a palette entry; pixels using it need --replace
- [palette save](palette-save.md): Write the palette to a file that other programs read
- [palette set](palette-set.md): Change a palette entry's color; every pixel using it changes
- [palette sync](palette-sync.md): Take over the colors of another document, by name or ramp step
- [palette tidy](palette-tidy.md): Clean up the palette without changing how the drawing looks: merge equal colors and name the auto_ ones
- [palette widen](palette-widen.md): Make room for more than 82 colors: double every key (o becomes oo), so grids take two characters per pixel
- [ramp add](ramp-add.md): Add a ramp: palette entries ordered dark to light
- [ramp gen](ramp-gen.md): Generate a ramp from one color, with new palette entries name_0 (darkest) and up
- [ramp rm](ramp-rm.md): Remove a ramp; its palette entries stay
- [recolor](recolor.md): Repaint colors or ramps on every cel at once, or make a variant the palette
- [variant add](variant-add.md): Add a recolor variant: palette overrides, without copying any pixels
- [variant list](variant-list.md): List the recolor variants and what each overrides
- [variant rm](variant-rm.md): Remove a recolor variant

## Layers

- [layer add](layer-add.md): Add an empty layer on top, or next to another one
- [layer blend](layer-blend.md): Set how a layer is combined with the ones below
- [layer dup](layer-dup.md): Copy a layer, with its pixels and settings, just above it
- [layer flatten](layer-flatten.md): Bake the visible layers of every frame into one layer, as the composite shows them
- [layer hide](layer-hide.md): Hide a layer from the composite; its pixels stay
- [layer import](layer-import.md): Add an image as a new layer, or as a reference to draw over
- [layer lock](layer-lock.md): Lock a layer: drawing on it fails with layer_locked
- [layer merge](layer-merge.md): Paint a layer onto the one below it, or --into another, and remove it
- [layer mv](layer-mv.md): Move a layer to a stacking index (0 is the bottom)
- [layer opacity](layer-opacity.md): Set a layer's opacity, 0 (invisible) to 255 (opaque)
- [layer reference](layer-reference.md): Make a layer a reference to draw over, locked and left out of exports and lint, or a normal layer again
- [layer rename](layer-rename.md): Rename a layer
- [layer rm](layer-rm.md): Remove a layer with its pixels
- [layer show](layer-show.md): Show a hidden layer again
- [layer solo](layer-solo.md): Show only this layer in watch; export and render are not affected
- [layer unlock](layer-unlock.md): Unlock a layer
- [layer unsolo](layer-unsolo.md): Show all the visible layers in watch again
- [layer use](layer-use.md): Make a layer the one that commands draw on and read

## Frames

- [anim blink](anim-blink.md): Close the eyes in some frames: put the part of a closed eye over each eye
- [anim bob](anim-bob.md): Move layers up and back down over some frames, as a loop: 4 frames are rest, up, up, rest
- [anim breathe](anim-breathe.md): Let a figure breathe over some frames, as a loop: its upper part sinks by a pixel and comes back, and its feet stay
- [frame add](frame-add.md): Add an empty frame at the end, or after another frame; it keeps showing the references
- [frame duration](frame-duration.md): Set how long a frame shows, in milliseconds
- [frame mv](frame-mv.md): Move a frame to another position
- [frame rm](frame-rm.md): Remove a frame with its pixels
- [frame shift-layer](frame-shift-layer.md): Move layers by dx,dy in some frames; the other frames keep their look, also when they share its pixels
- [frame use](frame-use.md): Make a frame the one that commands draw on and read
- [onion](onion.md): Turn the onion skin of watch on or off: neighbor frames drawn as a faint tinted ghost
- [tween](tween.md): Move layers along a line over some frames, in whole pixels: each frame gets the first one's picture, farther on

## Cels

- [cel link](cel-link.md): Make a layer's cels in some frames share the pixels of one frame
- [cel unlink](cel-unlink.md): Give linked cels pixels of their own, so drawing on one leaves the others alone

## Tags

- [tag add](tag-add.md): Name a range of frames, for animations and exports
- [tag list](tag-list.md): List the tags with their frame ranges
- [tag rm](tag-rm.md): Remove a tag; its frames stay

## Observe

- [diff](diff.md): Show what changed since a rev, a checkpoint or another file, as changed pixels and header changes
- [get](get.md): Print the key, color and name at one pixel
- [lint](lint.md): Check the document for common pixel art mistakes and print findings with coordinates
- [show](show.md): Print the canvas as a grid of palette keys, or with --ansi as color
- [stats](stats.md): Print the filled pixel count, coverage, content bbox and the count of each color

## Batch

- [run](run.md): Apply a batch script as one transaction

## History

- [checkpoint](checkpoint.md): Name the document as it is now, to restore it later
- [log](log.md): Show the document's history, newest first
- [redo](redo.md): Redo what you last undid
- [replay](replay.md): Play the document's history in the terminal, step by step
- [restore](restore.md): Bring the document back to a rev or a checkpoint, as one change that undo takes back
- [undo](undo.md): Undo your last transactions

## Output

- [export](export.md): Write the document as an image, an animation, a sprite sheet, an icon, SVG or JSON
- [look](look.md): Write a preview sheet PNG: zooms, backgrounds, silhouette, changes since the last look, frames, and the art repeated in tile mode
- [tileset autotile](tileset-autotile.md): Make a new document with every tile a terrain needs, from five tiles drawn side by side

<!-- generated by pixopher, do not edit -->
