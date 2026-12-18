package tui

import (
	"hash/fnv"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/CeyhunBoran/pixopher/internal/render"
)

// Graphics is how the viewer uses the kitty graphics protocol (D95).
type Graphics struct {
	// Probe starts the viewer in halfblock and asks the terminal what it can
	// do; it switches to Kitty when the answer is yes (`--mode auto`).
	Probe bool
	// Hint says the environment names a terminal that shows Unicode
	// placeholders (kitty or Ghostty), for when the terminal's own name does
	// not reach the viewer, as over some SSH setups.
	Hint bool
	// Tmux wraps what is sent to the terminal in tmux's passthrough.
	Tmux bool
}

// WithGraphics returns m set up for the kitty renderer.
func (m Model) WithGraphics(g Graphics) Model {
	m.gfx = g
	m.probing = g.Probe && m.mode != Kitty
	return m
}

// Mode is how the viewer draws the canvas now. With a probe pending it is
// halfblock until the terminal answers.
func (m Model) Mode() Mode { return m.mode }

// Graphics is how the viewer was set up to use kitty graphics.
func (m Model) Graphics() Graphics { return m.gfx }

// probe is what the terminal has answered to the capability query so far.
type probe struct {
	version string // the terminal's name and version (XTVERSION)
	graphic bool   // it answered the graphics query with OK
}

// placeholderTerminal reports whether the terminal named by its XTVERSION
// reply shows Unicode placeholders. WezTerm and Konsole take the graphics
// protocol but not the placeholders, so a graphics reply alone is not
// enough (D95).
func placeholderTerminal(version string) bool {
	v := strings.ToLower(version)
	return (strings.HasPrefix(v, "kitty") && !oldKitty(v)) || strings.HasPrefix(v, "ghostty")
}

// minKittyMinor is the first kitty 0.x with Unicode placeholders (D140).
const minKittyMinor = 28

// oldKitty reports whether an XTVERSION reply names a kitty older than 0.28,
// which has the graphics protocol but draws the placeholders as bare lines
// (D103, D140). A reply with no readable version is not old.
func oldKitty(version string) bool {
	v := strings.ToLower(version)
	if !strings.HasPrefix(v, "kitty(") {
		return false
	}
	v = strings.TrimSuffix(strings.TrimPrefix(v, "kitty("), ")")
	parts := strings.SplitN(v, ".", 3)
	if len(parts) < 2 {
		return false
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return false
	}
	return major == 0 && minor < minKittyMinor
}

// probeRequest is what Init sends while probing: the terminal's name, the
// graphics query, the cell size and, last, the primary device attributes
// that every terminal answers, so that the viewer knows no more answers are
// coming.
const probeRequest = ansi.RequestNameVersion + render.KittyQuery + render.RequestCellSize +
	ansi.RequestPrimaryDeviceAttributes

// learn takes in the terminal's answers to the capability query and the cell
// size, and switches to Kitty when the probe ends with a yes.
func (m *Model) learn(msg tea.Msg) {
	switch msg := msg.(type) {
	case tea.TerminalVersionMsg:
		m.found.version = msg.Name
	case uv.KittyGraphicsEvent:
		if msg.Options.ID == render.KittyQueryID && string(msg.Payload) == "OK" {
			m.found.graphic = true
		}
	case uv.CellSizeEvent:
		if msg.Width > 0 && msg.Height > 0 {
			m.cw, m.ch = msg.Width, msg.Height
			m.refit()
		}
	case uv.PrimaryDeviceAttributesEvent:
		if !m.probing {
			return
		}
		m.probing = false
		if m.found.graphic && !oldKitty(m.found.version) && (m.gfx.Hint || placeholderTerminal(m.found.version)) {
			m.mode = Kitty
			m.auto = true // the zoom is now in screen pixels, not half cells
			m.refit()
		}
	}
}

// cell is the size of a terminal cell in pixels, or the usual one before the
// terminal has said.
func (m Model) cell() (w, h int) {
	if m.cw > 0 && m.ch > 0 {
		return m.cw, m.ch
	}
	return render.DefaultCellW, render.DefaultCellH
}

// rasterize draws the kitty image for the current view, and returns the
// escape sequence that uploads it, or "" when the terminal already has it.
// The upload is skipped when nothing the terminal would see changed: the same
// pixels in the same number of cells. It does nothing outside Kitty mode.
func (m *Model) rasterize() string {
	m.kf = render.KittyFrame{}
	if m.mode != Kitty || m.width == 0 || m.height == 0 {
		return ""
	}
	cw, ch := m.cell()
	f, ok := render.Kitty(m.img, m.view, m.bg, m.flash, m.width, max(m.height-ChromeRows, 1), cw, ch)
	if !ok {
		return ""
	}
	m.kf = f
	h := fnv.New64a()
	_, _ = h.Write(f.Img.Pix)
	_, _ = h.Write([]byte{byte(f.Cols), byte(f.Cols >> 8), byte(f.Rows), byte(f.Rows >> 8),
		byte(f.Img.Rect.Dx()), byte(f.Img.Rect.Dx() >> 8), byte(f.Img.Rect.Dy()), byte(f.Img.Rect.Dy() >> 8)})
	if sum := h.Sum64(); !m.uploaded || sum != m.sent {
		m.sent, m.uploaded = sum, true
		return render.KittyUpload(render.KittyID, f, m.gfx.Tmux)
	}
	return ""
}

// upload is the command that sends an upload to the terminal.
func upload(seq string) tea.Cmd {
	if seq == "" {
		return nil
	}
	return tea.Raw(seq)
}

// Cleanup is what the terminal needs to forget the viewer's image, or "" when
// the viewer never showed one. Run writes it after the program has ended.
func (m Model) Cleanup() string {
	if !m.uploaded {
		return ""
	}
	return render.KittyDelete(render.KittyID, m.gfx.Tmux)
}
