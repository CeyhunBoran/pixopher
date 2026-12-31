package cli

import (
	"debug/buildinfo"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// Defaults for builds that were not given ldflags.
const (
	DefaultVersion = "dev"
	DefaultCommit  = "none"
	DefaultDate    = "unknown"
)

// BuildInfo describes the binary. Release builds set it via ldflags in main.
type BuildInfo struct {
	Version string
	Commit  string
	Date    string
}

// Resolve fills fields left at their defaults from the Go build information,
// so that `go install ...@version` and plain `go build` still report a
// version, commit and date.
func (b BuildInfo) Resolve(read func() (*debug.BuildInfo, bool)) BuildInfo {
	if b.Version == "" {
		b.Version = DefaultVersion
	}
	if b.Commit == "" {
		b.Commit = DefaultCommit
	}
	if b.Date == "" {
		b.Date = DefaultDate
	}
	bi, ok := read()
	if !ok {
		return b
	}
	if b.Version == DefaultVersion && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		b.Version = bi.Main.Version
	}
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			if b.Commit == DefaultCommit {
				b.Commit = s.Value
			}
		case "vcs.time":
			if b.Date == DefaultDate {
				b.Date = s.Value
			}
		}
	}
	return b
}

func (b BuildInfo) String() string {
	var known []string
	if b.Commit != DefaultCommit && b.Commit != "" {
		known = append(known, "commit "+b.Commit)
	}
	if b.Date != DefaultDate && b.Date != "" {
		known = append(known, "built "+b.Date)
	}
	if len(known) == 0 {
		return "pixopher " + b.Version
	}
	return fmt.Sprintf("pixopher %s (%s)", b.Version, strings.Join(known, ", "))
}

// module is the path of the main module in a pixopher binary.
const module = "github.com/CeyhunBoran/pixopher"

// otherInstall warns when the program is installed under its other name too
// (pxo and pixopher are separate installs with go install) and that one is
// another version. exe is the name this program was run as. It compares what
// Go recorded in both files, and never runs the other one. "" means there is
// nothing to say, also when a version is unknown.
func otherInstall(exe string, self func() (*debug.BuildInfo, bool), look func(string) (string, error), read func(string) (*debug.BuildInfo, error)) string {
	name := strings.TrimSuffix(strings.ToLower(filepath.Base(exe)), ".exe")
	other, ok := map[string]string{"pxo": "pixopher", "pixopher": "pxo"}[name]
	if !ok {
		return ""
	}
	mine, ok := self()
	if !ok || !versioned(mine) {
		return ""
	}
	path, err := look(other)
	if err != nil {
		return ""
	}
	theirs, err := read(path)
	if err != nil || theirs.Main.Path != module || !versioned(theirs) || theirs.Main.Version == mine.Main.Version {
		return ""
	}
	return fmt.Sprintf("%s (%s) is %s, but this %s is %s; update both together", other, path, theirs.Main.Version, name, mine.Main.Version)
}

func versioned(bi *debug.BuildInfo) bool {
	return bi.Main.Version != "" && bi.Main.Version != "(devel)"
}

// findOtherInstall is otherInstall for this process.
func findOtherInstall() string {
	return otherInstall(os.Args[0], debug.ReadBuildInfo, exec.LookPath, buildinfo.ReadFile)
}

func newVersionCmd(info BuildInfo, st *state) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version, commit and build date",
		Args:  positionals(),
		RunE: func(cmd *cobra.Command, _ []string) error {
			warnings := []string{}
			if st.cfg.otherInstall != nil {
				if w := st.cfg.otherInstall(); w != "" {
					warnings = append(warnings, w)
				}
			}
			if st.jsonOn(cmd, nil) {
				return writeJSON(cmd.OutOrStdout(), struct {
					OK      bool   `json:"ok"`
					Version string `json:"version"`
					Commit  string `json:"commit"`
					Date    string `json:"date"`
					// Warnings as in the output of other commands.
					Warnings []string `json:"warnings"`
				}{true, info.Version, info.Commit, info.Date, warnings})
			}
			for _, w := range warnings {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", w)
			}
			if _, err := fmt.Fprintln(cmd.OutOrStdout(), info.String()); err != nil {
				return &errs.Error{Code: errs.IO, Message: err.Error()}
			}
			return nil
		},
	}
}
