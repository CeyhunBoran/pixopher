package pixopher_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// decisionID matches a decision log ID: a D followed by digits.
var decisionID = regexp.MustCompile(`\bD[0-9]{1,3}\b`)

// TestNoDecisionIDs checks that decision IDs appear only in the decision
// log. Code and specs state the current rule; an ID would go stale once a
// later decision overtakes the one it names.
func TestNoDecisionIDs(t *testing.T) {
	texts := map[string]bool{".go": true, ".md": true, ".yaml": true, ".yml": true, ".toml": true, ".html": true, ".js": true, ".css": true, ".sh": true}
	// The project's own files: local, untracked files at the root are not
	// scanned.
	roots := []string{"cmd", "internal", "docs", "palettes", "packaging", ".github", "README.md", "AGENTS.md", "CONTRIBUTING.md", "SECURITY.md", ".goreleaser.yaml", "hygiene_test.go"}
	visit := func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if name == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !texts[filepath.Ext(name)] || path == filepath.Join("docs", "decisions.md") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(data), "\n") {
			if id := decisionID.FindString(line); id != "" {
				t.Errorf("%s:%d: decision ID %s outside docs/decisions.md; state the rule instead", path, i+1, id)
			}
		}
		return nil
	}
	for _, root := range roots {
		if err := filepath.WalkDir(root, visit); err != nil {
			t.Fatal(err)
		}
	}
}
