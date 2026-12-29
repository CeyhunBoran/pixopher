package tui

import (
	"fmt"
	"image"
	"slices"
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

// Modes.
const (
	Halfblock Mode = iota // a half block with truecolor fg and bg: 2 pixels per cell vertically
	ASCII                 // palette keys as characters, like `show`
	Kitty                 // the kitty graphics protocol: real pixels
)

// String is the --mode name.
func (m Mode) String() string {
	switch m {
	case ASCII:
		return "ascii"
	case Kitty:
		return "kitty"
	}
	return "halfblock"
}

// ChromeRows is how many rows the header, the caption bar and the key help
// take; the canvas gets the rest.
const ChromeRows = 3

// FlashFor is how long the pixels of a new step stay highlighted.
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
	// LogErr says why the log can't be read, "" when it can or is missing. The
	// caption bar shows it until a message comes without one.
	LogErr string
	At     time.Time // when it was read, the viewer's clock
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

// Model is the viewer. It holds the document and how it is shown. It writes
// only through the Undoer it is given, for u and U; without one it is
// read-only.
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
	logErr     string // why there is no caption: the log can't be read
	err        string // why the document can't be read, or ""

	gfx      Graphics
	probing  bool              // the capability query is out and its last answer has not come
	found    probe             // what it has answered
	cw, ch   int               // the size of a cell in pixels, once the terminal said (0: not yet)
	kf       render.KittyFrame // the image and the cells it covers, in Kitty mode
	sent     uint64            // a hash of the image the terminal holds
	uploaded bool              // an image has been sent

	undo    Undoer // what u and U call; nil for a read-only viewer
	busy    bool   // an undo or redo is running
	redoing bool   // the one that is running is a redo
	status  status // why the last one failed

	poll time.Duration // how often Run re-reads without an event; 0: never

	stream  Stream     // the server's events, or nil
	link    LinkMsg    // whether they are followed
	live    bool       // d is a copy with strokes painted on it, not the file as read
	settled bool       // the strokes are over, and the next read replaces them
	drawing string     // the op line of the newest stroke since the last read
	strokes StrokesMsg // the strokes since the last settle, to paint again over a read they are newer than

	// What is shown of the document. solo, the onion counts and around start
	// as the document's settings and change with the keys, until the
	// document's own setting changes.
	solo           string
	onionB, onionA int
	docSolo        string // the document's setting when last read, to see it change
	docOnion       [2]int
	around         bool // the canvas is shown with its copies around it, as a tile repeats
	docTile        string
	frame          int // the frame on the canvas: the active one, or the one being played
	playing        bool
	playGen        int
	seq            []int // the frames playback goes through
	pos            int   // where in seq
}

// New returns a viewer of d, shown under name. The window size arrives as
// a message.
func New(name string, d *doc.Doc, mode Mode, bg render.Background) Model {
	m := Model{name: name, mode: mode, bg: bg, auto: true, shownRev: d.Rev}
	m.setDoc(d)
	return m
}

func (m *Model) setDoc(d *doc.Doc) {
	first := m.d == nil
	m.d = d
	if first || d.Meta.SoloLayer != m.docSolo {
		m.solo = d.Meta.SoloLayer
	}
	if first || [2]int{d.Meta.OnionBefore, d.Meta.OnionAfter} != m.docOnion {
		m.onionB, m.onionA = d.Meta.OnionBefore, d.Meta.OnionAfter
	}
	if first || d.Meta.Tile != m.docTile {
		m.around = d.Meta.Tile != ""
	}
	m.docTile = d.Meta.Tile
	m.docSolo, m.docOnion = d.Meta.SoloLayer, [2]int{d.Meta.OnionBefore, d.Meta.OnionAfter}
	if m.playing && (len(m.seq) == 0 || slices.Max(m.seq) >= len(d.Frames)) {
		m.playing = false // the frames it was playing are gone
	}
	m.redraw()
	m.refit()
}

// target is the layer and frame commands act on, in this document.
func (m *Model) target() (layer, frame int) { return ops.Target(m.d) }

// redraw makes the picture of the canvas: the frame shown (the one being
// played, or the active one), the layer shown alone if there is one, and
// the onion skin around it, which playback leaves out.
func (m *Model) redraw() {
	layer, frame := m.target()
	if m.playing {
		frame = m.seq[m.pos]
	}
	m.frame = frame
	var opt render.Options
	if i := m.d.LayerIndex(m.solo); m.solo != "" && i >= 0 {
		layer, opt = i, render.Options{Layers: []int{i}, IncludeHidden: true}
	}
	switch {
	case m.mode == ASCII:
		m.pix = m.d.Pixels(layer, frame)
	case m.onionB+m.onionA > 0 && !m.playing:
		m.img = render.Onion(m.d, frame, m.onionB, m.onionA, opt)
	default:
		m.img = render.CompositeWith(m.d, frame, opt)
	}
}

// units is the screen grid the canvas is drawn on: half-cells for
// halfblock, palette keys for ascii.
func (m Model) units() (uw, uh int) {
	rows := max(m.height-ChromeRows, 1)
	switch m.mode {
	case ASCII:
		return max(m.width/m.d.KeyWidth, 1), rows
	case Kitty:
		cw, ch := m.cell()
		return max(m.width, 1) * cw, rows * ch
	}
	return max(m.width, 1), rows * 2
}

// repeats says in which directions the canvas is shown with copies around it:
// those the document tiles in, or both when it doesn't and t was pressed.
func (m *Model) repeats() (x, y bool) {
	if !m.around {
		return false, false
	}
	if m.d.Meta.Tile == "" {
		return true, true
	}
	return m.d.Tiles()
}

// refit applies the auto zoom, or just keeps a manual view legal.
func (m *Model) refit() {
	uw, uh := m.units()
	m.view.AroundX, m.view.AroundY = m.repeats()
	if m.auto {
		fit := render.Fit
		if m.mode == Halfblock {
			fit = render.FitEven
		}
		w, h := m.view.Size(m.d.W, m.d.H)
		m.view.Zoom, m.view.X, m.view.Y = fit(w, h, uw, uh), 0, 0
	}
	m.view = m.view.Clamp(m.d.W, m.d.H, uw, uh)
}

// Init implements tea.Model. It also sends the capability query when the
// viewer is to find out whether the terminal does kitty graphics, and asks a
// forced Kitty mode for the cell size.
func (m Model) Init() tea.Cmd {
	switch {
	case m.probing:
		return tea.Batch(tickAge(), tea.Raw(probeRequest))
	case m.mode == Kitty:
		return tea.Batch(tickAge(), tea.Raw(render.RequestCellSize))
	}
	return tickAge()
}

func tickAge() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return ageTick(t) })
}

// Update implements tea.Model. In Kitty mode every change that can alter the
// picture ends in an upload, if the image is not the one the terminal has.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.update(msg)
	nm, ok := next.(Model)
	if !ok {
		return next, cmd
	}
	m = nm
	if _, tick := msg.(ageTick); tick {
		return m, cmd // nothing on the canvas changed
	}
	if seq := m.rasterize(); seq != "" {
		cmd = tea.Batch(cmd, upload(seq))
	}
	return m, cmd
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.learn(msg)
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.refit()
	case DocMsg:
		cmd := m.arrive(msg)
		m.repaint()
		return m, cmd
	case ErrMsg:
		m.err = msg.Err.Error()
	case StrokesMsg:
		m.strokes = append(m.strokes, msg...)
		m.paint(msg)
	case SettleMsg:
		m.settled, m.strokes = true, nil
	case LinkMsg:
		m.link = msg
	case undoneMsg:
		m.undone(msg)
	case ageTick:
		m.now = time.Time(msg)
		return m, tickAge()
	case playTick:
		return m, m.advance(msg)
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
// through 1, 2, 4, 6, ... so that pixel edges stay on cell edges; ascii and
// kitty (where a unit is a whole key or a whole screen pixel) step by one.
func (m Model) stepZoom(dir int) int {
	z := m.view.Zoom
	if m.mode != Halfblock {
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
		if seq := m.Cleanup(); seq != "" {
			// Delete the image while the alt screen is still up; Run does it
			// again after, in case the program ends some other way.
			return m, tea.Sequence(tea.Raw(seq), tea.Quit)
		}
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
	case "u":
		return m.undoKey(false)
	case "U", "shift+u":
		return m.undoKey(true)
	case "b":
		if m.mode != ASCII {
			m.bg = m.bg.Next()
		}
	case " ", "space":
		return m, m.togglePlay()
	case "o":
		m.toggleOnion()
	case "t":
		// The same pixels stay on screen, in the middle copy.
		was := m.view
		m.around = !m.around
		m.view.AroundX, m.view.AroundY = m.repeats()
		if m.view.AroundX != was.AroundX {
			m.view.X = m.view.X%w + (w * b2i(m.view.AroundX))
		}
		if m.view.AroundY != was.AroundY {
			m.view.Y = m.view.Y%h + (h * b2i(m.view.AroundY))
		}
		m.refit()
	case "L", "shift+l":
		m.cycleSolo()
	}
	return m, nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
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
	switch m.mode {
	case ASCII:
		canvas = render.ASCII(m.d, m.pix, m.view, m.flash, m.width, rows)
	case Kitty:
		canvas = render.KittyRows(render.KittyID, m.kf, rows)
	default:
		canvas = render.Halfblock(m.img, m.view, m.bg, m.flash, m.width, rows)
	}
	lines := make([]string, 0, m.height)
	lines = append(lines, clip(m.header(), m.width))
	lines = append(lines, canvas...)
	lines = append(lines, m.captionBar())
	lines = append(lines, clip(m.help(), m.width))
	return strings.Join(lines, "\n")
}

// help is the key help row. ascii has no background to cycle, and a
// read-only viewer has no undo.
func (m Model) help() string {
	h := "+/- zoom  f fit  hjkl or arrows pan"
	if m.mode != ASCII {
		h += "  b background"
	}
	if len(m.d.Frames) > 1 {
		h += "  space play  o onion"
	}
	if len(m.d.Layers) > 1 {
		h += "  L solo"
	}
	if m.d.Meta.Tile != "" || m.around {
		h += "  t tile"
	}
	if m.undo != nil {
		h += "  u undo  U redo"
	}
	return h + "  q quit"
}

// zoomLabel names the zoom in the unit the mode counts it in, since the
// modes count differently: screen pixels in kitty mode, half cells (one
// column, half a row) in halfblock, and palette keys in ascii.
func (m Model) zoomLabel() string {
	z := m.view.Zoom
	switch m.mode {
	case Kitty:
		return fmt.Sprintf("zoom %d px", z)
	case ASCII:
		if z == 1 {
			return "zoom 1 key"
		}
		return fmt.Sprintf("zoom %d keys", z)
	}
	if z == 1 {
		return "zoom 1 half-cell"
	}
	return fmt.Sprintf("zoom %d half-cells", z)
}

func (m Model) header() string {
	uw, uh := m.units()
	parts := []string{m.name, fmt.Sprintf("%dx%d", m.d.W, m.d.H), fmt.Sprintf("rev %d", m.d.Rev), m.zoomLabel()}
	if !m.view.Fits(m.d.W, m.d.H, uw, uh) {
		parts = append(parts, fmt.Sprintf("at %d,%d", m.view.X%m.d.W, m.view.Y%m.d.H))
	}
	if across, down := m.view.Copies(); across*down > 1 {
		parts = append(parts, fmt.Sprintf("tiled %dx%d", across, down))
	}
	if m.playing {
		parts = append(parts, fmt.Sprintf("playing %d/%d", m.frame, len(m.d.Frames)-1))
	} else if len(m.d.Frames) > 1 {
		parts = append(parts, fmt.Sprintf("frame %d/%d", m.frame, len(m.d.Frames)-1))
	}
	if m.solo != "" && m.d.LayerIndex(m.solo) >= 0 {
		parts = append(parts, "solo "+m.solo)
	}
	if m.onionB+m.onionA > 0 {
		parts = append(parts, fmt.Sprintf("onion %d/%d", m.onionB, m.onionA))
	}
	switch {
	case m.link.Served:
		parts = append(parts, "served")
	case m.link.Stale:
		parts = append(parts, "restart serve to stream")
	}
	switch m.mode {
	case ASCII:
		parts = append(parts, "ascii")
	case Kitty:
		parts = append(parts, "kitty", m.bg.String())
	default:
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
