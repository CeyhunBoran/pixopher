package pxofile

import (
	"errors"
	"testing"
	"time"
)

// TestRetryRead: a blocked read is tried again for a while, any other error is
// final.
func TestRetryRead(t *testing.T) {
	blocked, other := errors.New("blocked"), errors.New("other")
	for _, tt := range []struct {
		name  string
		fails int
		err   error
		calls int
		want  error
	}{
		{"free", 0, nil, 1, nil},
		{"blocked for a moment", 3, blocked, 4, nil},
		{"blocked for good", 100, blocked, len(readDelays) + 1, blocked},
		{"another error", 1, other, 1, other},
	} {
		calls := 0
		data, err := retryRead("f", func(string) ([]byte, error) {
			if calls++; calls <= tt.fails {
				return nil, tt.err
			}
			return []byte("x"), nil
		}, func(err error) bool { return errors.Is(err, blocked) }, func(time.Duration) {})
		if calls != tt.calls || !errors.Is(err, tt.want) || tt.want == nil && string(data) != "x" {
			t.Errorf("%s: %d calls, %q, %v", tt.name, calls, data, err)
		}
	}
}
