package engine

import (
	"os"
	"time"

	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// LockPath returns the lock file path of the document at path. The lock file
// is never deleted: removing it while another process waits on it would let
// two writers hold "the" lock at once.
func LockPath(path string) string { return path + ".lock" }

// DocLock is the lock of a document, held over many transactions.
type DocLock struct {
	path string
	l    *fileLock
}

// Lock takes the lock of the document at path. `serve` holds it for as long as
// it serves the document.
func Lock(path string, timeout time.Duration) (*DocLock, error) {
	path = LockPath(pxofile.RealPath(path))
	l, err := acquire(path, timeout)
	if err != nil {
		return nil, err
	}
	return &DocLock{path, l}, nil
}

// Renew makes sure that the lock still keeps other writers out: when someone
// deleted the lock file, it takes the lock of the file that is there now.
func (d *DocLock) Renew(timeout time.Duration) error {
	if d.l.at(d.path) {
		return nil
	}
	l, err := acquire(d.path, timeout)
	if err != nil {
		return err
	}
	_ = d.l.release()
	d.l = l
	return nil
}

// Release drops the lock.
func (d *DocLock) Release() { _ = d.l.release() }

// lockPoll is how often a busy lock is retried.
const lockPoll = 5 * time.Millisecond

// fileLock is an exclusive advisory lock on a lock file.
type fileLock struct{ f *os.File }

// acquire takes the lock at path, retrying until timeout. A lock held by
// another writer for longer fails with `locked`.
func acquire(path string, timeout time.Duration) (*fileLock, error) {
	deadline := time.Now().Add(timeout)
	for {
		l, err := tryAcquire(path)
		if l != nil || err != nil {
			return l, err
		}
		if time.Now().After(deadline) {
			return nil, errs.New(errs.Locked, "%s is locked by another writer", path).
				WithHint("waited %s; retry, and if it stays locked, stop the `pxo serve` or the stuck pixopher process that holds it", timeout)
		}
		time.Sleep(lockPoll)
	}
}

// tryAcquire takes the lock at path, or returns nil when it is taken. Someone
// may delete the file between the opening and the locking of it, and the
// next writer would lock a new one, so only the file still at path counts.
func tryAcquire(path string) (*fileLock, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, ioErr(err)
	}
	ok, err := tryLock(f)
	if err != nil {
		_ = f.Close()
		return nil, ioErr(err)
	}
	l := &fileLock{f}
	if ok && l.at(path) {
		return l, nil
	}
	_ = f.Close()
	return nil, nil
}

// at reports whether the file at path is the one that l locks.
func (l *fileLock) at(path string) bool {
	mine, err := l.f.Stat()
	if err != nil {
		return false
	}
	there, err := os.Stat(path)
	return err == nil && os.SameFile(mine, there)
}

// release drops the lock. Closing the file releases it on every platform.
func (l *fileLock) release() error {
	unlock(l.f)
	return l.f.Close()
}
