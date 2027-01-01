package cli

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/CeyhunBoran/pixopher/internal/command"
	"github.com/CeyhunBoran/pixopher/internal/guide"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

func newPaletteSaveCmd(st *state) *cobra.Command {
	cmd := historyCmd(st, command.PaletteSaveSpec, command.CommonFlags[string(guide.Read)],
		func(cmd *cobra.Command, args, _ ops.Args, path string) error {
			files, warnings, err := command.PaletteSave(st.cfg.backend, path, args)
			return st.writeExport(cmd, args, files, warnings, err)
		})
	cmd.Use = strings.TrimPrefix(cmd.Use, "palette ")
	return cmd
}

// newPaletteLibraryCmd reads no document, so it takes no -f and works in any
// directory.
func newPaletteLibraryCmd(st *state) *cobra.Command {
	spec, common := command.PaletteLibrarySpec, command.CommonFlags["json"]
	return &cobra.Command{
		Use:                strings.TrimPrefix(guide.Usage(spec.Name, spec), "palette "),
		Short:              spec.Summary,
		Long:               longHelp(spec),
		Example:            examples(spec),
		Args:               cobra.ArbitraryArgs,
		DisableFlagParsing: true,
		ValidArgsFunction:  st.completeArgs(spec.Args, common),
		RunE: func(cmd *cobra.Command, tokens []string) error {
			if wantsHelp(tokens) {
				return cmd.Help()
			}
			pos, flags, _, err := st.split(spec.Args, common, tokens)
			if err != nil {
				return err
			}
			args, err := ops.Build(spec.Args, pos, flags)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			paint := isTerminal(out) && st.cfg.getenv("NO_COLOR") == ""
			if !args.Has("name") {
				lib := command.PaletteLibrary()
				if *st.json {
					return writeJSON(out, lib)
				}
				return printText(cmd, lib.Text(paint))
			}
			p, err := command.LibraryEntry(args.String("name"))
			if err != nil {
				return err
			}
			if *st.json {
				return writeJSON(out, struct {
					OK bool `json:"ok"`
					*command.LibraryPalette
				}{true, p})
			}
			return printText(cmd, p.Text(paint))
		},
	}
}
