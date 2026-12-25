//go:build !windows

package pxofile

// readBlocked is always false outside Windows, where a file can be opened while
// another one takes its place.
func readBlocked(error) bool { return false }
