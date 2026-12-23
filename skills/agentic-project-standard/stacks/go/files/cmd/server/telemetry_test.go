package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// serveLogged sends one request through the telemetry middleware and returns the response and the
// JSON log lines written while serving it.
func serveLogged(t *testing.T, h http.Handler, path, requestIDIn string) (*httptest.ResponseRecorder, []map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	logger := slog.New(contextHandler{slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})})
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, http.NoBody)
	if requestIDIn != "" {
		req.Header.Set(requestIDHeader, requestIDIn)
	}
	rec := httptest.NewRecorder()
	withTelemetry(h, logger).ServeHTTP(rec, req)

	var lines []map[string]any
	for line := range strings.SplitSeq(strings.TrimSpace(buf.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("log line is not JSON: %q", line)
		}
		lines = append(lines, m)
	}
	return rec, lines
}

func TestRequestIsNamedAndCosted(t *testing.T) {
	rec, lines := serveLogged(t, routes(), "/nope?email=someone@example.com", "")
	if len(lines) != 1 {
		t.Fatalf("want one request line, got %v", lines)
	}
	got := lines[0]
	if got["msg"] != "request" || got["method"] != "GET" || got["status"] != float64(404) || got["level"] != "INFO" {
		t.Errorf("request line = %v", got)
	}
	if got["route"] != "unmatched" {
		t.Errorf("route = %v, want the matched pattern or \"unmatched\", never the raw path", got["route"])
	}
	if _, ok := got["duration_ms"].(float64); !ok {
		t.Errorf("duration_ms missing: %v", got)
	}
	if id := rec.Header().Get(requestIDHeader); len(id) != 32 || got["request_id"] != id {
		t.Errorf("response ID %q, logged ID %v: want the same new 32-hex ID", id, got["request_id"])
	}
}

func TestHealthProbesLogAtDebug(t *testing.T) {
	_, lines := serveLogged(t, routes(), "/healthz", "")
	if len(lines) != 1 || lines[0]["level"] != "DEBUG" || lines[0]["route"] != "GET /healthz" {
		t.Errorf("health probe line = %v, want one DEBUG line with route \"GET /healthz\"", lines)
	}
}

func TestRequestIDFromTheCallerIsKeptWhenValid(t *testing.T) {
	rec, _ := serveLogged(t, routes(), "/healthz", "edge-7f3a.1")
	if got := rec.Header().Get(requestIDHeader); got != "edge-7f3a.1" {
		t.Errorf("response ID = %q, want the caller's", got)
	}
	for _, bad := range []string{"has space", "new\nline", strings.Repeat("a", 129)} {
		rec, _ := serveLogged(t, routes(), "/healthz", bad)
		if got := rec.Header().Get(requestIDHeader); got == bad || len(got) != 32 {
			t.Errorf("caller ID %q: response ID = %q, want a fresh one", bad, got)
		}
	}
}

func TestLinesLoggedInAHandlerCarryTheRequestID(t *testing.T) {
	mux := http.NewServeMux()
	var logger *slog.Logger
	mux.HandleFunc("GET /work", func(w http.ResponseWriter, r *http.Request) {
		logger.InfoContext(r.Context(), "working")
		w.WriteHeader(http.StatusAccepted)
	})
	var buf bytes.Buffer
	logger = slog.New(contextHandler{slog.NewJSONHandler(&buf, nil)})
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/work", http.NoBody)
	req.Header.Set(requestIDHeader, "abc")
	withTelemetry(mux, logger).ServeHTTP(httptest.NewRecorder(), req)

	out := buf.String()
	if strings.Count(out, `"request_id":"abc"`) != 2 || !strings.Contains(out, `"route":"GET /work"`) ||
		!strings.Contains(out, `"status":202`) {
		t.Errorf("want the handler's line and the request line, both with request_id; got\n%s", out)
	}
}
