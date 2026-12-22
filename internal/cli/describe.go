package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/guide"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

// schema, guide, docs and help describe pixopher itself. They read no
// document, so they are not registry ops and work in any directory.

// guideFile is what `guide --install` writes.
const guideFile = "pixopher.md"

// catalog is every command that a spec describes: the registry's ops and
// the commands outside it whose arguments parse like an op's.
func (st *state) catalog() *guide.Catalog {
	var entries []guide.Entry
	for _, op := range st.cfg.ops.All() {
		s := op.Spec()
		k := guide.KindOf(s)
		entries = append(entries, guide.Entry{Spec: s, Kind: k, Common: string(k)})
	}
	for _, s := range []ops.Spec{undoSpec, redoSpec, checkpointSpec, restoreSpec, runSpec} {
		entries = append(entries, guide.Entry{Spec: s, Kind: guide.Command, Common: string(guide.Change)})
	}
	exp := exportSpec
	exp.Args = append(append([]ops.ArgSpec{}, exp.Args...), outFlag)
	entries = append(entries,
		guide.Entry{Spec: logSpec, Kind: guide.Command, Common: string(guide.Read)},
		guide.Entry{Spec: lookSpec, Kind: guide.Command, Common: string(guide.Read)},
		guide.Entry{Spec: exp, Kind: guide.Command, Common: string(guide.Read), Usage: exportUsage},
		guide.Entry{Spec: replaySpec, Kind: guide.Command, Common: viewFlags})
	return guide.New(entries, commonFlags)
}

func newSchemaCmd(st *state) *cobra.Command {
	return &cobra.Command{
		Use:   "schema [command...]",
		Short: "Print what commands take, as JSON",
		Long: "Print what commands take, as JSON: every argument with its type and default, and the syntax of each type.\n" +
			"Name commands to get only those; the first word of a group (layer) gives all of it.\n" +
			"The output is JSON either way: one line with --json, indented without.",
		Example: "  pxo schema --json\n  pxo schema rect layer add\n  pxo schema palette",
		Args:    cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c := st.catalog()
			entries, err := c.Find(args)
			if err != nil {
				return err
			}
			if st.jsonOn(cmd, nil) {
				return writeJSON(cmd.OutOrStdout(), c.Schema(entries))
			}
			enc := json.NewEncoder(cmd.OutOrStdout())
			enc.SetEscapeHTML(false)
			enc.SetIndent("", "  ")
			if err := enc.Encode(c.Schema(entries)); err != nil {
				return &errs.Error{Code: errs.IO, Message: err.Error()}
			}
			return nil
		},
	}
}

func newGuideCmd(st *state) *cobra.Command {
	var install string
	cmd := &cobra.Command{
		Use:   "guide [topic]",
		Short: "Print the manual for agents, or one of its topics: " + strings.Join(guide.Topics(), ", "),
		Long: "Print a short manual written for agents: how to draw, the syntax, every command and pixel art rules.\n" +
			"Topics go deeper: " + strings.Join(guide.Topics(), ", ") + ".",
		Example: "  pxo guide\n  pxo guide shading\n  pxo guide --install .",
		Args:    cobra.MaximumNArgs(1),
	}
	cmd.Flags().StringVar(&install, "install", "", "write the manual to "+guideFile+" in this directory, for an agent's instruction file to point at")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) > 0 {
			text, ok := guide.Topic(args[0])
			switch {
			case !ok:
				return errs.New(errs.Usage, "unknown topic %q", args[0]).
					WithHint("topics are %s", strings.Join(guide.Topics(), ", ")).WithArg("topic")
			case cmd.Flags().Changed("install"):
				return errs.New(errs.Usage, "--install writes the whole guide, so it takes no topic").WithArg("install")
			}
			return st.printGuide(cmd, args[0], text)
		}
		text := st.catalog().Guide()
		if !cmd.Flags().Changed("install") {
			return st.printGuide(cmd, "", text)
		}
		if install == "" {
			return errs.New(errs.Usage, "--install needs a directory").WithHint("use --install . for this one").WithArg("install")
		}
		if err := writeGenerated(install, []guide.File{{Name: guideFile, Text: text + "\n" + guide.Marker + "\n"}}); err != nil {
			return err
		}
		path := filepath.Join(install, guideFile)
		if st.jsonOn(cmd, nil) {
			return writeJSON(cmd.OutOrStdout(), struct {
				OK   bool   `json:"ok"`
				Path string `json:"path"`
			}{true, path})
		}
		return printText(cmd, "wrote "+path+"\n")
	}
	return cmd
}

func (st *state) printGuide(cmd *cobra.Command, topic, text string) error {
	if st.jsonOn(cmd, nil) {
		return writeJSON(cmd.OutOrStdout(), struct {
			OK     bool     `json:"ok"`
			Topic  string   `json:"topic,omitempty"`
			Text   string   `json:"text"`
			Topics []string `json:"topics"`
		}{true, topic, text, guide.Topics()})
	}
	return printText(cmd, text)
}

func newDocsCmd(st *state) *cobra.Command {
	var markdown string
	cmd := &cobra.Command{
		Use:   "docs --markdown <dir>",
		Short: "Write the command reference as files: a page per command, an index and llms.txt",
		Long: "Write the command reference to a directory: a Markdown page per command, the guide, an index (README.md) and llms.txt.\n" +
			"Files it wrote before are replaced. It never replaces a file it did not write, and deletes nothing.",
		Example: "  pxo docs --markdown reference",
		Args:    positionals(),
	}
	cmd.Flags().StringVar(&markdown, "markdown", "", "directory to write Markdown files to; made when missing")
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		if markdown == "" {
			return errs.New(errs.Usage, "docs needs --markdown <dir>").WithArg("markdown")
		}
		if err := os.MkdirAll(markdown, 0o755); err != nil {
			return &errs.Error{Code: errs.IO, Message: err.Error()}
		}
		files := st.catalog().Reference()
		if err := writeGenerated(markdown, files); err != nil {
			return err
		}
		if st.jsonOn(cmd, nil) {
			names := make([]string, len(files))
			for i, f := range files {
				names[i] = f.Name
			}
			return writeJSON(cmd.OutOrStdout(), struct {
				OK    bool     `json:"ok"`
				Dir   string   `json:"dir"`
				Files []string `json:"files"`
			}{true, markdown, names})
		}
		return printText(cmd, fmt.Sprintf("wrote %d files to %s\n", len(files), markdown))
	}
	return cmd
}

// writeGenerated writes files into dir. It first checks that each one is
// new or was generated before, so a file someone wrote is never replaced
// and a refusal writes nothing.
func writeGenerated(dir string, files []guide.File) error {
	for _, f := range files {
		path := filepath.Join(dir, f.Name)
		old, err := os.ReadFile(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return &errs.Error{Code: errs.IO, Message: err.Error()}
		case !strings.Contains(string(old), guide.Marker):
			return errs.New(errs.FileExists, "%s exists and pixopher did not write it", path).
				WithHint("move it away, or choose another directory")
		}
	}
	for _, f := range files {
		if err := engine.WriteFile(filepath.Join(dir, f.Name), []byte(f.Text)); err != nil {
			return err
		}
	}
	return nil
}

// newHelpCmd is `help [command]`: the full reference page of a command that
// a spec describes, and what --help prints for the others. A group (`help layer`) lists its commands.
func newHelpCmd(st *state) *cobra.Command {
	return &cobra.Command{
		Use:   "help [command]",
		Short: "Print the full reference of a command: arguments, value syntax, output and examples",
		RunE: func(cmd *cobra.Command, args []string) error {
			root := cmd.Root()
			words := strings.Fields(strings.Join(args, " "))
			if len(words) == 0 {
				return root.Help()
			}
			c := st.catalog()
			if e, ok := c.Lookup(strings.Join(words, " ")); ok {
				return printText(cmd, c.Page(e))
			}
			if page := c.GroupPage(strings.Join(words, " ")); page != "" {
				return printText(cmd, page)
			}
			if sub, rest, err := root.Find(words); err == nil && sub != root && len(rest) == 0 {
				sub.InitDefaultHelpFlag()
				return sub.Help()
			}
			return c.Unknown(strings.Join(words, " "))
		},
	}
}

func printText(cmd *cobra.Command, text string) error {
	if _, err := io.WriteString(cmd.OutOrStdout(), text); err != nil {
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	return nil
}
