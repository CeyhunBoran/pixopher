// Package command holds what the commands outside the op registry are made
// of: their specs, and the work of run, undo, log, look and export up to the
// point of printing. The CLI and the MCP server both run it, so they can't
// disagree.
package command

import (
	"time"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/guide"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// Flags every generated command takes besides its op's own
// (docs/cli.md#common-flags-all-mutating-commands). --json is also a
// persistent root flag, so help lists it under the global flags.
var (
	FileFlag = ops.ArgSpec{
		Name: "file", Short: "f", Kind: ops.KindString, Flag: true,
		Help: "document to act on (default: $PIXOPHER_FILE, the file set by use, or the only *.pxo here)",
	}
	JSONFlag    = ops.ArgSpec{Name: "json", Kind: ops.KindBool, Flag: true, Help: "machine-readable output, one line of JSON"}
	mutateFlags = []ops.ArgSpec{
		{Name: "message", Short: "m", Kind: ops.KindString, Flag: true, Help: "caption for this transaction"},
		{Name: "as", Kind: ops.KindString, Flag: true, Help: "author label (default $PIXOPHER_AUTHOR or cli)"},
		{Name: "expect-rev", Kind: ops.KindInt, Flag: true, Help: "fail with rev_conflict unless the document is at this rev"},
		dryRunFlag,
		noServerFlag,
	}
	noServerFlag = ops.ArgSpec{Name: "no-server", Kind: ops.KindBool, Flag: true, Help: "don't forward to a running serve daemon"}
	dryRunFlag   = ops.ArgSpec{Name: "dry-run", Kind: ops.KindBool, Flag: true, Help: "report the change without writing anything"}
	// Creating ops take no -f: the file is their own positional.
	// They write no history entry, so -m, --as and --expect-rev don't apply.
	createFlags = []ops.ArgSpec{dryRunFlag, noServerFlag, forceFlag}
	forceFlag   = ops.ArgSpec{Name: "force", Kind: ops.KindBool, Flag: true, Help: "replace an existing document and remove its history"}
)

// Names of the sets in CommonFlags that are not an op's guide.Kind.
const (
	viewFlags = "view"
	jsonFlags = "json" // for a command that reads no document
	makeFlags = "make" // for one that makes another document from one
)

// CommonFlags are the sets of flags that commands take besides their own,
// by guide.Kind for ops.
var CommonFlags = map[string][]ops.ArgSpec{
	string(guide.Change): append([]ops.ArgSpec{FileFlag, JSONFlag}, mutateFlags...),
	// Observation ops only read: no -m, --as, --expect-rev or --dry-run.
	string(guide.Read):   {FileFlag, JSONFlag},
	string(guide.Create): append([]ops.ArgSpec{JSONFlag}, createFlags...),
	viewFlags:            {FileFlag},
	jsonFlags:            {JSONFlag},
	makeFlags:            AutotileFlags,
}

// Options turns the parsed common flags of a mutating command into engine
// options. author is who changes are by when --as is not given.
func Options(c ops.Args, author string, now func() time.Time) engine.Options {
	opt := engine.Options{Author: c.String("as"), DryRun: c.Bool("dry-run"), Message: c.String("message"), Now: now}
	if opt.Author == "" {
		opt.Author = author
	}
	if c.Has("expect-rev") {
		n := c.Int("expect-rev")
		opt.ExpectRev = &n
	}
	return opt
}

// Catalog is every command that a spec describes: the registry's ops and
// the commands outside it whose arguments parse like an op's.
func Catalog(reg *ops.Registry) *guide.Catalog {
	var entries []guide.Entry
	for _, op := range reg.All() {
		s := op.Spec()
		k := guide.KindOf(s)
		entries = append(entries, guide.Entry{Spec: s, Kind: k, Common: string(k)})
	}
	for _, s := range []ops.Spec{UndoSpec, RedoSpec, CheckpointSpec, RestoreSpec, RunSpec} {
		entries = append(entries, guide.Entry{Spec: s, Kind: guide.Command, Common: string(guide.Change)})
	}
	exp := ExportSpec
	exp.Args = append(append([]ops.ArgSpec{}, exp.Args...), OutFlag)
	entries = append(entries,
		guide.Entry{Spec: LogSpec, Kind: guide.Command, Common: string(guide.Read)},
		guide.Entry{Spec: PaletteLibrarySpec, Kind: guide.Command, Common: jsonFlags},
		guide.Entry{Spec: PaletteSaveSpec, Kind: guide.Command, Common: string(guide.Read)},
		guide.Entry{Spec: LookSpec, Kind: guide.Command, Common: string(guide.Read)},
		guide.Entry{Spec: exp, Kind: guide.Command, Common: string(guide.Read), Usage: ExportUsage},
		guide.Entry{Spec: AutotileSpec, Kind: guide.Command, Common: makeFlags, Usage: AutotileUsage},
		guide.Entry{Spec: ReplaySpec, Kind: guide.Command, Common: viewFlags})
	return guide.New(entries, CommonFlags)
}
