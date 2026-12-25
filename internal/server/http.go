package server

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"math"
	"net"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/CeyhunBoran/pixopher/internal/doc"
	"github.com/CeyhunBoran/pixopher/internal/engine"
	"github.com/CeyhunBoran/pixopher/internal/errs"
	"github.com/CeyhunBoran/pixopher/internal/export"
	"github.com/CeyhunBoran/pixopher/internal/history"
	"github.com/CeyhunBoran/pixopher/internal/ops"
	"github.com/CeyhunBoran/pixopher/internal/render"
	"github.com/CeyhunBoran/pixopher/internal/webui"
)

// The routes of the HTTP listener. Only /events is documented as public
// (docs/live-view.md); the /api routes and /frame.png are the web viewer's
// own and may change with it.
const (
	eventsPath = "/events" // Server-Sent Events of every served document, or with ?file=, of one
	filesPath  = "/api/files"
	infoPath   = "/api/info"
	palettePth = "/api/palette"
	lintPath   = "/api/lint"
	logPath    = "/api/log"
	undoPath   = "/api/undo"    // POST; ?redo=1 redoes
	restorePth = "/api/restore" // POST ?rev=n
	framePath  = "/frame.png"
	lapsePath  = "/api/timelapse.gif" // the `export --timelapse` GIF, for Record
)

// viewerAuthor is who the undos and redos of the web viewer are written as,
// like those of `watch`.
const viewerAuthor = "viewer"

// Base is the address the viewer and its routes are under, with no path.
func (s *Server) Base() string { return s.base }

// Token is what the routes that read or write a document ask for, as the
// token query parameter.
func (s *Server) Token() string { return s.token }

// ViewerURL is the address of the web viewer, with its token.
func (s *Server) ViewerURL() string { return s.base + "/?token=" + url.QueryEscape(s.token) }

// EventsURL is the address of the event stream, with its token.
func (s *Server) EventsURL() string {
	return s.base + eventsPath + "?token=" + url.QueryEscape(s.token)
}

// eventsOf is the address of the event stream of d alone, with the token.
func (s *Server) eventsOf(d *served) string {
	return s.EventsURL() + "&file=" + url.QueryEscape(d.File)
}

// listenHTTP serves the web viewer and the event stream on the loopback
// address. With Config.Port set to the default a busy port is
// replaced by a free one; with an explicit one it is an error.
func (s *Server) listenHTTP() error {
	l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(s.cfg.Port)))
	if err != nil && s.cfg.Port != 0 && s.cfg.FreeIfBusy {
		l, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		return errs.New(errs.IO, "%s", err.Error()).WithHint("pick another --port").WithArg("port")
	}
	addr := l.Addr().String()
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		_ = l.Close()
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	s.token = randomToken()
	s.base = "http://" + addr
	hosts := map[string]bool{addr: true, net.JoinHostPort("localhost", port): true}
	docs := s.docs // Close drops s.docs while a handler may still run
	mux := http.NewServeMux()
	guard := func(h func(http.ResponseWriter, *http.Request, []*served)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("token")), []byte(s.token)) != 1 {
				http.Error(w, "missing or wrong token", http.StatusUnauthorized)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			h(w, r, docs)
		}
	}
	mux.HandleFunc("GET "+eventsPath, guard(s.stream))
	mux.HandleFunc("GET "+filesPath, guard(s.files))
	mux.HandleFunc("GET "+infoPath, guard(s.observer("info", nil)))
	mux.HandleFunc("GET "+palettePth, guard(s.observer("palette list", nil)))
	mux.HandleFunc("GET "+lintPath, guard(s.observer("lint", func(q url.Values) ([]string, error) {
		all := []string{"--limit", "0"} // the page has room for every finding
		if !q.Has("frame") {
			return all, nil
		}
		if n, err := strconv.Atoi(q.Get("frame")); err != nil || n < 0 {
			return nil, errs.New(errs.Usage, "frame must be 0 or more").WithArg("frame")
		}
		return append(all, "--frame", q.Get("frame")), nil
	})))
	mux.HandleFunc("GET "+logPath, guard(s.log))
	mux.HandleFunc("GET "+framePath, guard(s.frame))
	mux.HandleFunc("GET "+lapsePath, guard(s.timelapse))
	mux.HandleFunc("POST "+undoPath, guard(s.undo))
	mux.HandleFunc("POST "+restorePth, guard(s.restore))
	// The page and its scripts hold no document, so they take no token: the
	// page reads its own from the address it was opened at.
	assets := http.FileServerFS(webui.FS())
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		// The file server takes types from the OS's table, which differs
		// (Windows says application/javascript), so they are fixed here.
		if typ, ok := assetTypes[path.Ext(r.URL.Path)]; ok {
			w.Header().Set("Content-Type", typ)
		}
		assets.ServeHTTP(w, r)
	})
	s.http = &http.Server{
		ReadHeaderTimeout: ioTimeout,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// A web page can point a name of its own at 127.0.0.1 and read
			// from here as the same origin; its Host header gives it away.
			if !hosts[r.Host] {
				http.Error(w, "unknown host", http.StatusForbidden)
				return
			}
			h := w.Header()
			h.Set("Referrer-Policy", "no-referrer") // the token is in the address
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; "+
				"connect-src 'self'; img-src 'self' data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
			mux.ServeHTTP(w, r)
		}),
	}
	go func(srv *http.Server) { _ = srv.Serve(l) }(s.http) // until Close
	return nil
}

// assetTypes are the content types of the web viewer's files, by
// extension; "" is the page at "/".
var assetTypes = map[string]string{
	"":      "text/html; charset=utf-8",
	".html": "text/html; charset=utf-8",
	".js":   "text/javascript; charset=utf-8",
	".css":  "text/css; charset=utf-8",
}

// stream sends events until the viewer leaves, falls behind or the server
// closes.
func (s *Server) stream(w http.ResponseWriter, r *http.Request, docs []*served) {
	var only *served
	if q := r.URL.Query(); q.Has("file") {
		for _, d := range docs {
			if d.File == q.Get("file") {
				only = d
				break
			}
		}
		if only == nil {
			http.Error(w, "not a served file", http.StatusNotFound)
			return
		}
	}
	sub := s.events.subscribe(only, docs)
	defer s.events.unsubscribe(sub)
	w.Header().Set("Content-Type", "text/event-stream")
	rc := http.NewResponseController(w)
	for {
		select {
		case <-r.Context().Done():
			return
		case data, ok := <-sub.events:
			if !ok {
				return
			}
			_ = rc.SetWriteDeadline(time.Now().Add(ioTimeout))
			for _, part := range [][]byte{[]byte("data: "), data, []byte("\n\n")} {
				if _, err := w.Write(part); err != nil {
					return
				}
			}
			if err := rc.Flush(); err != nil {
				return
			}
			sub.read(data)
		}
	}
}

// files lists the served documents, for the tabs.
func (s *Server) files(w http.ResponseWriter, _ *http.Request, docs []*served) {
	names := make([]string, len(docs))
	for i, d := range docs {
		names[i] = d.File
	}
	writeJSONBody(w, http.StatusOK, struct {
		OK       bool     `json:"ok"`
		Files    []string `json:"files"`
		ReadOnly bool     `json:"read_only"`
	}{true, names, s.cfg.ReadOnly})
}

// target finds the document a request is about: ?file=, or the only one.
func target(r *http.Request, docs []*served) (*served, error) {
	name := r.URL.Query().Get("file")
	if name == "" && len(docs) == 1 {
		return docs[0], nil
	}
	for _, d := range docs {
		if d.File == name {
			return d, nil
		}
	}
	return nil, errs.New(errs.NoFile, "%q is not a served file", name).WithArg("file")
}

// load reads the document of d from its file, as a reading command does: it
// takes no lock, so a paced run never holds a viewer up. With ?rev= it is
// the document as it was at that rev.
func load(r *http.Request, d *served) (*doc.Doc, error) {
	q := r.URL.Query()
	if !q.Has("rev") {
		return (engine.Direct{}).Load(d.path)
	}
	rev, err := strconv.Atoi(q.Get("rev"))
	if err != nil {
		return nil, errs.New(errs.Usage, "rev must be a number").WithArg("rev")
	}
	cur, chain, err := (engine.Direct{}).History(d.path)
	if err != nil {
		return nil, err
	}
	return history.At(cur, chain, rev)
}

// observer serves an observation op as its --json report, byte for byte.
// args turns the query into the op's tokens.
func (s *Server) observer(name string, args func(url.Values) ([]string, error)) func(http.ResponseWriter, *http.Request, []*served) {
	return func(w http.ResponseWriter, r *http.Request, docs []*served) {
		d, err := target(r, docs)
		if err != nil {
			writeError(w, err)
			return
		}
		op, _ := s.cfg.Registry.Lookup(name)
		o, ok := op.(ops.Observer)
		if !ok {
			writeError(w, errs.New(errs.Usage, "%s is not an observation", name))
			return
		}
		var tokens []string
		if args != nil {
			if tokens, err = args(r.URL.Query()); err != nil {
				writeError(w, err)
				return
			}
		}
		parsed, err := ops.Parse(o.Spec().Args, tokens)
		if err != nil {
			writeError(w, err)
			return
		}
		cur, err := load(r, d)
		if err != nil {
			writeError(w, err)
			return
		}
		rep, err := ops.Observe(o, cur, parsed)
		if err != nil {
			writeError(w, err)
			return
		}
		line, err := ops.ReportJSON(rep)
		if err != nil {
			writeError(w, err)
			return
		}
		writeBody(w, http.StatusOK, "application/json", line)
	}
}

// log serves `log --json`, with ?limit= as the flag.
func (s *Server) log(w http.ResponseWriter, r *http.Request, docs []*served) {
	d, err := target(r, docs)
	if err != nil {
		writeError(w, err)
		return
	}
	limit := 0
	if v := r.URL.Query().Get("limit"); v != "" {
		if limit, err = strconv.Atoi(v); err != nil || limit < 0 {
			writeError(w, errs.New(errs.Usage, "limit must be 0 or more").WithArg("limit"))
			return
		}
	}
	cur, chain, err := (engine.Direct{}).History(d.path)
	if err != nil {
		writeError(w, err)
		return
	}
	warnings := chain.Warnings
	if warnings == nil {
		warnings = []string{}
	}
	writeJSONBody(w, http.StatusOK, struct {
		OK       bool               `json:"ok"`
		Rev      int                `json:"rev"`
		Entries  []history.LogEntry `json:"entries"`
		Warnings []string           `json:"warnings"`
	}{true, cur.Rev, chain.Log(limit), warnings})
}

// frame draws one frame as a PNG at one pixel per pixel, for the page to
// scale: ?frame= (default the active one), ?rev= for an older document, and
// ?onion=off|doc|B,A (default doc, the document's own settings, as `watch`
// starts). It shows the layer the document solos, like `watch` does.
func (s *Server) frame(w http.ResponseWriter, r *http.Request, docs []*served) {
	d, err := target(r, docs)
	if err != nil {
		writeError(w, err)
		return
	}
	cur, err := load(r, d)
	if err != nil {
		writeError(w, err)
		return
	}
	q := r.URL.Query()
	_, frame := ops.Target(cur)
	if q.Has("frame") {
		if frame, err = strconv.Atoi(q.Get("frame")); err != nil {
			writeError(w, errs.New(errs.Usage, "frame must be a number").WithArg("frame"))
			return
		}
	}
	if frame < 0 || frame >= len(cur.Frames) {
		writeError(w, errs.New(errs.UnknownFrame, "frame %d is not in 0..%d", frame, len(cur.Frames)-1).WithArg("frame"))
		return
	}
	before, after, err := onionOf(q.Get("onion"), cur)
	if err != nil {
		writeError(w, err)
		return
	}
	var opt render.Options
	if i := cur.LayerIndex(cur.Meta.SoloLayer); cur.Meta.SoloLayer != "" && i >= 0 {
		opt = render.Options{Layers: []int{i}, IncludeHidden: true}
	}
	img := render.CompositeWith(cur, frame, opt)
	if before+after > 0 {
		img = render.Onion(cur, frame, before, after, opt)
	}
	var buf bytes.Buffer
	if err := export.PNG(&buf, img, export.PNGOptions{}); err != nil {
		writeError(w, err)
		return
	}
	writeBody(w, http.StatusOK, "image/png", buf.Bytes())
}

// timelapse serves the GIF `export --timelapse` writes, for the viewer's
// Record and Save timelapse: ?from= and ?to= (revs), ?per=step|tx|pixel,
// ?captions=1, ?scale=, ?fps= and ?duration=, as the flags of the same
// names. It is a read: it takes no lock and works under --read-only.
func (s *Server) timelapse(w http.ResponseWriter, r *http.Request, docs []*served) {
	d, err := target(r, docs)
	if err != nil {
		writeError(w, err)
		return
	}
	opt, err := timelapseQuery(r.URL.Query())
	if err != nil {
		writeError(w, err)
		return
	}
	cur, chain, err := (engine.Direct{}).History(d.path)
	if err != nil {
		writeError(w, err)
		return
	}
	data, _, err := engine.TimelapseGIF(cur, chain, opt, 0)
	if err != nil {
		writeError(w, err)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+gifName(d.File)+`"`)
	writeBody(w, http.StatusOK, "image/gif", data)
}

// timelapseQuery reads the parameters of /api/timelapse.gif, with the
// defaults and limits of `export --timelapse`.
func timelapseQuery(q url.Values) (engine.TimelapseOptions, error) {
	opt := engine.TimelapseOptions{
		From: -1, To: -1, FPS: engine.DefaultFPS, Duration: engine.DefaultDuration, HoldLast: engine.DefaultHoldLast,
		Frame: -1, Scale: 1, Captions: q.Get("captions") == "1", MaxSide: export.MaxSide,
	}
	ints := []struct {
		name     string
		to       *int
		min, max int
	}{
		{"from", &opt.From, 0, math.MaxInt}, {"to", &opt.To, 0, math.MaxInt},
		{"scale", &opt.Scale, 1, export.MaxScale}, {"fps", &opt.FPS, 1, engine.MaxFPS},
	}
	for _, p := range ints {
		if !q.Has(p.name) {
			continue
		}
		n, err := strconv.Atoi(q.Get(p.name))
		if err != nil || n < p.min || n > p.max {
			if p.max == math.MaxInt {
				return opt, errs.New(errs.Usage, "%s must be a rev, 0 or more", p.name).WithArg(p.name)
			}
			return opt, errs.New(errs.Usage, "%s must be %d to %d", p.name, p.min, p.max).WithArg(p.name)
		}
		*p.to = n
	}
	if opt.From >= 0 && opt.To >= 0 && opt.From > opt.To {
		return opt, errs.New(errs.Usage, "from %d is after to %d", opt.From, opt.To).WithArg("from")
	}
	switch q.Get("per") {
	case "", "step":
	case "tx":
		opt.PerTx = true
	case "pixel":
		opt.PerPixel = true
	default:
		return opt, errs.New(errs.Usage, "per is step, tx or pixel").WithArg("per")
	}
	if q.Has("duration") {
		v, err := time.ParseDuration(q.Get("duration"))
		if err != nil || v != 0 && (v < time.Second || v > engine.MaxDuration) {
			return opt, errs.New(errs.Usage, "duration is 1s to %s, or 0 for no limit", engine.MaxDuration).WithArg("duration")
		}
		opt.Duration = v
	}
	return opt, nil
}

// gifName is the file name a timelapse of file is saved as: its base
// name, with anything but letters, digits, '-' and '_' made '_'.
func gifName(file string) string {
	base := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	b := []byte(base)
	for i, c := range b {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_':
		default:
			b[i] = '_'
		}
	}
	return string(b) + "-timelapse.gif"
}

// onionOf reads ?onion=: nothing or "doc" is the document's own, "off" none,
// and "B,A" that many frames before and after.
func onionOf(v string, d *doc.Doc) (before, after int, err error) {
	switch v {
	case "", "doc":
		return d.Meta.OnionBefore, d.Meta.OnionAfter, nil
	case "off":
		return 0, 0, nil
	}
	b, a, ok := strings.Cut(v, ",")
	nb, e1 := strconv.Atoi(b)
	na, e2 := strconv.Atoi(a)
	if !ok || e1 != nil || e2 != nil || nb < 0 || na < 0 || nb > doc.MaxOnion || na > doc.MaxOnion {
		return 0, 0, errs.New(errs.Usage, "onion is off, doc or B,A with 0..%d each", doc.MaxOnion).WithArg("onion")
	}
	return nb, na, nil
}

// undo is a write of the viewer: the newest transaction of
// anyone is undone, or with ?redo=1 the last undo is redone. It never forces.
func (s *Server) undo(w http.ResponseWriter, r *http.Request, docs []*served) {
	redo := r.URL.Query().Get("redo") == "1"
	s.write(w, r, docs, request{Op: opUndo, Undo: &history.Request{Redo: redo, N: 1, Any: !redo}})
}

// restore is "Restore to here": the document goes back to ?rev=n as
// one step, which undo takes back.
func (s *Server) restore(w http.ResponseWriter, r *http.Request, docs []*served) {
	rev := r.URL.Query().Get("rev")
	if n, err := strconv.Atoi(rev); err != nil || n < 0 || strconv.Itoa(n) != rev {
		writeError(w, errs.New(errs.Usage, "rev must be 0 or more").WithArg("rev"))
		return
	}
	s.write(w, r, docs, request{Op: opRestore, To: rev})
}

// write runs one of the viewer's writes as author viewer. It queues behind
// the transaction under way like any other command, and --read-only turns
// it off.
func (s *Server) write(w http.ResponseWriter, r *http.Request, docs []*served, req request) {
	if s.cfg.ReadOnly {
		writeError(w, errs.New(errs.Usage, "the server is read-only").WithHint("restart `pxo serve` without --read-only"))
		return
	}
	d, err := target(r, docs)
	if err != nil {
		writeError(w, err)
		return
	}
	// Close waits for it, so the lock of the file is not released under it.
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		writeError(w, errs.New(errs.ServerUnavailable, "the server is stopping"))
		return
	}
	s.wg.Add(1)
	s.mu.Unlock()
	defer s.wg.Done()
	d.mu.Lock()
	defer d.mu.Unlock()
	req.Token, req.Path = d.token, d.path
	req.Options = options{Author: viewerAuthor, Now: time.Now().UTC()}
	res, err := s.publish(d, req)
	d.cache.Warm(d.path)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSONBody(w, http.StatusOK, struct {
		OK  bool `json:"ok"`
		Rev int  `json:"rev"`
	}{true, res.Rev})
}

// statusOf is the HTTP status of an error.
func statusOf(err error) int {
	e, ok := asErr(err)
	if !ok {
		return http.StatusInternalServerError
	}
	switch e.Code {
	case errs.NoFile, errs.NoHistory:
		return http.StatusNotFound
	case errs.UndoConflict, errs.Locked, errs.RevConflict:
		return http.StatusConflict
	case errs.IO:
		return http.StatusInternalServerError
	case errs.ServerUnavailable:
		return http.StatusServiceUnavailable
	}
	return http.StatusBadRequest
}

// writeError answers with the error envelope of `--json`.
func writeError(w http.ResponseWriter, err error) {
	e, ok := asErr(err)
	if !ok {
		e = &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	writeJSONBody(w, statusOf(err), struct {
		OK    bool        `json:"ok"`
		Error *errs.Error `json:"error"`
	}{false, e})
}

func writeJSONBody(w http.ResponseWriter, status int, v any) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeBody(w, status, "application/json", buf.Bytes())
}

func writeBody(w http.ResponseWriter, status int, contentType string, body []byte) {
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func asErr(err error) (*errs.Error, bool) { return errors.AsType[*errs.Error](err) }

// randomToken is the secret of one server run.
func randomToken() string { return rand.Text() }
