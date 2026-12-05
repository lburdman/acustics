package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const indexBody = "<html>index-page-marker</html>"

// discardLogger returns a logger whose output is thrown away.
func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// writeWebDir creates a temp web directory with an index.html and, under
// api/, a file that the static server would serve if /api/ requests ever
// reached it.
func writeWebDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(indexBody), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "api"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "api", "nope"), []byte("static-shadow"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestNewHandlerHealthz(t *testing.T) {
	h := newHandler("", discardLogger())
	rec := get(t, h, "/healthz")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz = %d, want 200", rec.Code)
	}
}

func TestNewHandlerAPIRoute(t *testing.T) {
	// A web dir is present so that a mis-routed request would hit the static
	// server instead.
	h := newHandler(writeWebDir(t), discardLogger())

	rec := get(t, h, "/api/materials")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/materials = %d, want 200; body %q", rec.Code, rec.Body.String())
	}
	var body struct {
		Materials []json.RawMessage `json:"materials"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("materials response is not JSON: %v; body %q", err, rec.Body.String())
	}
	if len(body.Materials) == 0 {
		t.Error("materials response lists no materials")
	}
}

func TestNewHandlerUnknownAPIPathIsAnAPIError(t *testing.T) {
	h := newHandler(writeWebDir(t), discardLogger())

	// /api/nope exists as a file in the web dir; getting 404 and not its
	// content shows the request went to the API, not the static server.
	rec := get(t, h, "/api/nope")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /api/nope = %d, want 404", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "static-shadow") {
		t.Error("unknown /api/ path was served by the static file server")
	}

	// A known path with the wrong verb is also the API's answer (405).
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/materials", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("DELETE /api/materials = %d, want 405", rec.Code)
	}
}

func TestNewHandlerStatic(t *testing.T) {
	tests := []struct {
		name     string
		webDir   func(t *testing.T) string
		wantCode int
		wantBody string
	}{
		{"existing dir", writeWebDir, http.StatusOK, indexBody},
		{"empty dir name", func(*testing.T) string { return "" }, http.StatusNotFound, ""},
		{"missing dir", func(t *testing.T) string { return filepath.Join(t.TempDir(), "absent") }, http.StatusNotFound, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHandler(tt.webDir(t), discardLogger())

			rec := get(t, h, "/")
			if rec.Code != tt.wantCode {
				t.Fatalf("GET / = %d, want %d", rec.Code, tt.wantCode)
			}
			if tt.wantBody != "" && !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("GET / body = %q, want it to contain %q", rec.Body.String(), tt.wantBody)
			}

			if rec := get(t, h, "/healthz"); rec.Code != http.StatusOK {
				t.Errorf("GET /healthz = %d, want 200", rec.Code)
			}
		})
	}
}

func TestNewHandlerLogsFrontendChoice(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))

	dir := writeWebDir(t)
	newHandler(dir, logger)
	if !strings.Contains(buf.String(), "serving frontend") {
		t.Errorf("log for existing dir = %q, want %q", buf.String(), "serving frontend")
	}

	buf.Reset()
	newHandler(filepath.Join(dir, "absent"), logger)
	if !strings.Contains(buf.String(), "no frontend directory") {
		t.Errorf("log for missing dir = %q, want %q", buf.String(), "no frontend directory")
	}
}

func TestLogRequestsRecordsStatus(t *testing.T) {
	tests := []struct {
		name    string
		inner   http.HandlerFunc
		wantLog string
	}{
		{
			"default 200 when WriteHeader is never called",
			func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) },
			"status=200",
		},
		{
			"explicit non-200",
			func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTeapot) },
			"status=418",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			logger := slog.New(slog.NewTextHandler(&buf, nil))

			rec := httptest.NewRecorder()
			logRequests(tt.inner, logger).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/some/path", nil))

			out := buf.String()
			for _, want := range []string{tt.wantLog, "method=POST", "path=/some/path", "duration="} {
				if !strings.Contains(out, want) {
					t.Errorf("log %q does not contain %q", out, want)
				}
			}
		})
	}
}

func TestStatusRecorderForwardsWriteHeader(t *testing.T) {
	under := httptest.NewRecorder()
	rec := &statusRecorder{ResponseWriter: under, status: http.StatusOK}

	rec.WriteHeader(http.StatusNotFound)

	if rec.status != http.StatusNotFound {
		t.Errorf("recorded status = %d, want 404", rec.status)
	}
	if under.Code != http.StatusNotFound {
		t.Errorf("wrapped writer status = %d, want 404", under.Code)
	}
}
