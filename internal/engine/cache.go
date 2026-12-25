package engine

import (
	"bytes"
	"os"
	"sync"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// Cache holds documents parsed ahead of the transaction that needs them.
// A parsed document is handed out once, because a transaction
// changes it in place, and only while the file still has the bytes it was
// parsed from, so an edit from outside is never lost. The zero value is
// ready to use, and a nil *Cache holds nothing.
type Cache struct {
	mu   sync.Mutex
	docs map[string]parsed
}

type parsed struct {
	data []byte
	doc  *doc.Doc
}

// Warm reads and parses the document at path for the next Load of it. A
// document that can't be read or parsed is not kept: that Load reports why.
func (c *Cache) Warm(path string) {
	path = pxofile.RealPath(path) // the name a transaction loads it by
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	d, err := pxofile.Parse(data)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		delete(c.docs, path)
		return
	}
	if c.docs == nil {
		c.docs = map[string]parsed{}
	}
	c.docs[path] = parsed{data, d}
}

// take removes and returns the document parsed from data, the current bytes
// of the file at path, or nil when there is none.
func (c *Cache) take(path string, data []byte) *doc.Doc {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	p, ok := c.docs[path]
	delete(c.docs, path)
	if !ok || !bytes.Equal(p.data, data) {
		return nil
	}
	return p.doc
}
