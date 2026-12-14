//go:build !unix

package server

import "io/fs"

// The temp directory is already per user here.
func tempDirName() string { return program }

func ownedAndPrivate(fs.FileInfo) bool { return true }
