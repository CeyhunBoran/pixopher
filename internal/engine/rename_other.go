//go:build !windows

package engine

// renameBlocked is always false outside Windows, where an open file never
// blocks a rename over it.
func renameBlocked(error) bool { return false }
