package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// StateFile is where `look` records the rev of each document it looked at,
// relative to the working directory.
const StateFile = ".pixopher/state"

// StateLock is the lock of StateFile. Looks at several documents can end at the
// same time, and each one writes the whole file.
const StateLock = StateFile + ".lock"

// lookState is the content of StateFile.
type lookState struct {
	Looks map[string]lookEntry `json:"looks"` // by document path, see lookKey
}

type lookEntry struct {
	Rev int `json:"rev"`
}

// Looking is a document that is being looked at, and what the last look of
// it saw.
type Looking struct {
	Doc      *doc.Doc
	Base     *doc.Doc // the document at the last look; nil when unknown
	Since    int      // the rev of the last look, when Base is set
	Warnings []string // why Base is nil
}

// Look loads the document at path and rebuilds the state it had at its last
// recorded look. Only a document that can't be loaded is an error: with no
// record, or no way back to it, Base is nil and a warning says why, because
// looking must work without a history.
func Look(b Backend, path string) (Looking, error) {
	d, chain, histErr := b.History(path)
	if histErr != nil {
		var err error
		if d, err = b.Load(path); err != nil {
			return Looking{}, err
		}
	}
	l := Looking{Doc: d}
	none := func(format string, a ...any) (Looking, error) {
		l.Warnings = append(l.Warnings, fmt.Sprintf(format, a...)+": no changes are highlighted")
		return l, nil
	}
	state, err := readLookState()
	if err != nil {
		return none("can't read %s (%v)", StateFile, err)
	}
	last, ok := state.Looks[lookKey(path)]
	switch {
	case !ok:
		return none("there is no earlier look of this document")
	case last.Rev == d.Rev:
		l.Base, l.Since = d, d.Rev
		return l, nil
	case last.Rev > d.Rev || last.Rev < 0:
		return none("the last look was at rev %d but the document is at rev %d", last.Rev, d.Rev)
	case histErr != nil:
		return none("can't read the history log (%v)", histErr)
	}
	base, err := history.At(d, chain, last.Rev)
	if err != nil {
		return none("can't rebuild rev %d, the last look (%v)", last.Rev, err)
	}
	l.Base, l.Since = base, last.Rev
	return l, nil
}

// RecordLook remembers that the document at path was looked at, at rev. A
// state file that can't be parsed is replaced.
func RecordLook(path string, rev int) error {
	file := filepath.FromSlash(StateFile)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return ioErr(err)
	}
	l, err := acquire(filepath.FromSlash(StateLock), DefaultLockTimeout)
	if err != nil {
		return err
	}
	defer func() { _ = l.release() }()
	state, err := readLookState()
	if err != nil {
		state = lookState{}
	}
	if state.Looks == nil {
		state.Looks = map[string]lookEntry{}
	}
	state.Looks[lookKey(path)] = lookEntry{rev}
	data, err := json.Marshal(state) // map keys come out sorted
	if err != nil {
		return ioErr(err)
	}
	return writeAtomic(file, append(data, '\n'))
}

// readLookState reads StateFile; a missing one is empty.
func readLookState() (lookState, error) {
	var s lookState
	data, err := pxofile.ReadFile(filepath.FromSlash(StateFile))
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return lookState{}, err
	}
	return s, nil
}

// lookKey names a document in the state file: its path from the working
// directory with forward slashes, so every spelling of one file is the same
// document.
func lookKey(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		if wd, err := os.Getwd(); err == nil {
			if rel, err := filepath.Rel(wd, abs); err == nil {
				return filepath.ToSlash(rel)
			}
		}
		return filepath.ToSlash(abs)
	}
	return filepath.ToSlash(filepath.Clean(path))
}
