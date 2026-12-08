//go:build windows

package engine

import (
	"errors"

	"golang.org/x/sys/windows"
)

// renameBlocked reports whether a rename failed because another process
// (an antivirus scanner, the search indexer, an image viewer) has the file
// open. Such errors pass once that process lets go.
func renameBlocked(err error) bool {
	return errors.Is(err, windows.ERROR_ACCESS_DENIED) ||
		errors.Is(err, windows.ERROR_SHARING_VIOLATION)
}
