package tui

import (
	"fmt"
	"image"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/render"
)

// Mode is how the canvas is drawn.
type Mode int

// Modes. Kitty graphics come later (docs/roadmap.md, M3).
const (
	Halfblock Mode = iota // a half block with truecolor fg and bg: 2 pixels per cell vertically
	ASCII                 // palette keys as characters, like `show`
)

// String is the --mode name.
func (m Mode) String() string {
	if m == ASCII {
		return "ascii"
	}
	return "halfblock"
}

// ChromeRows is how many rows the header and the key help take; the canvas
// gets the rest.
const ChromeRows = 2

// DocMsg tells the viewer that a new revision of the document arrived. The
// file watcher of the next slice sends it.
type DocMsg struct{ Doc *doc.Doc }

// Model is the viewer. It holds the document and how it is shown, and it
// never writes anything.
type Model struct {
	name          string
	d             *doc.Doc
	img           *image.NRGBA // the composite, for halfblock
	pix           []doc.Index  // the target cel, for ascii
	mode          Mode
	bg            render.Background
	view          render.View
	auto          bool // the zoom follows the window until the user zooms
	width, height int
}

// New returns a viewer of d, shown under name. The window size arrives as
// a message.
func New(name string, d *doc.Doc, mode Mode, bg render.Background) Model {
	m := Model{name: name, mode: mode, bg: bg, auto: true}
	m.setDoc(d)
	return m
}

func (m *Model) setDoc(d *doc.Doc) {
	m.d = d
	layer, frame := ops.Target(d)
	if m.mode == ASCII {
		m.pix = d.Pixels(layer, frame)
	} else {
		m.img, _ = render.Composite(d, frame)
	}
	m.refit()
}

// units is the screen grid the canvas is drawn on: half-cells for
// halfblock, palette keys for ascii.
func (m Model) units() (uw, uh int) {
	rows := max(m.height-ChromeRows, 1)
	if m.mode == ASCII {
		return max(m.width/m.d.KeyWidth, 1), rows
	}
	return max(m.width, 1), rows * 2
}

// refit applies the auto zoom, or just keeps a manual view legal.
func (m *Model) refit() {
	uw, uh := m.units()
	if m.auto {
		m.view = render.View{Zoom: render.Fit(m.d.W, m.d.H, uw, uh)}
	}
	m.view = m.view.Clamp(m.d.W, m.d.H, uw, uh)
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd { return nil }

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.refit()
	case DocMsg:
		m.setDoc(msg.Doc)
	case tea.KeyPressMsg:
		return m.key(msg.String())
	}
	return m, nil
}

func (m Model) key(k string) (tea.Model, tea.Cmd) {
	uw, uh := m.units()
	w, h := m.d.W, m.d.H
	dx, dy := m.view.Step(uw, uh)
	switch k {
	case "q", "esc", "ctrl+c":
		return m, tea.Quit
	case "+", "=":
		m.auto = false
		m.view = m.view.ZoomTo(m.view.Zoom+1, w, h, uw, uh)
	case "-", "_":
		m.auto = false
		m.view = m.view.ZoomTo(m.view.Zoom-1, w, h, uw, uh)
	case "f", "0":
		m.auto = true
		m.refit()
	case "left", "h":
		m.view = m.view.Pan(-dx, 0, w, h, uw, uh)
	case "right", "l":
		m.view = m.view.Pan(dx, 0, w, h, uw, uh)
	case "up", "k":
		m.view = m.view.Pan(0, -dy, w, h, uw, uh)
	case "down", "j":
		m.view = m.view.Pan(0, dy, w, h, uw, uh)
	case "b":
		if m.mode == Halfblock {
			m.bg = m.bg.Next()
		}
	}
	return m, nil
}

// View implements tea.Model.
func (m Model) View() tea.View {
	v := tea.NewView(m.Frame())
	v.AltScreen = true
	return v
}

// Frame is the whole screen as text: the header, the canvas and the key
// help. It is empty until the window size is known.
func (m Model) Frame() string {
	if m.width == 0 || m.height == 0 {
		return ""
	}
	rows := max(m.height-ChromeRows, 1)
	var canvas []string
	if m.mode == ASCII {
		canvas = render.ASCII(m.d, m.pix, m.view, m.width, rows)
	} else {
		canvas = render.Halfblock(m.img, m.view, m.bg, m.width, rows)
	}
	lines := make([]string, 0, m.height)
	lines = append(lines, clip(m.header(), m.width))
	lines = append(lines, canvas...)
	h := help
	if m.mode == ASCII {
		h = asciiHelp
	}
	lines = append(lines, clip(h, m.width))
	return strings.Join(lines, "\n")
}

const (
	help      = "+/- zoom  f fit  hjkl or arrows pan  b background  q quit"
	asciiHelp = "+/- zoom  f fit  hjkl or arrows pan  q quit" // ascii has no background
)

func (m Model) header() string {
	uw, uh := m.units()
	parts := []string{m.name, fmt.Sprintf("%dx%d", m.d.W, m.d.H), fmt.Sprintf("rev %d", m.d.Rev),
		fmt.Sprintf("zoom %dx", m.view.Zoom)}
	if !m.view.Fits(m.d.W, m.d.H, uw, uh) {
		parts = append(parts, fmt.Sprintf("at %d,%d", m.view.X, m.view.Y))
	}
	if m.mode == ASCII {
		parts = append(parts, "ascii")
	} else {
		parts = append(parts, m.bg.String())
	}
	return strings.Join(parts, "  ")
}

// clip cuts s to at most n characters.
func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
