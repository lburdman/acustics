package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const indexHTML = "<html><body>acoustics frontend</body></html>"

// bufferLogger returns a logger whose output is captured in the buffer.
func bufferLogger() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(slog.NewTextHandler(&buf, nil)), &buf
}

func do(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func webDirWithIndex(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(indexHTML), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func assertJSON(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Errorf("Content-Type = %q, want JSON", ct)
	}
}

func TestHealthz(t *testing.T) {
	logger, _ := bufferLogger()
	rec := do(newHandler("", logger), http.MethodGet, "/healthz", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", rec.Code)
	}
}

func TestMaterialsReturnsJSON(t *testing.T) {
	logger, _ := bufferLogger()
	rec := do(newHandler("", logger), http.MethodGet, "/api/materials", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	assertJSON(t, rec)
	if !json.Valid(rec.Body.Bytes()) {
		t.Errorf("body is not valid JSON: %s", rec.Body.String())
	}
}

func TestAnalyzeMalformedBodyIsAJSONClientError(t *testing.T) {
	logger, _ := bufferLogger()
	rec := do(newHandler("", logger), http.MethodPost, "/api/analyze", `{"room": `)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400; body: %s", rec.Code, rec.Body.String())
	}
	assertJSON(t, rec)
	var body struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("error body is not JSON: %v", err)
	}
	if body.Code == "" || body.Message == "" {
		t.Errorf("error body = %+v, want a code and a message", body)
	}
}

func TestAnalyzeValidRoomReturnsJSON(t *testing.T) {
	logger, _ := bufferLogger()
	body := `{"room": {"lx": 3.0, "ly": 2.7, "lz": 2.63}}`
	rec := do(newHandler("", logger), http.MethodPost, "/api/analyze", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	assertJSON(t, rec)
	if !json.Valid(rec.Body.Bytes()) {
		t.Errorf("body is not valid JSON: %s", rec.Body.String())
	}
}

// useBufferDefaultLogger installs a default slog handler writing to a buffer
// and restores the previous default when the test ends.
func useBufferDefaultLogger(t *testing.T) *bytes.Buffer {
	t.Helper()
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })
	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	return &buf
}

func TestLogRequestsWithTheDefaultLogger(t *testing.T) {
	logs := useBufferDefaultLogger(t)
	h := newHandler("", slog.Default())

	do(h, http.MethodGet, "/api/nope", "")

	out := logs.String()
	for _, want := range []string{"msg=request", "method=GET", "path=/api/nope", "status=404"} {
		if !strings.Contains(out, want) {
			t.Errorf("log %q lacks %q", out, want)
		}
	}
}

func TestAnalyzeRejectsGET(t *testing.T) {
	logger, _ := bufferLogger()
	rec := do(newHandler("", logger), http.MethodGet, "/api/analyze", "")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status %d, want 405", rec.Code)
	}
}

// An unknown /api/ path must reach the API (404), never the static index.
func TestUnknownAPIPathIsNotServedByTheStaticHandler(t *testing.T) {
	logger, _ := bufferLogger()
	h := newHandler(webDirWithIndex(t), logger)
	rec := do(h, http.MethodGet, "/api/nope", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d, want 404", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "acoustics frontend") {
		t.Error("unknown API path was served the static index")
	}
}

func TestServesStaticFilesFromAnExistingDirectory(t *testing.T) {
	logger, logs := bufferLogger()
	h := newHandler(webDirWithIndex(t), logger)

	rec := do(h, http.MethodGet, "/", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", rec.Code)
	}
	if got := rec.Body.String(); got != indexHTML {
		t.Errorf("body = %q, want the index file", got)
	}
	if !strings.Contains(logs.String(), "serving frontend") {
		t.Errorf("log lacks the serving message: %s", logs.String())
	}

	// The API keeps working alongside the frontend.
	if rec := do(h, http.MethodGet, "/healthz", ""); rec.Code != http.StatusOK {
		t.Errorf("/healthz status %d, want 200", rec.Code)
	}
}

func TestWithoutAFrontendTheAPIIsServedAlone(t *testing.T) {
	cases := map[string]string{
		"empty":        "",
		"non-existent": filepath.Join(t.TempDir(), "missing"),
	}
	for name, dir := range cases {
		t.Run(name, func(t *testing.T) {
			logger, logs := bufferLogger()
			h := newHandler(dir, logger)

			if rec := do(h, http.MethodGet, "/", ""); rec.Code != http.StatusNotFound {
				t.Errorf("GET / status %d, want 404", rec.Code)
			}
			if rec := do(h, http.MethodGet, "/healthz", ""); rec.Code != http.StatusOK {
				t.Errorf("/healthz status %d, want 200", rec.Code)
			}
			if rec := do(h, http.MethodGet, "/api/materials", ""); rec.Code != http.StatusOK {
				t.Errorf("/api/materials status %d, want 200", rec.Code)
			}

			absent := strings.Contains(logs.String(), "no frontend directory")
			if name == "non-existent" && !absent {
				t.Errorf("log lacks the API-only message: %s", logs.String())
			}
			if name == "empty" && (absent || strings.Contains(logs.String(), "serving frontend")) {
				t.Errorf("empty webDir should log nothing about the frontend: %s", logs.String())
			}
		})
	}
}

func TestLogRequestsRecordsTheWrittenStatus(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		want    string
	}{
		{"explicit status", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusTeapot)
		}, "status=418"},
		{"implicit 200 via Write", func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("ok"))
		}, "status=200"},
		{"implicit 200 with no write", func(w http.ResponseWriter, r *http.Request) {}, "status=200"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger, logs := bufferLogger()
			rec := do(logRequests(tt.handler, logger), http.MethodPost, "/some/path", "")

			out := logs.String()
			for _, want := range []string{"msg=request", "method=POST", "path=/some/path", tt.want, "duration="} {
				if !strings.Contains(out, want) {
					t.Errorf("log %q lacks %q", out, want)
				}
			}
			// The recorder must pass the status through unchanged.
			if tt.want == "status=418" && rec.Code != http.StatusTeapot {
				t.Errorf("response status %d, want 418", rec.Code)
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

// testDeadline bounds every wait on the server so a hang fails the test
// instead of blocking it.
const testDeadline = 10 * time.Second

// startServer runs the server on an ephemeral port in the background. It
// returns the bound address, a cancel function and a channel that receives
// run's exit code.
func startServer(t *testing.T, args []string, stderr *syncBuffer) (addr string, cancel context.CancelFunc, done <-chan int) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	addrCh := make(chan string, 1)
	codeCh := make(chan int, 1)
	go func() {
		codeCh <- runServer(ctx, args, stderr, func(a net.Addr) { addrCh <- a.String() })
	}()
	select {
	case addr = <-addrCh:
	case code := <-codeCh:
		t.Fatalf("server exited early with code %d: %s", code, stderr)
	case <-time.After(testDeadline):
		t.Fatal("timed out waiting for the server to listen")
	}
	return addr, cancel, codeCh
}

// syncBuffer is a bytes.Buffer safe for the server goroutine to write while
// the test reads it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// waitExit waits for run to return and yields its exit code.
func waitExit(t *testing.T, done <-chan int) int {
	t.Helper()
	select {
	case code := <-done:
		return code
	case <-time.After(testDeadline):
		t.Fatal("timed out waiting for run to return")
		return -1
	}
}

// getEventually polls url until it answers, since the accept loop may start a
// moment after the listener is open.
func getEventually(t *testing.T, url string) (int, string) {
	t.Helper()
	deadline := time.Now().Add(testDeadline)
	for {
		ctx, cancel := context.WithDeadline(context.Background(), deadline)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			cancel()
			t.Fatalf("building request for %s: %v", url, err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			body, rerr := io.ReadAll(resp.Body)
			resp.Body.Close()
			cancel()
			if rerr != nil {
				t.Fatalf("reading body of GET %s: %v", url, rerr)
			}
			return resp.StatusCode, string(body)
		}
		cancel()
		if time.Now().After(deadline) {
			t.Fatalf("GET %s: %v", url, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A server on an ephemeral port answers /healthz and the frontend, then exits
// 0 once its context is cancelled.
func TestRunServesAndShutsDownGracefully(t *testing.T) {
	var stderr syncBuffer
	addr, cancel, done := startServer(t, []string{"-addr", "127.0.0.1:0", "-web", webDirWithIndex(t)}, &stderr)

	if status, _ := getEventually(t, "http://"+addr+"/healthz"); status != http.StatusOK {
		t.Errorf("/healthz status = %d, want 200", status)
	}
	if status, body := getEventually(t, "http://"+addr+"/"); status != http.StatusOK || !strings.Contains(body, "acoustics frontend") {
		t.Errorf("/ = %d %q, want the index page", status, body)
	}

	cancel()
	if code := waitExit(t, done); code != 0 {
		t.Errorf("exit code = %d, want 0; stderr: %s", code, &stderr)
	}
	if !strings.Contains(stderr.String(), "shutting down") {
		t.Errorf("stderr lacks the shutdown log: %s", &stderr)
	}
	// The listener must be closed after shutdown.
	if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
		c.Close()
		t.Errorf("server still accepts connections after shutdown")
	}
}

// run, the entry point main calls, behaves the same without the hook.
func TestRunReturnsZeroWhenContextAlreadyCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var stderr syncBuffer
	if code := run(ctx, []string{"-addr", "127.0.0.1:0", "-web", ""}, &stderr); code != 0 {
		t.Errorf("exit code = %d, want 0; stderr: %s", code, &stderr)
	}
}

func TestRunAddressInUseReturnsOne(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	var stderr syncBuffer
	code := run(context.Background(), []string{"-addr", ln.Addr().String(), "-web", ""}, &stderr)
	if code != 1 {
		t.Errorf("exit code = %d, want 1; stderr: %s", code, &stderr)
	}
	if !strings.Contains(stderr.String(), "server stopped") {
		t.Errorf("stderr lacks the failure log: %s", &stderr)
	}
}

func TestRunBadFlagReturnsTwo(t *testing.T) {
	for _, args := range [][]string{
		{"-nope"},
		{"-addr"},
	} {
		var stderr syncBuffer
		if code := run(context.Background(), args, &stderr); code != 2 {
			t.Errorf("run(%v) = %d, want 2", args, code)
		}
		if stderr.String() == "" {
			t.Errorf("run(%v) wrote no diagnostic", args)
		}
	}
}

func TestRunHelpReturnsZeroAndPrintsUsage(t *testing.T) {
	var stderr syncBuffer
	if code := run(context.Background(), []string{"-h"}, &stderr); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	for _, want := range []string{"-addr", ":8080", "listen address", "-web", "directory of static frontend files"} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("usage lacks %q: %s", want, &stderr)
		}
	}
}
