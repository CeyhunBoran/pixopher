package tui

import (
	"context"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// Run shows m on the terminal until the user quits, and keeps it up to date
// with the document at path as other processes change it, and with the
// strokes of the server's stream when m has one. It takes over the
// screen and gives it back on the way out.
//
// Halfblock and kitty are the truecolor modes, so bubbletea is told to keep
// 24-bit colors: left to itself it reads COLORTERM and NO_COLOR and would
// round the colors to 256 (over SSH or in tmux, where COLORTERM is often
// unset) or strip them, which would turn the canvas into blank blocks, and
// in kitty mode change the image id that the placeholder cells carry in their
// color. Choosing ascii is how a user asks for no color.
func Run(m Model, path string, b engine.Backend) error {
	f, err := Follow(path, b, m.poll)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if m.stream == nil {
		return show(m, f.Run)
	}
	return show(m, func(ctx context.Context, send func(tea.Msg)) {
		done := make(chan struct{})
		go func() {
			defer close(done)
			m.stream(ctx, send, f.Kick)
		}()
		f.Run(ctx, send)
		<-done
	})
}

// Replay shows m on the terminal and plays p into it, until the user quits.
// The model is the one `watch` uses, so its keys work the same.
func Replay(m Model, p *Player) error { return show(m, p.Run) }

// show runs the viewer with feed sending it messages, and gives the screen
// back on the way out. See Run for the color profile.
func show(m Model, feed func(context.Context, func(tea.Msg))) error {
	var opts []tea.ProgramOption
	if m.mode != ASCII {
		opts = append(opts, tea.WithColorProfile(colorprofile.TrueColor))
	}
	p := tea.NewProgram(m, opts...)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		feed(ctx, p.Send)
	}()
	final, err := p.Run()
	cancel()
	<-done
	// Take the viewer's image off the terminal, whether the user quit or the
	// program ended some other way.
	if fm, ok := final.(Model); ok {
		_, _ = io.WriteString(os.Stdout, fm.Cleanup())
	}
	if err != nil {
		return &errs.Error{Code: errs.IO, Message: "the viewer failed: " + err.Error()}
	}
	return nil
}
