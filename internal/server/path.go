package server

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
)

// File name endings of what a server leaves in the runtime directory for a
// document: its Unix socket, or with TCP the file naming the port and token.
const (
	sockExt = ".sock"
	portExt = ".port"
)

// port is the content of a port file.
type port struct {
	Network string `json:"network,omitempty"` // of Address: tcp when empty, or unix
	Address string `json:"address"`
	Token   string `json:"token"`
}

// runtimeDirs are where a server may listen, best first. A client looks in
// all of them, because its environment may differ from the server's.
func runtimeDirs(getenv func(string) string) []string {
	var dirs []string
	if x := getenv("XDG_RUNTIME_DIR"); filepath.IsAbs(x) {
		dirs = append(dirs, filepath.Join(x, program))
	}
	return append(dirs, filepath.Join(os.TempDir(), tempDirName()))
}

// private reports whether dir is a directory that only this user can put
// files in. The temp directory is shared, so another user's directory there
// is never trusted.
func private(dir string) bool {
	fi, err := os.Lstat(dir)
	return err == nil && fi.IsDir() && ownedAndPrivate(fi)
}

// key names the document at the absolute path in the runtime directory.
// Every path to one file gives the same key. It is short because a Unix
// socket path is limited to about 100 bytes.
func key(path string) string {
	if p, err := filepath.EvalSymlinks(path); err == nil {
		path = p
	} else if dir, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
		path = filepath.Join(dir, filepath.Base(path)) // not created yet
	}
	sum := sha256.Sum256([]byte(path))
	return hex.EncodeToString(sum[:8])
}
