package engine

import (
	"errors"
	"runtime"
	"syscall"

	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// WatchErr is the io error for a file watch of name that can't start.
func WatchErr(name string, err error) error {
	e := errs.New(errs.IO, "can't watch %s for changes: %v", name, err)
	if hint := watchHint(runtime.GOOS, err); hint != "" {
		return e.WithHint("%s", hint)
	}
	return e
}

// watchHint names the limit that err ran into. Linux has two for watching files:
// how many watchers a user has, which is low (often 128) and shared by all
// programs, and how many files and directories they watch.
func watchHint(goos string, err error) string {
	switch {
	case errors.Is(err, syscall.EMFILE) && goos == "linux":
		return "too many programs are watching files: close some, or raise the limit with `sudo sysctl fs.inotify.max_user_instances=512`"
	case errors.Is(err, syscall.EMFILE):
		return "too many files are open: close some programs, or raise the limit with `ulimit -n`"
	case errors.Is(err, syscall.ENOSPC) && goos == "linux":
		return "too many files are being watched: close some programs, or raise fs.inotify.max_user_watches with `sudo sysctl`"
	}
	return ""
}
