# JPEG encoder with full color resolution

A JPEG encoder derived from `image/jpeg` of Go 1.27.4
(<https://go.dev/src/image/jpeg/>), under Go's BSD 3-Clause license in
[LICENSE](LICENSE). Go's encoder always stores color at half resolution
(4:2:0), which smears the colors of pixel art over its edges.

What changed:

- Every component has full resolution (4:4:4): `writeSOF0` says so, and
  `writeSOS` writes one block of each per 8x8 pixels.
- It takes an opaque `*image.NRGBA` and a quality. The gray and YCbCr inputs,
  the options type and the decoder's half of `dct.go` are gone.

The tables, the Huffman coding and the forward DCT are unchanged. All of it is
integer math, so the same image gives the same bytes on every machine.
