package main

// Request telemetry, as docs/runbooks/runtime.md ("Requests") describes it: every request has an ID,
// every line logged while serving it carries that ID, and one line per request names and costs it.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"regexp"
	"time"
)

// requestIDHeader is read from the caller (a proxy or another service) and always set on the response.
const requestIDHeader = "X-Request-ID"

// An incoming ID is kept only when it is short and plain, so a caller can't inject text into the logs.
var validRequestID = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)

// healthPaths are logged at debug level: the platform probes them every few seconds.
var healthPaths = map[string]bool{"/healthz": true, "/readyz": true}

type requestIDKey struct{}

// requestID returns the ID of the request ctx belongs to, or "" outside a request.
func requestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

func newRequestID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // never fails: crypto/rand crashes the program rather than return an error
	return hex.EncodeToString(b[:])
}

// contextHandler adds request_id to every record logged with a request's context, so handlers log
// with logger.InfoContext(r.Context(), ...) and get the ID for free.
type contextHandler struct{ slog.Handler }

func (h contextHandler) Handle(ctx context.Context, r slog.Record) error {
	if id := requestID(ctx); id != "" {
		r.AddAttrs(slog.String("request_id", id))
	}
	return h.Handler.Handle(ctx, r) //nolint:wrapcheck // a log handler's error passes through unchanged
}

func (h contextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return contextHandler{h.Handler.WithAttrs(attrs)}
}

func (h contextHandler) WithGroup(name string) slog.Handler {
	return contextHandler{h.Handler.WithGroup(name)}
}

// statusRecorder remembers the status code a handler sent.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	return s.ResponseWriter.Write(b) //nolint:wrapcheck // a ResponseWriter's error passes through unchanged
}

// Unwrap lets http.ResponseController reach the real writer (flush, deadlines).
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// withTelemetry gives each request an ID and logs one line when it finishes: method, route (the
// pattern that matched, never the raw path, which can carry IDs or personal data), status and
// duration.
func withTelemetry(next http.Handler, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := r.Header.Get(requestIDHeader)
		if !validRequestID.MatchString(id) {
			id = newRequestID()
		}
		w.Header().Set(requestIDHeader, id)
		ctx := context.WithValue(r.Context(), requestIDKey{}, id)
		r = r.WithContext(ctx)
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r) // a ServeMux records the pattern it matched in r.Pattern

		status, route := rec.status, r.Pattern
		if status == 0 {
			status = http.StatusOK
		}
		if route == "" {
			route = "unmatched"
		}
		level := slog.LevelInfo
		if healthPaths[r.URL.Path] && status == http.StatusOK {
			level = slog.LevelDebug
		}
		logger.Log(ctx, level, "request",
			"method", r.Method,
			"route", route,
			"status", status,
			"duration_ms", float64(time.Since(start).Microseconds())/1000,
		)
	})
}
