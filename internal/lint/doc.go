// Package lint checks a document for common pixel art mistakes (docs/lint.md).
// A rule is a small pure function from the document and the pixels being
// looked at to findings; the runner sorts them so the output is stable.
// lint depends on doc only (docs/architecture.md): the caller computes the
// pixels, which may be a composite, and passes them in.
package lint
