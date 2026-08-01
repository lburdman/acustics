package oracle_test

import (
	"context"
	"errors"
	"math"
	"os"
	"testing"
	"time"

	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/modal"
	"github.com/mburdman/acustics/internal/oracle"
	"github.com/mburdman/acustics/internal/reference"
)

// requireWorker skips when Python or the worker script is absent. B6 is
// deferrable (PRD §4), so its absence must not fail the build — but a skip is
// visible in the test output, unlike a silent pass.
func requireWorker(t *testing.T) oracle.Client {
	t.Helper()
	c := oracle.Client{Timeout: 90 * time.Second}
	if err := c.Available(); err != nil {
		t.Skipf("validation worker unavailable, skipping the external cross-check: %v", err)
	}
	return c
}

func TestScriptPathResolvesToTheInRepoWorker(t *testing.T) {
	p := oracle.ScriptPath()
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("ScriptPath() = %q, which does not exist: %v", p, err)
	}
}

func TestAvailableReportsAMissingInterpreter(t *testing.T) {
	c := oracle.Client{Python: "definitely-not-an-interpreter-9f3a"}
	err := c.Available()
	if err == nil {
		t.Fatal("a missing interpreter was reported as available")
	}
	if !errors.Is(err, oracle.ErrUnavailable) {
		t.Errorf("got %v, want it to wrap ErrUnavailable so a caller can report 'not run'", err)
	}
}

func TestAvailableReportsAMissingScript(t *testing.T) {
	c := oracle.Client{Script: "/nonexistent/worker.py"}
	if err := c.Available(); !errors.Is(err, oracle.ErrUnavailable) {
		t.Fatalf("got %v, want ErrUnavailable", err)
	}
}

// An unavailable worker must never look like a successful validation.
func TestCallOnAnUnavailableWorkerReturnsAnError(t *testing.T) {
	c := oracle.Client{Python: "definitely-not-an-interpreter-9f3a"}
	if _, err := c.Call(context.Background(), map[string]any{"op": "validate.modal"}); err == nil {
		t.Fatal("Call on an unavailable worker returned no error")
	}
}

// --- the actual cross-check ------------------------------------------------

// PRD B6: the modal frequencies are the one legitimate 1:1 comparison against
// an external oracle. This is the check the batch exists for.
func TestExternalOracleAgreesOnEveryModalFrequency(t *testing.T) {
	c := requireWorker(t)
	room := reference.Room()

	got, err := c.ValidateModal(context.Background(), room.Lx, room.Ly, room.Lz, 300, room.SpeedOfSound())
	if err != nil {
		t.Fatalf("worker call failed: %v", err)
	}
	t.Logf("external oracle: %s", got.Oracle)

	ours, err := modal.Analyze(room, modal.Options{FMaxHz: 300})
	if err != nil {
		t.Fatal(err)
	}

	if got.TotalModes != ours.Counts.Total {
		t.Fatalf("mode count: worker %d, core %d", got.TotalModes, ours.Counts.Total)
	}
	if got.Counts.Axial != ours.Counts.Axial ||
		got.Counts.Tangential != ours.Counts.Tangential ||
		got.Counts.Oblique != ours.Counts.Oblique {
		t.Fatalf("census: worker %d/%d/%d, core %d/%d/%d",
			got.Counts.Axial, got.Counts.Tangential, got.Counts.Oblique,
			ours.Counts.Axial, ours.Counts.Tangential, ours.Counts.Oblique)
	}

	// Mode for mode, in the same order. Both sides sort by frequency then by
	// indices, which is what makes zipping them well defined.
	const toleranceHz = 1e-6
	for i := range ours.Modes {
		a, b := ours.Modes[i], got.Modes[i]
		if a.NX != b.NX || a.NY != b.NY || a.NZ != b.NZ {
			t.Fatalf("mode %d: core (%d,%d,%d), worker (%d,%d,%d)",
				i, a.NX, a.NY, a.NZ, b.NX, b.NY, b.NZ)
		}
		if math.Abs(a.FreqHz-b.FreqHz) > toleranceHz {
			t.Errorf("mode %d (%d,%d,%d): core %.9f Hz, worker %.9f Hz (delta %.2e)",
				i, a.NX, a.NY, a.NZ, a.FreqHz, b.FreqHz, math.Abs(a.FreqHz-b.FreqHz))
		}
		if string(a.Type) != b.Type {
			t.Errorf("mode %d: core %s, worker %s", i, a.Type, b.Type)
		}
	}
}

func TestExternalOracleAgreesOnACube(t *testing.T) {
	c := requireWorker(t)
	got, err := c.ValidateModal(context.Background(), 4, 4, 4, 200, 343)
	if err != nil {
		t.Fatalf("worker call failed: %v", err)
	}
	ours, err := modal.Analyze(geomCube(4), modal.Options{FMaxHz: 200})
	if err != nil {
		t.Fatal(err)
	}
	if got.TotalModes != ours.Counts.Total {
		t.Fatalf("cube mode count: worker %d, core %d", got.TotalModes, ours.Counts.Total)
	}
	// Degenerate modes make this the strongest test of the shared tie-break.
	for i := range ours.Modes {
		a, b := ours.Modes[i], got.Modes[i]
		if a.NX != b.NX || a.NY != b.NY || a.NZ != b.NZ {
			t.Fatalf("cube mode %d ordering diverges: core (%d,%d,%d), worker (%d,%d,%d)",
				i, a.NX, a.NY, a.NZ, b.NX, b.NY, b.NZ)
		}
	}
}

func TestWorkerReportsWhichOracleRan(t *testing.T) {
	c := requireWorker(t)
	room := reference.Room()
	got, err := c.ValidateModal(context.Background(), room.Lx, room.Ly, room.Lz, 200, 343)
	if err != nil {
		t.Fatal(err)
	}
	if got.Oracle != "pyroomacoustics" && got.Oracle != "independent" {
		t.Fatalf("oracle = %q, want pyroomacoustics or independent", got.Oracle)
	}
}

func TestWorkerErrorsSurfaceAsTypedErrors(t *testing.T) {
	c := requireWorker(t)
	_, err := c.ValidateModal(context.Background(), 0, 2.7, 2.63, 300, 343)
	if err == nil {
		t.Fatal("a zero dimension was accepted by the worker")
	}
	var we *oracle.WorkerError
	if !errors.As(err, &we) {
		t.Fatalf("got %T (%v), want *oracle.WorkerError", err, err)
	}
	if we.Code != "INVALID_ROOM" {
		t.Errorf("code = %q, want INVALID_ROOM", we.Code)
	}
}

func TestCallRespectsContextCancellation(t *testing.T) {
	c := requireWorker(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Call(ctx, map[string]any{"op": "validate.modal",
		"room": map[string]float64{"lx": 3, "ly": 3, "lz": 3}}); err == nil {
		t.Fatal("a cancelled context did not stop the worker call")
	}
}

func geomCube(l float64) geom.Room { return geom.Room{Lx: l, Ly: l, Lz: l} }
