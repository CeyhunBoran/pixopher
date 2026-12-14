//go:build unix

package server

import (
	"io/fs"
	"os"
	"strconv"
	"syscall"
)

// tempDirName is the runtime directory's name in the shared temp directory,
// one per user.
func tempDirName() string { return program + "-" + strconv.Itoa(os.Getuid()) }

func ownedAndPrivate(fi fs.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Getuid() && fi.Mode().Perm()&0o022 == 0
}
