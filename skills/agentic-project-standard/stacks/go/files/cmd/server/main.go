// Command server is the composition root: it reads configuration once, wires adapters to ports and
// runs the process. It follows the runtime contract in docs/runbooks/runtime.md:
//
//	server            serve HTTP on HOST:PORT (defaults 127.0.0.1:8080; the image sets HOST=0.0.0.0)
//	server migrate    apply schema migrations, then exit (run as its own step or Job, never at startup)
//
// /healthz answers while the process is alive; /readyz answers once it can take traffic. On SIGTERM
// it stops accepting work, drains in-flight requests and exits 0. Each request is logged as one JSON
// line with its ID (telemetry.go).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

const shutdownTimeout = 20 * time.Second // keep below the pod's terminationGracePeriodSeconds

func main() {
	logger := slog.New(contextHandler{slog.NewJSONHandler(os.Stdout, nil)})
	if err := run(os.Args[1:], logger); err != nil {
		logger.Error("exiting", "error", err)
		os.Exit(1)
	}
}

func run(args []string, logger *slog.Logger) error {
	cmd := "serve"
	if len(args) > 0 {
		cmd = args[0]
	}
	switch cmd {
	case "serve":
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
		defer stop()
		addr := net.JoinHostPort(env("HOST", "127.0.0.1"), env("PORT", "8080"))
		return serve(ctx, addr, logger)
	case "migrate":
		logger.Info("migrate: no migrations yet") // wire your migration tool here
		return nil
	default:
		return fmt.Errorf("unknown command %q (use: serve, migrate)", cmd)
	}
}

func serve(ctx context.Context, addr string, logger *slog.Logger) error {
	srv := &http.Server{
		Addr:              addr,
		Handler:           withTelemetry(routes(), logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	logger.Info("listening", "addr", addr)

	select {
	case err := <-errc:
		return fmt.Errorf("listen on %s: %w", addr, err)
	case <-ctx.Done():
	}
	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("drain: %w", err)
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}

func routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", ok) // liveness: the process is up
	mux.HandleFunc("GET /readyz", ok)  // readiness: add dependency checks (database, queue) here
	return mux
}

func ok(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok\n"))
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
