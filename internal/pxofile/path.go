package pxofile

import (
	"io/fs"
	"os"
	"path/filepath"
)

// maxLinks is how many links RealPath follows before it gives up on a loop.
const maxLinks = 40

// RealPath is the file a document path stands for: path itself, or when it is
// a symbolic link, where the link leads, also when nothing is there yet.
// Writers replace a document by renaming over it, which would replace
// the link, and the lock and the log must be the same ones under every name.
// Links among the directories of path need no help and are left as they are.
func RealPath(path string) string {
	fi, err := os.Lstat(path)
	if err != nil || fi.Mode()&fs.ModeSymlink == 0 {
		return path
	}
	if file, err := filepath.EvalSymlinks(path); err == nil {
		return file
	}
	file := path
	for range maxLinks {
		target, err := os.Readlink(file)
		if err != nil {
			return file
		}
		if !filepath.IsAbs(target) {
			dir, err := filepath.EvalSymlinks(filepath.Dir(file))
			if err != nil {
				return file
			}
			target = filepath.Join(dir, target)
		}
		file = target
	}
	return path
}
