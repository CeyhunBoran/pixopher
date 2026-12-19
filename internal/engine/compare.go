package engine

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// Compare loads the document at path and the state of it that since names,
// for a Comparer op such as diff (D115): a rev, rebuilt from the history
// log; a file, which is loaded; or, when since is empty, the state before
// the latest transaction of the log that changes more than view settings (D150).
func Compare(b Backend, path, since string) (*doc.Doc, ops.Base, error) {
	d, chain, err := b.History(path)
	if err != nil {
		return nil, ops.Base{}, err
	}
	if since != "" && !isRev(since) {
		other, err := b.Load(since)
		if e, ok := errors.AsType[*errs.Error](err); ok && e.Code == errs.NoFile {
			err = errs.New(errs.NoFile, "%s does not exist", since).
				WithHint("pass a rev number, or a .pxo file that exists").WithArg("since")
		}
		if err != nil {
			return nil, ops.Base{}, err
		}
		return d, ops.Base{Doc: other, Label: since}, nil
	}
	var rev int
	if since == "" {
		if rev, err = beforeLatest(d, chain); err != nil {
			return nil, ops.Base{}, err
		}
	} else if rev, err = strconv.Atoi(since); err != nil {
		return nil, ops.Base{}, errs.New(errs.OutOfBounds, "rev %s is out of range", since).
			WithHint("the document is at rev %d", d.Rev).WithArg("since")
	}
	base, err := history.At(d, chain, rev)
	if err != nil {
		return nil, ops.Base{}, err
	}
	return d, ops.Base{Doc: base, Label: fmt.Sprintf("rev %d", rev)}, nil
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
	// The latest transaction that changes more than view settings (D150)
	// and is not a checkpoint, which changes nothing (D154); when there is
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
