package engine

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"testing"

	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// TestWatchHint: the hint names the limit that was reached, and there is none
// for an error that no limit causes.
func TestWatchHint(t *testing.T) {
	for _, tt := range []struct {
		goos string
		err  error
		want string // part of the hint; "" for none
	}{
		{"linux", syscall.EMFILE, "max_user_instances"},
		{"linux", fmt.Errorf("add: %w", syscall.ENOSPC), "max_user_watches"},
		{"darwin", syscall.EMFILE, "ulimit -n"},
		{"darwin", syscall.ENOSPC, ""},
		{"linux", syscall.ENOENT, ""},
	} {
		got := watchHint(tt.goos, tt.err)
		if tt.want == "" && got != "" || !strings.Contains(got, tt.want) {
			t.Errorf("%s, %v: %q", tt.goos, tt.err, got)
		}
	}
	e, ok := errors.AsType[*errs.Error](WatchErr("a.pxo", syscall.ENOENT))
	if !ok || e.Code != errs.IO || !strings.HasPrefix(e.Message, "can't watch a.pxo for changes: ") {
		t.Errorf("%#v", e)
	}
}
