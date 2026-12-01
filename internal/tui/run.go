package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// Run shows m on the terminal until the user quits. It takes over the
// screen and gives it back on the way out.
//
// Halfblock is the truecolor mode, so bubbletea is told to keep 24-bit
// colors: left to itself it reads COLORTERM and NO_COLOR and would round
// the colors to 256 (over SSH or in tmux, where COLORTERM is often unset)
// or strip them, which would turn the canvas into blank blocks. Choosing
// ascii is how a user asks for no color (D90).
func Run(m Model) error {
	var opts []tea.ProgramOption
	if m.mode == Halfblock {
		opts = append(opts, tea.WithColorProfile(colorprofile.TrueColor))
	}
	if _, err := tea.NewProgram(m, opts...).Run(); err != nil {
		return &errs.Error{Code: errs.IO, Message: "the viewer failed: " + err.Error()}
	}
	return nil
}
