// Command server exposes the acoustics core over HTTP.
//
// It serves the API under /api and, when a web directory is present, the
// minimal frontend at /.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mburdman/acustics/internal/api"
	"github.com/mburdman/acustics/internal/engine"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	webDir := flag.String("web", "web", "directory of static frontend files; empty disables it")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	slog.SetDefault(logger)

	mux := http.NewServeMux()
	mux.Handle("/api/", api.NewServer(engine.NewLocal()))
	mux.Handle("/healthz", api.NewServer(engine.NewLocal()))

	if *webDir != "" {
		if _, err := os.Stat(*webDir); err == nil {
			mux.Handle("/", http.FileServer(http.Dir(*webDir)))
			logger.Info("serving frontend", "dir", *webDir)
		} else {
			logger.Info("no frontend directory; serving the API only", "dir", *webDir)
		}
	}

	srv := &http.Server{
		Addr:    *addr,
		Handler: logRequests(mux),

		// Without these, a slow or stalled client holds a connection open
		// indefinitely. They are generous for a computation measured in
		// microseconds.
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// Shut down on SIGINT/SIGTERM so in-flight requests finish.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Info("listening", "addr", *addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server stopped", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		os.Exit(1)
	}
}

// logRequests records method, path, status and duration for each request.
func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		slog.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration", time.Since(start))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}
