package virtualmask

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"
)

//go:embed web
var webFS embed.FS

// Options configures a Server.
type Options struct {
	// AllowLAN disables the loopback-only Host check. Leave it false unless you
	// really want other machines to reach the simulator (it has no authentication).
	AllowLAN bool
	// LatencyMs is the simulated delay between a write and the mask's notification.
	LatencyMs int
}

// Settings are the fault-injection / link settings shown in the UI.
type Settings struct {
	LinkUp          bool `json:"linkUp"`
	LatencyMs       int  `json:"latencyMs"`
	DropPercent     int  `json:"dropPercent"`
	DropNext        int  `json:"dropNext"`
	ClientConnected bool `json:"clientConnected"`
}

type sseMsg struct {
	event string
	data  []byte
}

type queued struct {
	enc []byte
	at  time.Time
}

type bleClient struct {
	ch     chan []byte
	closed chan struct{}
}

// Server exposes a Device over HTTP: a stand-in for the BLE radio plus a web UI.
type Server struct {
	opts Options
	dev  *Device

	mu       sync.Mutex
	set      Settings
	browsers map[chan sseMsg]struct{}
	clients  map[*bleClient]struct{}

	queue chan queued
	done  chan struct{}
	once  sync.Once
}

// New creates a Server with a fresh virtual mask.
func New(opts Options) *Server {
	s := &Server{
		opts:     opts,
		browsers: map[chan sseMsg]struct{}{},
		clients:  map[*bleClient]struct{}{},
		queue:    make(chan queued, 1024),
		done:     make(chan struct{}),
		set:      Settings{LinkUp: true, LatencyMs: opts.LatencyMs},
	}
	s.dev = NewDevice(s)
	go s.dispatch()
	return s
}

// Device returns the virtual mask (useful for assertions in tests).
func (s *Server) Device() *Device { return s.dev }

// Close stops the notification dispatcher.
func (s *Server) Close() { s.once.Do(func() { close(s.done) }) }

// ------------------------------------------------------------------ Sink

// Emit implements Sink: publish a UI event to every connected browser.
func (s *Server) Emit(name string, payload interface{}) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	s.broadcast(sseMsg{name, data})
}

func (s *Server) broadcast(m sseMsg) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.browsers {
		select {
		case ch <- m:
		default: // too slow: drop it; the browser reconnects and gets a full resync
			delete(s.browsers, ch)
			close(ch)
		}
	}
}

// Notify implements Sink: queue a notification for the BLE client.
func (s *Server) Notify(enc []byte) {
	s.mu.Lock()
	lat := s.set.LatencyMs
	s.mu.Unlock()
	select {
	case s.queue <- queued{enc: enc, at: time.Now().Add(time.Duration(lat) * time.Millisecond)}:
	default:
	}
}

func (s *Server) dispatch() {
	for {
		select {
		case <-s.done:
			return
		case q := <-s.queue:
			if wait := time.Until(q.at); wait > 0 {
				select {
				case <-time.After(wait):
				case <-s.done:
					return
				}
			}
			s.mu.Lock()
			drop, changed := false, false
			switch {
			case !s.set.LinkUp:
				drop = true
			case s.set.DropNext > 0:
				s.set.DropNext--
				drop, changed = true, true
			case s.set.DropPercent > 0 && rand.Intn(100) < s.set.DropPercent:
				drop = true
			}
			targets := make([]*bleClient, 0, len(s.clients))
			for c := range s.clients {
				targets = append(targets, c)
			}
			s.mu.Unlock()
			if drop {
				s.logEntry("warn", "notification from the mask was dropped (fault injection / link down)")
				if changed {
					s.broadcastSettings()
				}
				continue
			}
			for _, c := range targets {
				select {
				case c.ch <- q.enc:
				default:
				}
			}
		}
	}
}

func (s *Server) logEntry(kind, msg string) {
	s.Emit("log", LogEntry{Time: time.Now().Format("15:04:05.000"), Kind: kind, Msg: msg})
}

func (s *Server) broadcastSettings() {
	s.mu.Lock()
	set := s.set
	set.ClientConnected = len(s.clients) > 0
	s.mu.Unlock()
	s.Emit("settings", set)
}

// ------------------------------------------------------------------ HTTP

// Handler returns the HTTP handler for the simulator.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/ble/command", s.handleWrite(func(b []byte) { s.dev.WriteCommand(b) }))
	mux.HandleFunc("/ble/upload", s.handleWrite(func(b []byte) { s.dev.WriteUpload(b) }))
	mux.HandleFunc("/ble/audio", s.handleWrite(func(b []byte) { s.dev.WriteAudio(b) }))
	mux.HandleFunc("/ble/notify", s.handleNotify)
	mux.HandleFunc("/events", s.handleEvents)
	mux.HandleFunc("/api/settings", s.handleSettings)
	mux.HandleFunc("/api/reset", s.handleReset)

	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		panic(err)
	}
	mux.Handle("/", http.FileServer(http.FS(sub)))
	return s.guard(mux)
}

// guard rejects requests that could only come from a hostile web page or a
// DNS-rebinding attack, and adds restrictive browser security headers.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.opts.AllowLAN && !isLoopbackHost(r.Host) {
			http.Error(w, "forbidden: this simulator only answers to localhost", http.StatusForbidden)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || u.Host != r.Host {
				http.Error(w, "forbidden: cross-origin request", http.StatusForbidden)
				return
			}
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self' data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func isLoopbackHost(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (s *Server) linkUp() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.set.LinkUp
}

func (s *Server) handleWrite(apply func([]byte)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		if !s.linkUp() {
			http.Error(w, "BLE link is down (simulated)", http.StatusServiceUnavailable)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1024))
		if err != nil {
			http.Error(w, "bad body", http.StatusRequestEntityTooLarge)
			return
		}
		apply(body)
		w.WriteHeader(http.StatusNoContent)
	}
}

func startSSE(w http.ResponseWriter) (http.Flusher, bool) {
	f, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return nil, false
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	return f, true
}

// handleNotify is the "notification characteristic": one hex-encoded 16-byte
// encrypted notification per SSE event.
func (s *Server) handleNotify(w http.ResponseWriter, r *http.Request) {
	if !s.linkUp() {
		http.Error(w, "BLE link is down (simulated)", http.StatusServiceUnavailable)
		return
	}
	f, ok := startSSE(w)
	if !ok {
		return
	}
	c := &bleClient{ch: make(chan []byte, 256), closed: make(chan struct{})}
	s.mu.Lock()
	s.clients[c] = struct{}{}
	s.mu.Unlock()
	s.logEntry("ok", "BLE client connected")
	s.broadcastSettings()
	defer func() {
		s.mu.Lock()
		delete(s.clients, c)
		s.mu.Unlock()
		s.logEntry("warn", "BLE client disconnected")
		s.broadcastSettings()
	}()

	fmt.Fprint(w, ": connected\n\n")
	f.Flush()
	ka := time.NewTicker(15 * time.Second)
	defer ka.Stop()
	for {
		select {
		case enc := <-c.ch:
			fmt.Fprintf(w, "data: %x\n\n", enc)
			f.Flush()
		case <-ka.C:
			fmt.Fprint(w, ": keepalive\n\n")
			f.Flush()
		case <-c.closed:
			return
		case <-r.Context().Done():
			return
		case <-s.done:
			return
		}
	}
}

// handleEvents streams UI events to the browser.
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	f, ok := startSSE(w)
	if !ok {
		return
	}
	ch := make(chan sseMsg, 512)
	evs := s.dev.DumpWith(func() {
		s.mu.Lock()
		s.browsers[ch] = struct{}{}
		s.mu.Unlock()
	})
	defer func() {
		s.mu.Lock()
		if _, ok := s.browsers[ch]; ok {
			delete(s.browsers, ch)
			close(ch)
		}
		s.mu.Unlock()
	}()

	write := func(name string, data []byte) {
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, data)
	}
	for _, e := range evs {
		data, _ := json.Marshal(e.Payload)
		write(e.Name, data)
	}
	s.mu.Lock()
	set := s.set
	set.ClientConnected = len(s.clients) > 0
	s.mu.Unlock()
	data, _ := json.Marshal(set)
	write("settings", data)
	f.Flush()

	ka := time.NewTicker(15 * time.Second)
	defer ka.Stop()
	for {
		select {
		case m, ok := <-ch:
			if !ok {
				return
			}
			write(m.event, m.data)
			f.Flush()
		case <-ka.C:
			fmt.Fprint(w, ": keepalive\n\n")
			f.Flush()
		case <-r.Context().Done():
			return
		case <-s.done:
			return
		}
	}
}

type settingsPatch struct {
	LinkUp      *bool `json:"linkUp"`
	LatencyMs   *int  `json:"latencyMs"`
	DropPercent *int  `json:"dropPercent"`
	DropNext    *int  `json:"dropNext"`
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	var p settingsPatch
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&p); err != nil {
		http.Error(w, "bad JSON", http.StatusBadRequest)
		return
	}
	var kick []*bleClient
	linkMsg := ""
	s.mu.Lock()
	if p.LatencyMs != nil {
		s.set.LatencyMs = clamp(*p.LatencyMs, 0, 5000)
	}
	if p.DropPercent != nil {
		s.set.DropPercent = clamp(*p.DropPercent, 0, 100)
	}
	if p.DropNext != nil {
		s.set.DropNext = clamp(*p.DropNext, 0, 1000)
	}
	if p.LinkUp != nil && *p.LinkUp != s.set.LinkUp {
		s.set.LinkUp = *p.LinkUp
		if !s.set.LinkUp {
			linkMsg = "simulated BLE link DOWN: writes are refused and the client is disconnected"
			for c := range s.clients {
				kick = append(kick, c)
				delete(s.clients, c) // removed here so it can never be kicked (closed) twice
			}
		} else {
			linkMsg = "simulated BLE link UP: a client may connect again"
		}
	}
	s.mu.Unlock()
	for _, c := range kick {
		close(c.closed)
	}
	if linkMsg != "" {
		s.logEntry("warn", linkMsg)
	}
	s.broadcastSettings()
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	s.dev.Reset()
	w.WriteHeader(http.StatusNoContent)
}

// ListenAndServe runs the simulator until ctx is cancelled.
func (s *Server) ListenAndServe(ctx context.Context, addr string) error {
	srv := &http.Server{Addr: addr, Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		s.Close()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		return nil
	}
}
