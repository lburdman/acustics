// Command server exposes the acoustics core over HTTP.
//
// It serves the API under /api and, when a web directory is present, the
// minimal frontend at /.
package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mburdman/acustics/internal/api"
	"github.com/mburdman/acustics/internal/engine"
)

func main() {
	// Shut down on SIGINT/SIGTERM so in-flight requests finish.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stderr)
	stop()
	os.Exit(code)
}

// run parses args, serves until ctx is cancelled and then shuts down
// gracefully. It returns the process exit code: 0 after a clean shutdown or
// -h, 1 if listening, serving or shutting down fails, 2 on a flag error.
func run(ctx context.Context, args []string, stderr io.Writer) int {
	return runServer(ctx, args, stderr, nil)
}

// runServer is run with a hook: when non-nil, ready is called with the bound
// listen address once the listener is open.
func runServer(ctx context.Context, args []string, stderr io.Writer, ready func(net.Addr)) int {
	fs := flag.NewFlagSet("server", flag.ContinueOnError)
	fs.SetOutput(stderr)
	addr := fs.String("addr", ":8080", "listen address")
	webDir := fs.String("web", "web", "directory of static frontend files; empty disables it")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	logger := slog.New(slog.NewTextHandler(stderr, nil))
	slog.SetDefault(logger)

	srv := &http.Server{
		Addr:    *addr,
		Handler: newHandler(*webDir, logger),

		// Without these, a slow or stalled client holds a connection open
		// indefinitely. They are generous for a computation measured in
		// microseconds.
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// http.Server.ListenAndServe treats an empty address as ":http"; keep that.
	listenAddr := srv.Addr
	if listenAddr == "" {
		listenAddr = ":http"
	}
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		logger.Error("server stopped", "error", err)
		return 1
	}

	logger.Info("listening", "addr", ln.Addr().String())
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()
	if ready != nil {
		ready(ln.Addr())
	}

	select {
	case err := <-serveErr:
		// Serve only returns before Shutdown on a real failure.
		logger.Error("server stopped", "error", err)
		return 1
	case <-ctx.Done():
	}
	logger.Info("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		return 1
	}
	// Serve closes the listener before it returns, even when Shutdown ran
	// first; wait for it so run does not return with the socket still open.
	if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server stopped", "error", err)
		return 1
	}
	return 0
}

// newHandler assembles the server's handler: the API under /api/ and /healthz,
// the static frontend at / when webDir is non-empty and exists, all wrapped in
// request logging.
func newHandler(webDir string, logger *slog.Logger) http.Handler {
	apiServer := api.NewServer(engine.NewLocal())

	mux := http.NewServeMux()
	mux.Handle("/api/", apiServer)
	mux.Handle("/healthz", apiServer)

	if webDir != "" {
		if _, err := os.Stat(webDir); err == nil {
			mux.Handle("/", http.FileServer(http.Dir(webDir)))
			logger.Info("serving frontend", "dir", webDir)
		} else {
			logger.Info("no frontend directory; serving the API only", "dir", webDir)
		}
	}

	return logRequests(mux, logger)
}

// logRequests records method, path, status and duration for each request.
func logRequests(next http.Handler, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		logger.Info("request",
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
