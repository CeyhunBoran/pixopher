package engine

import (
	"os"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// TestDeletedLockFile: a holder whose lock file was deleted takes the new one,
// and fails while another writer has that.
func TestDeletedLockFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("an open file can't be deleted")
	}
	path := newFile(t)
	l, err := Lock(path, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Release()
	const short = 10 * time.Millisecond
	if err := os.Remove(LockPath(path)); err != nil {
		t.Fatal(err)
	}
	other, err := Lock(path, short)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Renew(short); errs.CodeOf(err) != errs.Locked {
		t.Errorf("Renew = %v while another writer has the lock", err)
	}
	other.Release()
	if err := l.Renew(short); err != nil {
		t.Error(err)
	}
	if _, err := Lock(path, short); errs.CodeOf(err) != errs.Locked {
		t.Errorf("Lock = %v after Renew", err)
	}
}

// TestLocksTheFileThatIsThere: a writer that waited doesn't end up with the lock of
// a file deleted meanwhile.
func TestLocksTheFileThatIsThere(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("an open file can't be deleted")
	}
	file := LockPath(newFile(t))
	first, err := acquire(file, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan *fileLock)
	go func() {
		l, err := acquire(file, 5*time.Second)
		if err != nil {
			t.Error(err)
		}
		got <- l
	}()
	time.Sleep(20 * time.Millisecond)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	second := <-got
	if second == nil || !second.at(file) {
		t.Error("the lock is not of the file at the path")
	} else {
		_ = second.release()
	}
	_ = first.release()
}

// TestLooksAtOnce: looks at many documents that end together are all recorded.
func TestLooksAtOnce(t *testing.T) {
	t.Chdir(t.TempDir())
	var wg sync.WaitGroup
	const n = 12 // each waits for the ones before it, and a slow disk takes 70 ms for one
	for i := range n {
		wg.Go(func() {
			if err := RecordLook(string(rune('A'+i))+".pxo", i); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	s, err := readLookState()
	if err != nil || len(s.Looks) != n {
		t.Errorf("%d of %d looks, %v", len(s.Looks), n, err)
	}
}

// TestHistoryBeforeTheFirstAppend: a document whose first change is written but
// not in the log yet gets its history, and one that lost its log a warning.
func TestHistoryBeforeTheFirstAppend(t *testing.T) {
	path := newFile(t)
	if _, err := (Direct{}).Apply(path, []Step{calls(t, "px 1,1 o")}, as("cli")); err != nil {
		t.Fatal(err)
	}
	file := pxofile.LogPath(path)
	log, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	wait := waitForAppend
	t.Cleanup(func() { waitForAppend = wait })
	waits := 0
	waitForAppend = func(int) { waits++ }
	_, chain, err := Direct{}.History(path)
	if err != nil || len(chain.Warnings) != 1 || waits != historyRetries {
		t.Errorf("without a log: warnings %q after %d waits, %v", chain.Warnings, waits, err)
	}
	waitForAppend = func(int) {
		if err := os.WriteFile(file, log, 0o644); err != nil {
			t.Error(err)
		}
	}
	_, chain, err = Direct{}.History(path)
	if err != nil || len(chain.Entries) != 1 || len(chain.Warnings) > 0 {
		t.Errorf("log written during the wait: %d entries, warnings %q, %v", len(chain.Entries), chain.Warnings, err)
	}
}

// TestHistoryDuringWrites: reading between the two writes of a transaction is
// not a damaged log.
func TestHistoryDuringWrites(t *testing.T) {
	path := newFile(t)
	done := make(chan struct{})
	defer func() { <-done }()
	go func() {
		defer close(done)
		for i := range 150 {
			line := "px 1,1 o"
			if i%2 == 1 {
				line = "px 1,1 ."
			}
			if _, err := (Direct{}).Apply(path, []Step{calls(t, line)}, as("cli")); err != nil {
				t.Error(err)
			}
		}
	}()
	for {
		_, chain, err := Direct{}.History(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(chain.Warnings) > 0 {
			t.Fatal(chain.Warnings)
		}
		select {
		case <-done:
			return
		default:
		}
	}
}
