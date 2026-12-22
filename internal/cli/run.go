package cli

import (
	"errors"
	"io"
	"io/fs"
	"os"

	"github.com/spf13/cobra"

	"github.com/CeyhunBoran/pixopher/internal/command"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/guide"
	"github.com/CeyhunBoran/pixopher/internal/ops"
)

func newRunCmd(st *state) *cobra.Command {
	return historyCmd(st, command.RunSpec, command.CommonFlags[string(guide.Change)], st.runScript)
}

func (st *state) runScript(cmd *cobra.Command, args, c ops.Args, path string) error {
	read := func() (string, error) { return readScript(cmd, args.String("script")) }
	res, err := command.Run(st.writer(c), st.cfg.ops, path, read, command.ReadFile, args, st.options(c))
	return st.report(cmd, res, err)
}

// readScript reads the script at name, or stdin for "" and "-".
func readScript(cmd *cobra.Command, name string) (string, error) {
	var (
		data []byte
		err  error
	)
	if name == "" || name == "-" {
		data, err = io.ReadAll(cmd.InOrStdin())
	} else {
		data, err = os.ReadFile(name)
		if errors.Is(err, fs.ErrNotExist) {
			return "", errs.New(errs.IO, "script %s does not exist", name).WithArg("script")
		}
	}
	if err != nil {
		return "", (&errs.Error{Code: errs.IO, Message: err.Error()}).WithArg("script")
	}
	return string(data), nil
}
