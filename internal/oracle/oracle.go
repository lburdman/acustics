// Package oracle consults the external Python validation worker.
//
// It exists to answer one question: does a second, independent implementation
// agree with ours about the room's eigenmodes? That comparison is legitimate
// because the eigenfrequencies of a rigid-walled rectangular room have a single
// closed-form answer (ADR 0006).
//
// It does NOT compare reverberation times. The worker can report an RT60, and
// this package will carry it through, but it is labelled an order-of-magnitude
// reference and never gates anything: a statistical RT60 and an image-source
// RT60 are different models of a different idealisation.
//
// Every failure mode here — no Python, no worker script, a worker that errors —
// is reported as "not run", never as a pass. A validation step that silently
// succeeds when it did not execute is worse than no validation at all.
package oracle

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// DefaultTimeout bounds one worker invocation.
const DefaultTimeout = 60 * time.Second

// Client invokes the worker as a subprocess.
//
// The transport is stdin/stdout because it is the cheapest thing that needs no
// running service. Nothing in the contract assumes it: the same envelopes work
// over a socket or an HTTP POST (see py-worker/CONTRACT.md).
type Client struct {
	// Python is the interpreter to run. Empty means "python3".
	Python string
	// Script is the path of worker.py. Empty means the in-repo copy.
	Script string
	// Timeout bounds one invocation. Zero means DefaultTimeout.
	Timeout time.Duration
}

// ErrUnavailable reports that the worker could not be run at all.
var ErrUnavailable = errors.New("validation worker unavailable")

// Response is the worker's reply envelope.
type Response struct {
	Op        string          `json:"op"`
	RequestID string          `json:"requestId"`
	Worker    WorkerInfo      `json:"worker"`
	Result    json.RawMessage `json:"result"`
	Error     *WorkerError    `json:"error"`
}

// WorkerInfo identifies the worker and, critically, which oracle actually ran.
type WorkerInfo struct {
	Name    string `json:"name"`
	Version int    `json:"version"`

	// Oracle is what actually produced THIS response: "pyroomacoustics" or
	// "independent". It decides how much the comparison is worth and is always
	// reported rather than inferred from what happens to be installed.
	Oracle string `json:"oracle"`

	// OracleAvailable is what could have been used. It differs from Oracle on
	// purpose: pyroomacoustics has no eigenmode API, so a modal census is
	// computed independently even when the library is installed. Collapsing the
	// two fields would attach a third-party provenance to a number no third
	// party computed.
	OracleAvailable string `json:"oracleAvailable"`
}

// WorkerError is an application-level failure from the worker.
type WorkerError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *WorkerError) Error() string { return e.Code + ": " + e.Message }

// Mode is one eigenmode as the worker reports it.
type Mode struct {
	NX     int     `json:"nx"`
	NY     int     `json:"ny"`
	NZ     int     `json:"nz"`
	FreqHz float64 `json:"freqHz"`
	Type   string  `json:"type"`
}

// ModalResult is the validate.modal payload.
type ModalResult struct {
	SpeedOfSoundMps float64 `json:"speedOfSoundMps"`
	FMaxHz          float64 `json:"fMaxHz"`
	TotalModes      int     `json:"totalModes"`
	Counts          struct {
		Axial      int `json:"axial"`
		Tangential int `json:"tangential"`
		Oblique    int `json:"oblique"`
	} `json:"counts"`
	Modes []Mode `json:"modes"`

	// Oracle is copied out of the envelope for the caller's convenience.
	Oracle string `json:"-"`
}

// ScriptPath returns the in-repo worker path, resolved from this source file so
// it does not depend on the working directory.
func ScriptPath() string {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		return filepath.Join("py-worker", "worker.py")
	}
	repoRoot := filepath.Dir(filepath.Dir(filepath.Dir(thisFile)))
	return filepath.Join(repoRoot, "py-worker", "worker.py")
}

func (c Client) python() string {
	if c.Python != "" {
		return c.Python
	}
	return "python3"
}

func (c Client) script() string {
	if c.Script != "" {
		return c.Script
	}
	return ScriptPath()
}

func (c Client) timeout() time.Duration {
	if c.Timeout != 0 {
		return c.Timeout
	}
	return DefaultTimeout
}

// Available reports whether the worker can plausibly be run: the interpreter
// resolves and the script exists. It does not execute anything.
func (c Client) Available() error {
	if _, err := exec.LookPath(c.python()); err != nil {
		return fmt.Errorf("%w: interpreter %q not found: %v", ErrUnavailable, c.python(), err)
	}
	if _, err := os.Stat(c.script()); err != nil {
		return fmt.Errorf("%w: worker script %q not found: %v", ErrUnavailable, c.script(), err)
	}
	return nil
}

// Call sends one request and decodes the reply envelope.
func (c Client) Call(ctx context.Context, req any) (*Response, error) {
	if err := c.Available(); err != nil {
		return nil, err
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("encoding worker request: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, c.timeout())
	defer cancel()

	cmd := exec.CommandContext(ctx, c.python(), c.script())
	cmd.Stdin = bytes.NewReader(body)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%w: running worker: %v (stderr: %s)",
			ErrUnavailable, err, truncate(stderr.String(), 400))
	}

	var resp Response
	if err := json.Unmarshal(stdout.Bytes(), &resp); err != nil {
		return nil, fmt.Errorf("%w: worker returned undecodable output: %v (stdout: %s)",
			ErrUnavailable, err, truncate(stdout.String(), 400))
	}
	return &resp, nil
}

// ValidateModal asks the worker to enumerate the room's eigenmodes.
func (c Client) ValidateModal(ctx context.Context, lx, ly, lz, fMaxHz, speedOfSound float64) (*ModalResult, error) {
	resp, err := c.Call(ctx, map[string]any{
		"op":              "validate.modal",
		"requestId":       "validate-modal",
		"room":            map[string]float64{"lx": lx, "ly": ly, "lz": lz},
		"fMaxHz":          fMaxHz,
		"speedOfSoundMps": speedOfSound,
	})
	if err != nil {
		return nil, err
	}
	if resp.Error != nil {
		return nil, resp.Error
	}
	var out ModalResult
	if err := json.Unmarshal(resp.Result, &out); err != nil {
		return nil, fmt.Errorf("decoding validate.modal result: %w", err)
	}
	out.Oracle = resp.Worker.Oracle
	return &out, nil
}

// StatisticalResult is the validate.statistical payload: Sabine and Eyring as
// computed by pyroomacoustics.
type StatisticalResult struct {
	Sabine    []float64 `json:"sabine"`
	Eyring    []float64 `json:"eyring"`
	SabineMid float64   `json:"sabineMid"`
	EyringMid float64   `json:"eyringMid"`

	// Comparability is "exact" for this operation: both sides evaluate the same
	// statistical model, unlike the image-source RT60 (ADR 0006).
	Comparability string `json:"comparability"`

	// SabineConstant is the worker's 24*ln(10)/c. ExpectedBiasPct is the
	// uniform offset the worker predicts between pyroomacoustics and the Go
	// core: zero, because both use that constant at full precision (ADR 0015),
	// so only float noise remains.
	SabineConstant  float64 `json:"sabineConstant"`
	ExpectedBiasPct float64 `json:"expectedBiasPct"`
	Note            string  `json:"note"`

	Oracle string `json:"-"`
}

// ValidateStatistical cross-checks Sabine and Eyring against pyroomacoustics.
//
// meanAlpha is the per-band mean absorption the Go core already resolved, so
// the worker never needs the material catalog. Values must lie strictly within
// (0, 1).
func (c Client) ValidateStatistical(ctx context.Context, lx, ly, lz, speedOfSound float64, meanAlpha []float64) (*StatisticalResult, error) {
	resp, err := c.Call(ctx, map[string]any{
		"op":              "validate.statistical",
		"requestId":       "validate-statistical",
		"room":            map[string]float64{"lx": lx, "ly": ly, "lz": lz},
		"speedOfSoundMps": speedOfSound,
		"meanAbsorption":  meanAlpha,
	})
	if err != nil {
		return nil, err
	}
	if resp.Error != nil {
		return nil, resp.Error
	}
	var out StatisticalResult
	if err := json.Unmarshal(resp.Result, &out); err != nil {
		return nil, fmt.Errorf("decoding validate.statistical result: %w", err)
	}
	out.Oracle = resp.Worker.Oracle
	return &out, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
