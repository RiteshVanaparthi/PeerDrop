// Package httpserver exposes the Day 1 signaling HTTP surface: liveness,
// readiness and an explicit not-implemented response for the future WebSocket
// endpoint. Session runtime code intentionally does not live here yet.
package httpserver

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/RiteshVanaparthi/PeerDrop/services/signaling/internal/config"
)

const (
	contentTypeJSON = "application/json; charset=utf-8"
	fallbackJSON    = `{"error":{"code":"INTERNAL_ERROR","message":"The server could not encode a response."}}` + "\n"
)

type healthResponse struct {
	Status  string `json:"status"`
	Service string `json:"service"`
}

type readinessResponse struct {
	Status  string            `json:"status"`
	Service string            `json:"service"`
	Checks  map[string]string `json:"checks"`
}

type errorEnvelope struct {
	Error apiError `json:"error"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Server owns the HTTP server, its validated configuration and the draining
// flag consulted by /readyz during graceful shutdown.
type Server struct {
	cfg        config.Config
	logger     *slog.Logger
	draining   atomic.Bool
	httpServer *http.Server
}

// New builds a signaling HTTP server. Call Serve with a listener and Shutdown
// to drain gracefully.
func New(cfg config.Config, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	server := &Server{
		cfg:    cfg,
		logger: logger,
	}
	server.httpServer = &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           server.middleware(server.routes()),
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
		MaxHeaderBytes:    cfg.MaxHeaderBytes,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}
	return server
}

// Handler returns the fully wrapped HTTP handler, primarily for tests.
func (s *Server) Handler() http.Handler {
	return s.httpServer.Handler
}

// Serve accepts connections on listener until Shutdown or failure.
func (s *Server) Serve(listener net.Listener) error {
	return s.httpServer.Serve(listener)
}

// Shutdown marks readiness as draining and then performs a graceful HTTP
// shutdown bounded by ctx.
func (s *Server) Shutdown(ctx context.Context) error {
	s.draining.Store(true)
	return s.httpServer.Shutdown(ctx)
}

// Close immediately stops the listener and active connections. It is used only
// when graceful shutdown exceeds its deadline.
func (s *Server) Close() error {
	return s.httpServer.Close()
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.allowGet(s.handleHealth))
	mux.HandleFunc("/readyz", s.allowGet(s.handleReadiness))
	mux.HandleFunc("/ws", s.allowGet(s.handleWebSocket))
	mux.HandleFunc("/", s.handleNotFound)
	return mux
}

func (s *Server) allowGet(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			s.writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "This endpoint does not support that HTTP method.")
			return
		}
		next(w, r)
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	s.writeJSON(w, http.StatusOK, healthResponse{
		Status:  "ok",
		Service: config.ServiceName,
	})
}

func (s *Server) handleReadiness(w http.ResponseWriter, _ *http.Request) {
	if s.draining.Load() {
		s.writeJSON(w, http.StatusServiceUnavailable, readinessResponse{
			Status:  "not_ready",
			Service: config.ServiceName,
			Checks:  map[string]string{"signaling": "draining"},
		})
		return
	}
	s.writeJSON(w, http.StatusOK, readinessResponse{
		Status:  "ready",
		Service: config.ServiceName,
		Checks:  map[string]string{"signaling": "ok"},
	})
}

// handleWebSocket enforces the configured browser origin policy and rejects
// query strings before reporting that the session runtime is not part of this
// foundation build.
func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	if !s.originAllowed(r) {
		s.writeError(w, http.StatusForbidden, "ORIGIN_NOT_ALLOWED", "This origin is not allowed to open a signaling connection.")
		return
	}
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		s.writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "Query strings are not permitted on the signaling endpoint.")
		return
	}
	s.writeError(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "Signaling sessions are not enabled in this foundation build.")
}

func (s *Server) originAllowed(r *http.Request) bool {
	origins := r.Header.Values("Origin")
	if len(origins) != 1 {
		return false
	}
	return s.cfg.IsOriginAllowed(origins[0])
}

func (s *Server) handleNotFound(w http.ResponseWriter, _ *http.Request) {
	s.writeError(w, http.StatusNotFound, "NOT_FOUND", "No such endpoint.")
}

func (s *Server) writeError(w http.ResponseWriter, status int, code, message string) {
	s.writeJSON(w, status, errorEnvelope{Error: apiError{Code: code, Message: message}})
}

func (s *Server) writeJSON(w http.ResponseWriter, status int, body any) {
	payload, err := json.Marshal(body)
	if err != nil {
		s.logger.Error("failed to encode JSON response", "http.status", status)
		w.Header().Set("Content-Type", contentTypeJSON)
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, fallbackJSON)
		return
	}
	w.Header().Set("Content-Type", contentTypeJSON)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(append(payload, '\n'))
}

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		setSecurityHeaders(w.Header())
		recorder := &responseRecorder{ResponseWriter: w}
		next.ServeHTTP(recorder, r)
		if recorder.status == 0 {
			recorder.status = http.StatusOK
		}

		route := routeLabel(r.URL.Path)
		if (route == "/healthz" || route == "/readyz") && recorder.status < http.StatusBadRequest {
			return
		}

		attributes := []any{
			"http.method", r.Method,
			"http.route", route,
			"http.status", recorder.status,
			"http.response_bytes", recorder.bytes,
			"http.duration_ms", float64(time.Since(started).Microseconds()) / 1000,
			"client.ip", clientIP(r.RemoteAddr),
		}
		switch {
		case recorder.status >= http.StatusInternalServerError:
			s.logger.Error("http request failed", attributes...)
		case recorder.status >= http.StatusBadRequest:
			s.logger.Warn("http request rejected", attributes...)
		default:
			s.logger.Info("http request completed", attributes...)
		}
	})
}

func setSecurityHeaders(header http.Header) {
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("X-Frame-Options", "DENY")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	header.Set("Cross-Origin-Resource-Policy", "same-origin")
}

// routeLabel maps requests to a fixed vocabulary so arbitrary client paths can
// never end up in logs.
func routeLabel(path string) string {
	switch path {
	case "/healthz":
		return "/healthz"
	case "/readyz":
		return "/readyz"
	case "/ws":
		return "/ws"
	default:
		return "unmatched"
	}
}

func clientIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err == nil && host != "" {
		return host
	}
	if remoteAddr == "" {
		return "unknown"
	}
	return remoteAddr
}

type responseRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (r *responseRecorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *responseRecorder) Write(body []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	written, err := r.ResponseWriter.Write(body)
	r.bytes += written
	return written, err
}

func (r *responseRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

func (r *responseRecorder) Flush() {
	if flusher, ok := r.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (r *responseRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := r.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, http.ErrNotSupported
	}
	return hijacker.Hijack()
}

var _ http.Hijacker = (*responseRecorder)(nil)
