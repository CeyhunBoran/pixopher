# Spleen 5x8

`spleen-5x8.bdf` is Spleen 5x8 2.3.0 by Frederic Cambus
(<https://github.com/fcambus/spleen>), unchanged, under the BSD 2-Clause
license in [LICENSE](LICENSE). pixopher draws timelapse captions with it
(D80). `internal/render/spleen.go` holds its printable ASCII glyphs as Go
data; `go test ./internal/render -run TestSpleenTable -update` writes it again
from this file, and the test fails when the two drift apart.
