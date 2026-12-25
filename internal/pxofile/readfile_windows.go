//go:build windows

package pxofile

import (
	"errors"

	"golang.org/x/sys/windows"
)

// readBlocked reports whether a read failed because the file is being replaced
// or deleted right now.
func readBlocked(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_ACCESS_DENIED)
}
