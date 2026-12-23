package engine

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// Compare loads the document at path and the state of it that since names,
// for a Comparer op such as diff: a rev or a checkpoint, rebuilt from the
// history log; a file, which is loaded; or, when since is empty, the state
// before the latest transaction of the log that changes more than view
// settings. A checkpoint wins over a file, except that a name ending in .pxo is
// the file when there is one. file, unless nil, checks and returns the path of
// the file to load; a checkpoint's name never gets there.
func Compare(b Backend, path, since string, file func(string) (string, error)) (*doc.Doc, ops.Base, error) {
	d, chain, err := b.History(path)
	if err != nil {
		return nil, ops.Base{}, err
	}
	var rev int
	mark, isMark := chain.Checkpoint(since)
	switch {
	case since == "":
		if rev, err = beforeLatest(d, chain); err != nil {
			return nil, ops.Base{}, err
		}
	case isRev(since):
		if rev, err = strconv.Atoi(since); err != nil {
			return nil, ops.Base{}, errs.New(errs.OutOfBounds, "rev %s is out of range", since).
				WithHint("the document is at rev %d", d.Rev).WithArg("since")
		}
	case isMark && !strings.HasSuffix(since, Ext):
		rev = mark
	default:
		other, label, err := loadBase(b, since, file)
		if err == nil {
			return d, ops.Base{Doc: other, Label: label}, nil
		}
		if errs.CodeOf(err) != errs.NoFile {
			return nil, ops.Base{}, err
		}
		if !isMark {
			hint := "pass a rev number, a checkpoint's name, or a .pxo file that exists"
			if names := chain.CheckpointNames(); len(names) > 0 {
				hint += "; the checkpoints are " + strings.Join(names, ", ")
			}
			return nil, ops.Base{}, errs.New(errs.NoFile, "%s is no checkpoint, and no file with that name exists", since).
				WithHint("%s", hint).WithArg("since")
		}
		rev = mark
	}
	base, err := history.At(d, chain, rev)
	if err != nil {
		return nil, ops.Base{}, err
	}
	return d, ops.Base{Doc: base, Label: fmt.Sprintf("rev %d", rev)}, nil
}

// loadBase loads the document that since names as a file, and returns its path.
func loadBase(b Backend, since string, file func(string) (string, error)) (*doc.Doc, string, error) {
	if file != nil {
		var err error
		if since, err = file(since); err != nil {
			return nil, "", err
		}
	}
	d, err := b.Load(since)
	return d, since, err
}

// isRev reports whether s is only digits: a rev, where anything else is a file.
func isRev(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}

// beforeLatest returns the rev the document had before its latest
// transaction: the rev below the first of the last run of entries that
// share a tx id. A document at rev 0 is its own base.
func beforeLatest(d *doc.Doc, c history.Chain) (int, error) {
	if d.Rev == 0 {
		return 0, nil
	}
	n := len(c.Entries)
	if n == 0 || c.Entries[n-1].Rev != d.Rev {
		return 0, errs.New(errs.NoHistory, "the document is at rev %d but there is no history log for it", d.Rev).
			WithHint("pass a file to compare with, or a rev the log reaches").WithArg("since")
	}
	// The latest transaction that changes more than view settings
	// and is not a checkpoint, which changes nothing; when there is
	// none, the latest one.
	end := n - 1
	for end >= 0 && (c.ViewOnly(c.Entries[end].Rev) || c.Entries[end].Kind == pxofile.KindCheckpoint) {
		end--
	}
	if end < 0 {
		end = n - 1
	}
	i := end
	for i > 0 && c.Entries[i-1].Tx == c.Entries[end].Tx {
		i--
	}
	return c.Entries[i].Rev - 1, nil
}
