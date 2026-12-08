package engine

import (
	"os"
	"time"
)

// renameDelays is the wait before each retry of a rename that another
// process blocked. It sums to one second, half the default lock timeout, so
// a writer waiting on the lock still gets its turn (D75, D102).
var renameDelays = []time.Duration{
	10 * time.Millisecond,
	20 * time.Millisecond,
	40 * time.Millisecond,
	80 * time.Millisecond,
	150 * time.Millisecond,
	200 * time.Millisecond,
	250 * time.Millisecond,
	250 * time.Millisecond,
}

// renameOver renames tmp over path. On Windows a rename that fails because
// another process has path open is retried for about a second; elsewhere,
// and for any other error, it fails at once.
func renameOver(tmp, path string) error {
	return retryRename(tmp, path, os.Rename, renameBlocked, time.Sleep, renameDelays)
}

// retryRename calls rename, and while it fails with an error that
// transient accepts, sleeps for the next of delays and calls it again. It
// returns nil on success, the error at once when it is not transient, and
// the last error once delays run out.
func retryRename(oldpath, newpath string, rename func(string, string) error,
	transient func(error) bool, sleep func(time.Duration), delays []time.Duration) error {
	err := rename(oldpath, newpath)
	for _, d := range delays {
		if err == nil || !transient(err) {
			return err
		}
		sleep(d)
		err = rename(oldpath, newpath)
	}
	return err
}
