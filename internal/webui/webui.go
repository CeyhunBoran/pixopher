// Package webui holds the web viewer that `pxo serve` hands to a browser:
// plain HTML, CSS and JS, embedded in the binary, with no framework and no
// build step (D148).
package webui

import (
	"embed"
	"io/fs"
)

//go:embed assets
var assets embed.FS

// FS is the viewer's files, rooted so that index.html is at the top.
func FS() fs.FS {
	sub, err := fs.Sub(assets, "assets")
	if err != nil {
		panic(err) // the directory is embedded above
	}
	return sub
}
