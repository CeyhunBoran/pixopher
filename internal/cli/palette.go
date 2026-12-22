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
			return st.writeExport(cmd, files, warnings, err)
		})
	cmd.Use = strings.TrimPrefix(cmd.Use, "palette ")
	return cmd
}
