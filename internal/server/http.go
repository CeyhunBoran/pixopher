package server

import (
	"net"
	"net/http"
	"time"

	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// eventsPath is where the events are, as Server-Sent Events: of every served
// document, or with ?file=, of one by the name it was served as.
const eventsPath = "/events"

// EventsURL is the address of the event stream.
func (s *Server) EventsURL() string { return s.url }

// listenEvents serves the event stream on a free port of the loopback
// address. It only reads, so it takes no token (D14, D136).
func (s *Server) listenEvents() error {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	addr := l.Addr().String()
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		_ = l.Close()
		return &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	hosts := map[string]bool{addr: true, net.JoinHostPort("localhost", port): true}
	mux := http.NewServeMux()
	docs := s.docs // Close drops s.docs while a handler may still run
	mux.HandleFunc("GET "+eventsPath, func(w http.ResponseWriter, r *http.Request) { s.stream(w, r, docs) })
	s.url = "http://" + addr + eventsPath
	s.http = &http.Server{
		ReadHeaderTimeout: ioTimeout,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// A web page can point a name of its own at 127.0.0.1 and read
			// from here as the same origin; its Host header gives it away.
			if !hosts[r.Host] {
				http.Error(w, "unknown host", http.StatusForbidden)
				return
			}
			mux.ServeHTTP(w, r)
		}),
	}
	go func(srv *http.Server) { _ = srv.Serve(l) }(s.http) // until Close
	return nil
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
	w.Header().Set("Cache-Control", "no-store")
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
