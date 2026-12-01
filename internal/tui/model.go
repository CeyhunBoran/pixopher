package tui

import (
	"fmt"
	"image"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/pxofile"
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

// ChromeRows is how many rows the header, the caption bar and the key help
// take; the canvas gets the rest.
const ChromeRows = 3

// FlashFor is how long the pixels of a new step stay highlighted (D92).
const FlashFor = 600 * time.Millisecond

// DocMsg tells the viewer that a revision of the document arrived. The
// follower sends one when the viewer starts and one after each change to
// the document or its log.
type DocMsg struct {
	Doc *doc.Doc
	// Log is the effective history of Doc, oldest first (history.Build). It
	// is nil when the log is missing or can't be read, and the viewer then
	// keeps the caption it has. The document is written before its log
	// entry, so Log may end at an older rev than Doc; the entry arrives
	// with the next message.
	Log []pxofile.Entry
	At  time.Time // when it was read, the viewer's clock
}

// ErrMsg tells the viewer that the document can't be read. The caption bar
// shows it until the next DocMsg.
type ErrMsg struct{ Err error }

// ageTick is the one-second heartbeat that keeps the "3s ago" in the
// caption bar moving. flashEnd fires when the flash is due to stop.
type (
	ageTick  time.Time
	flashEnd time.Time
)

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

	now        time.Time // the viewer's clock: the newest time a message carried
	shownRev   int       // the newest rev whose pixels were flashed, or were there at the start
	flash      *render.Flash
	flashUntil time.Time
	caption    caption
	err        string // why the document can't be read, or ""
}

// New returns a viewer of d, shown under name. The window size arrives as
// a message.
func New(name string, d *doc.Doc, mode Mode, bg render.Background) Model {
	m := Model{name: name, mode: mode, bg: bg, auto: true, shownRev: d.Rev}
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
		fit := render.Fit
		if m.mode != ASCII {
			fit = render.FitEven
		}
		m.view = render.View{Zoom: fit(m.d.W, m.d.H, uw, uh)}
	}
	m.view = m.view.Clamp(m.d.W, m.d.H, uw, uh)
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd { return tickAge() }

func tickAge() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return ageTick(t) })
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.refit()
	case DocMsg:
		return m, m.arrive(msg)
	case ErrMsg:
		m.err = msg.Err.Error()
	case ageTick:
		m.now = time.Time(msg)
		return m, tickAge()
	case flashEnd:
		m.now = time.Time(msg)
		if !m.now.Before(m.flashUntil) {
			m.flash = nil
		}
	case tea.KeyPressMsg:
		return m.key(msg.String())
	}
	return m, nil
}

// stepZoom is the zoom one + (dir 1) or - (dir -1) away. Halfblock steps
// through 1, 2, 4, 6, ... so that pixel edges stay on cell edges; ascii steps
// by one.
func (m Model) stepZoom(dir int) int {
	z := m.view.Zoom
	if m.mode == ASCII {
		return z + dir
	}
	switch {
	case dir > 0 && z == 1:
		return 2
	case dir > 0:
		return z + 2 - z%2
	case z <= 2:
		return 1
	default:
		return z - 2 + z%2
	}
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
		m.view = m.view.ZoomTo(m.stepZoom(+1), w, h, uw, uh)
	case "-", "_":
		m.auto = false
		m.view = m.view.ZoomTo(m.stepZoom(-1), w, h, uw, uh)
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
		canvas = render.ASCII(m.d, m.pix, m.view, m.flash, m.width, rows)
	} else {
		canvas = render.Halfblock(m.img, m.view, m.bg, m.flash, m.width, rows)
	}
	lines := make([]string, 0, m.height)
	lines = append(lines, clip(m.header(), m.width))
	lines = append(lines, canvas...)
	lines = append(lines, m.captionBar())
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
