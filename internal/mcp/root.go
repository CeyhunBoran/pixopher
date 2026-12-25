package mcp

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
)

// root is the directory that every file a tool names must be in: an
// absolute path without symbolic links. It is also the working directory, so
// the paths it hands out are relative to it.
//
// It guards against a client that names a path outside, directly or through
// a link that is already there. It can't stop another process that swaps a
// directory for a link between the check and the write.
type root string

// openRoot returns the root for the directory dir.
func openRoot(dir string) (root, error) {
	abs, err := filepath.Abs(dir)
	if err == nil {
		abs, err = filepath.EvalSymlinks(abs)
	}
	if err != nil {
		return "", errs.New(errs.IO, "can't open the root %s: %s", dir, reason(err)).WithArg("root")
	}
	if fi, err := os.Stat(abs); err != nil || !fi.IsDir() {
		return "", errs.New(errs.IO, "the root %s is not a directory", dir).WithArg("root")
	}
	return root(abs), nil
}

// file checks that path is inside the root and returns it relative to the
// root. arg names the argument it came from.
func (r root) file(path, arg string) (string, error) {
	outside := func(why string) error {
		return errs.New(errs.OutsideRoot, "%s %s", path, why).
			WithHint("use a path inside the root, relative to it, such as art/hero.pxo").WithArg(arg)
	}
	if path == "" {
		return "", errs.New(errs.Usage, "%s is empty", arg).WithArg(arg)
	}
	// Join and Clean settle `..` before anything is opened, so that a link
	// followed by `..` can't mean something else to the file system.
	abs := filepath.Clean(path)
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(string(r), path)
	}
	target, err := resolve(abs)
	if errors.Is(err, errLink) {
		return "", outside("goes through a link that leads nowhere")
	}
	if err != nil {
		return "", errs.New(errs.IO, "can't open %s: %s", path, reason(err)).WithArg(arg)
	}
	inside, ok := r.relative(target)
	if !ok {
		return "", outside("is outside the server's root")
	}
	// The path as given, when it can be said without leaving the root; an
	// absolute one may reach the root through a link.
	if rel, ok := r.relative(abs); ok {
		return rel, nil
	}
	return inside, nil
}

// document is file for a document: the lock and the history log next to it
// are written too, so they must not be links that lead out either. For a link
// they are next to the file it leads to.
func (r root) document(path, arg string) (string, error) {
	rel, err := r.file(path, arg)
	if err != nil {
		return "", err
	}
	file := pxofile.RealPath(filepath.Join(string(r), filepath.FromSlash(rel)))
	if in, ok := r.relative(file); ok {
		file = in // errors name it as the answers do
	}
	for _, side := range []string{pxofile.LogPath(file), engine.LockPath(file)} {
		if _, err := r.file(side, arg); err != nil {
			return "", err
		}
	}
	return rel, nil
}

// relative returns abs relative to the root, and whether it is inside it. The
// path has forward slashes on every OS, because the answers show it.
func (r root) relative(abs string) (string, bool) {
	rel, err := filepath.Rel(string(r), abs)
	if err != nil || !filepath.IsLocal(rel) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

// errLink says that a path goes through a link whose target can't be found,
// so there is no telling where a write would land.
var errLink = errors.New("dangling link")

// resolve follows the links of the absolute path abs. What doesn't exist
// yet, such as a file about to be written, has none.
func resolve(abs string) (string, error) {
	rest := ""
	for cur := abs; ; {
		_, err := os.Lstat(cur)
		if err == nil {
			target, err := filepath.EvalSymlinks(cur)
			if err != nil {
				return "", errLink
			}
			return filepath.Join(target, rest), nil
		}
		// A file in the middle of a path is not a directory: writing there
		// fails later, with a better message.
		if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR) {
			return "", err
		}
		up := filepath.Dir(cur)
		if up == cur {
			return abs, nil
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = up
	}
}

// reason is the cause of a file system error without its path.
func reason(err error) string {
	if errors.Is(err, fs.ErrNotExist) {
		return "it does not exist"
	}
	if pe, ok := errors.AsType[*fs.PathError](err); ok {
		return pe.Err.Error()
	}
	return err.Error()
}
