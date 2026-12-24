// Package server exposes the device-facing HTTP API: POST /warmup and a
// small GET /health. It has no authentication by product decision; instead it
// only accepts requests whose source address is private, loopback, link-local,
// or CGNAT. The device and the Windows machine are expected to be on the same
// LAN.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"quota-cli-server/internal/logging"
	"quota-cli-server/internal/warmup"
)

const (
	maxWarmupBodyBytes   = 4 << 10
	defaultWarmupTimeout = 180 * time.Second
)

// Warmer is satisfied by *warmup.Engine and by test doubles.
type Warmer interface {
	Warm(ctx context.Context, target string) error
}

// Options configures a Server.
type Options struct {
	Warmer        Warmer
	Logger        *logging.Logger
	WarmupTimeout time.Duration // sizes the HTTP read/write/idle timeouts
}

// Server is the HTTP handler plus its listener lifecycle.
type Server struct {
	warmer Warmer
	logger *logging.Logger

	rootCtx context.Context
	cancel  context.CancelFunc

	mu      sync.Mutex
	running map[string]bool

	httpServer *http.Server
}

// New builds a Server. The HTTP handler is immediately usable through
// Handler(), and Serve() starts an already-created listener.
func New(opts Options) (*Server, error) {
	if opts.Warmer == nil {
		return nil, errors.New("server: a warmer is required")
	}
	timeout := opts.WarmupTimeout
	if timeout <= 0 {
		timeout = defaultWarmupTimeout
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Server{
		warmer:  opts.Warmer,
		logger:  opts.Logger,
		rootCtx: ctx,
		cancel:  cancel,
		running: make(map[string]bool),
	}
	// The device waits up to roughly 210 seconds (the default command timeout
	// plus margin). No server read/write/idle timeout may fire first. The
	// read body is small and read before the command starts, but keeping one
	// margin value for all of them avoids surprising cancellation.
	ioTimeout := timeout + 30*time.Second
	s.httpServer = &http.Server{
		Handler:           s,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       ioTimeout,
		WriteTimeout:      ioTimeout,
		IdleTimeout:       ioTimeout,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          log.New(httpLogWriter{logger: opts.Logger}, "", 0),
	}
	return s, nil
}

// Handler returns the HTTP handler (the Server itself).
func (s *Server) Handler() http.Handler { return s }

// Serve runs the HTTP server on ln until Shutdown/Close.
func (s *Server) Serve(ln net.Listener) error { return s.httpServer.Serve(ln) }

// Shutdown stops accepting connections, cancels in-flight warm-ups, and waits
// for handlers to finish or for ctx to expire.
func (s *Server) Shutdown(ctx context.Context) error {
	s.cancel()
	return s.httpServer.Shutdown(ctx)
}

// Close is Shutdown without waiting.
func (s *Server) Close() error {
	s.cancel()
	return s.httpServer.Close()
}

type warmupRequest struct {
	Target string `json:"target"`
	// RawMessage distinguishes an omitted field from an explicit null/""/wrong
	// type; only the omitted field may default to "7d".
	Window json.RawMessage `json:"window"`
}

// decodeWarmupRequest reads exactly one JSON object and rejects duplicate keys,
// unknown fields, wrong target type, and trailing data. encoding/json's normal
// struct decode silently lets the last duplicate win, which would hide an
// explicit null window followed by "7d".
func decodeWarmupRequest(body io.Reader) (warmupRequest, error) {
	decoder := json.NewDecoder(body)
	token, err := decoder.Token()
	if err != nil {
		return warmupRequest{}, err
	}
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		return warmupRequest{}, errors.New("request body must be a JSON object")
	}
	seen := make(map[string]bool)
	var req warmupRequest
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return warmupRequest{}, err
		}
		key, ok := keyToken.(string)
		if !ok {
			return warmupRequest{}, errors.New("invalid JSON object key")
		}
		if seen[key] {
			return warmupRequest{}, fmt.Errorf("duplicate JSON field %q", key)
		}
		seen[key] = true
		switch key {
		case "target":
			if err := decoder.Decode(&req.Target); err != nil {
				return warmupRequest{}, err
			}
		case "window":
			if err := decoder.Decode(&req.Window); err != nil {
				return warmupRequest{}, err
			}
		default:
			return warmupRequest{}, fmt.Errorf("unknown JSON field %q", key)
		}
	}
	end, err := decoder.Token()
	if err != nil {
		return warmupRequest{}, err
	}
	if delim, ok := end.(json.Delim); !ok || delim != '}' {
		return warmupRequest{}, errors.New("unterminated JSON object")
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return warmupRequest{}, errors.New("trailing data after JSON object")
		}
		return warmupRequest{}, err
	}
	return req, nil
}

type statusResponse struct {
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
	Detail string `json:"detail,omitempty"`
}

type healthResponse struct {
	OK      bool     `json:"ok"`
	Service string   `json:"service"`
	Targets []string `json:"targets"`
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !isLocalSource(r.RemoteAddr) {
		s.logger.Warnf("request rejected remote=%q path=%q reason=non-local source", logging.Sanitize(r.RemoteAddr, 64), r.URL.Path)
		writeJSON(w, http.StatusForbidden, statusResponse{OK: false, Error: "request source is not a private or loopback address"})
		return
	}
	switch r.URL.Path {
	case "/warmup":
		s.handleWarmup(w, r)
	case "/health":
		s.handleHealth(w, r)
	default:
		writeJSON(w, http.StatusNotFound, statusResponse{OK: false, Error: "not found"})
	}
}

func (s *Server) handleWarmup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSON(w, http.StatusMethodNotAllowed, statusResponse{OK: false, Error: "method not allowed; use POST"})
		return
	}
	// The device always sends JSON. Requiring it blocks cross-origin browser
	// "simple" POSTs (text/plain) from consuming quota without a CORS preflight;
	// an explicit Origin header is refused as well.
	mediaType, _, mediaErr := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaErr != nil || !strings.EqualFold(mediaType, "application/json") {
		writeJSON(w, http.StatusUnsupportedMediaType, statusResponse{OK: false, Error: "Content-Type must be application/json"})
		return
	}
	if _, present := r.Header["Origin"]; present {
		writeJSON(w, http.StatusForbidden, statusResponse{OK: false, Error: "browser origins are not accepted"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxWarmupBodyBytes)
	req, decodeErr := decodeWarmupRequest(r.Body)
	if decodeErr != nil {
		var maxErr *http.MaxBytesError
		if errors.As(decodeErr, &maxErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, statusResponse{OK: false, Error: "request body too large"})
			return
		}
		s.logger.Warnf("warmup rejected remote=%q reason=invalid JSON: %v", logging.Sanitize(r.RemoteAddr, 64), decodeErr)
		writeJSON(w, http.StatusBadRequest, statusResponse{OK: false, Error: "invalid JSON body"})
		return
	}

	window := "7d"
	if len(req.Window) > 0 {
		var explicit *string
		if err := json.Unmarshal(req.Window, &explicit); err != nil || explicit == nil {
			s.logger.Warnf("warmup rejected target=%q window=%q reason=invalid window", logging.Sanitize(req.Target, 64), logging.Sanitize(string(req.Window), 16))
			writeJSON(w, http.StatusBadRequest, statusResponse{OK: false, Error: "only window \"7d\" is supported"})
			return
		}
		window = *explicit
	}
	if window != "7d" {
		s.logger.Warnf("warmup rejected target=%q window=%q reason=unsupported window", logging.Sanitize(req.Target, 64), logging.Sanitize(window, 16))
		writeJSON(w, http.StatusBadRequest, statusResponse{OK: false, Error: "only window \"7d\" is supported"})
		return
	}

	target := req.Target
	if target == warmup.TargetClaude {
		s.logger.Warnf("warmup rejected target=claude reason=not supported in this release")
		writeJSON(w, http.StatusOK, statusResponse{OK: false, Error: "target \"claude\" is not supported by this release"})
		return
	}
	if !warmup.IsSupportedTarget(target) {
		s.logger.Warnf("warmup rejected target=%q reason=unknown target", logging.Sanitize(target, 64))
		writeJSON(w, http.StatusBadRequest, statusResponse{OK: false, Error: "unknown target"})
		return
	}

	s.mu.Lock()
	if s.running[target] {
		s.mu.Unlock()
		s.logger.Warnf("warmup rejected target=%s reason=already running", target)
		writeJSON(w, http.StatusOK, statusResponse{OK: false, Error: "target " + target + " is already running"})
		return
	}
	s.running[target] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.running, target)
		s.mu.Unlock()
	}()

	// The command is deliberately tied to the server's lifetime, not to this
	// particular HTTP request: if the device gives up waiting, the warm-up
	// still finishes (up to command_timeout_seconds) and the window still
	// starts. A server shutdown cancels it through rootCtx.
	if err := s.warmer.Warm(s.rootCtx, target); err != nil {
		public, detail := errorFields(err)
		writeJSON(w, http.StatusOK, statusResponse{OK: false, Error: public, Detail: detail})
		return
	}
	writeJSON(w, http.StatusOK, statusResponse{OK: true})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeJSON(w, http.StatusMethodNotAllowed, statusResponse{OK: false, Error: "method not allowed; use GET"})
		return
	}
	writeJSON(w, http.StatusOK, healthResponse{
		OK:      true,
		Service: "quota-cli-server",
		Targets: warmup.SupportedTargets(),
	})
}

const maxErrorDetailRunes = 500

// sanitizeErrorDetail returns a bounded, sanitized diagnostic. The bound
// includes the ellipsis, so the HTTP detail is at most maxErrorDetailRunes.
func sanitizeErrorDetail(s string) string {
	s = logging.Sanitize(s, 0)
	runes := []rune(s)
	if len(runes) > maxErrorDetailRunes {
		s = string(runes[:maxErrorDetailRunes-3]) + "..."
	}
	return s
}

// errorFields splits a warm-up failure into the short public category that
// existing callers use and a bounded, sanitized diagnostic. The diagnostic is
// allowed to include internal error text and CLI output; the server is LAN-only
// and logging.Sanitize redacts credential shapes and strips control sequences.
func errorFields(err error) (public string, detail string) {
	if err == nil {
		return "", ""
	}
	var failure *warmup.Failure
	if errors.As(err, &failure) {
		public = logging.Sanitize(failure.PublicMessage(), 500)
		if public == "" {
			public = "warmup failed"
		}
		detail = sanitizeErrorDetail(failure.Error())
		if detail == "" {
			detail = public
		}
		return public, detail
	}
	return "warmup failed", sanitizeErrorDetail(err.Error())
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	data = append(data, '\n')
	header := w.Header()
	header.Set("Content-Type", "application/json; charset=utf-8")
	header.Set("Cache-Control", "no-store")
	header.Set("X-Content-Type-Options", "nosniff")
	// The firmware speaks bare HTTP/1.1 and expects a complete body with an
	// explicit length. Setting both headers avoids chunked transfer encoding
	// and lets the device close the connection as soon as the body arrives.
	header.Set("Content-Length", strconv.Itoa(len(data)))
	header.Set("Connection", "close")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

// isLocalSource accepts loopback, RFC 1918 / IPv6 ULA private addresses,
// link-local addresses, and CGNAT (100.64.0.0/10, used by some overlays).
// Everything else is refused because the protocol has no authentication.
func isLocalSource(remoteAddr string) bool {
	host := remoteAddr
	if h, _, err := net.SplitHostPort(remoteAddr); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if i := strings.IndexByte(host, '%'); i >= 0 {
		host = host[:i]
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() {
		return true
	}
	if v4 := ip.To4(); v4 != nil && v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
		return true
	}
	return false
}

type httpLogWriter struct {
	logger *logging.Logger
}

func (w httpLogWriter) Write(p []byte) (int, error) {
	if message := strings.TrimSpace(string(p)); message != "" {
		w.logger.Warnf("http server: %s", message)
	}
	return len(p), nil
}
