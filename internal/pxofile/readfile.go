package pxofile

import (
	"os"
	"time"
)

// readDelays is the wait before each retry of a read that a writer blocked. A
// rename takes far less than their sum, about a third of a second.
var readDelays = []time.Duration{
	time.Millisecond,
	2 * time.Millisecond,
	5 * time.Millisecond,
	10 * time.Millisecond,
	20 * time.Millisecond,
	50 * time.Millisecond,
	100 * time.Millisecond,
	150 * time.Millisecond,
}

// ReadFile is os.ReadFile for a file that another process may be replacing. On
// Windows opening it fails in that moment, so it is tried again.
func ReadFile(path string) ([]byte, error) {
	return retryRead(path, os.ReadFile, readBlocked, time.Sleep)
}

func retryRead(path string, read func(string) ([]byte, error), blocked func(error) bool, sleep func(time.Duration)) ([]byte, error) {
	data, err := read(path)
	for _, d := range readDelays {
		if err == nil || !blocked(err) {
			break
		}
		sleep(d)
		data, err = read(path)
	}
	return data, err
}
