package engine

import (
	"errors"
	"testing"
	"time"
)

var (
	errBlocked = errors.New("blocked")
	errOther   = errors.New("other")
)

// fakeRename fails with the given errors in turn, then succeeds.
type fakeRename struct {
	fails  []error
	calls  int
	sleeps []time.Duration
}

func (f *fakeRename) rename(string, string) error {
	f.calls++
	if f.calls <= len(f.fails) {
		return f.fails[f.calls-1]
	}
	return nil
}

func (f *fakeRename) sleep(d time.Duration) { f.sleeps = append(f.sleeps, d) }

func (f *fakeRename) run() error {
	return retryRename("a", "b", f.rename, func(err error) bool { return errors.Is(err, errBlocked) },
		f.sleep, renameDelays)
}

func TestRetryRename(t *testing.T) {
	t.Run("succeeds at once", func(t *testing.T) {
		f := &fakeRename{}
		if err := f.run(); err != nil || f.calls != 1 || len(f.sleeps) != 0 {
			t.Fatalf("err %v, calls %d, sleeps %v", err, f.calls, f.sleeps)
		}
	})
	t.Run("retries a blocked rename until it passes", func(t *testing.T) {
		f := &fakeRename{fails: []error{errBlocked, errBlocked}}
		if err := f.run(); err != nil {
			t.Fatal(err)
		}
		if f.calls != 3 || len(f.sleeps) != 2 || f.sleeps[0] != renameDelays[0] || f.sleeps[1] != renameDelays[1] {
			t.Fatalf("calls %d, sleeps %v", f.calls, f.sleeps)
		}
	})
	t.Run("gives up with the last error", func(t *testing.T) {
		fails := make([]error, len(renameDelays)+1)
		for i := range fails {
			fails[i] = errBlocked
		}
		f := &fakeRename{fails: fails}
		if err := f.run(); !errors.Is(err, errBlocked) {
			t.Fatalf("err %v, want blocked", err)
		}
		if f.calls != len(renameDelays)+1 || len(f.sleeps) != len(renameDelays) {
			t.Fatalf("calls %d, sleeps %d", f.calls, len(f.sleeps))
		}
	})
	t.Run("other errors fail at once", func(t *testing.T) {
		f := &fakeRename{fails: []error{errOther}}
		if err := f.run(); !errors.Is(err, errOther) || f.calls != 1 || len(f.sleeps) != 0 {
			t.Fatalf("err %v, calls %d, sleeps %v", err, f.calls, f.sleeps)
		}
	})
	t.Run("a later other error stops the retries", func(t *testing.T) {
		f := &fakeRename{fails: []error{errBlocked, errOther, errBlocked}}
		if err := f.run(); !errors.Is(err, errOther) || f.calls != 2 || len(f.sleeps) != 1 {
			t.Fatalf("err %v, calls %d, sleeps %v", err, f.calls, f.sleeps)
		}
	})
}

// TestRenameBudget keeps the retries near one second, well under the lock
// timeout that other writers wait on (D75, D102).
func TestRenameBudget(t *testing.T) {
	var sum time.Duration
	for _, d := range renameDelays {
		sum += d
	}
	if sum < 900*time.Millisecond || sum > 1200*time.Millisecond {
		t.Fatalf("retry budget %v, want about 1s", sum)
	}
	if sum >= DefaultLockTimeout {
		t.Fatalf("retry budget %v is not under the lock timeout %v", sum, DefaultLockTimeout)
	}
}
