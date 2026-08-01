package golden_test

import (
	"path/filepath"
	"testing"

	"github.com/mburdman/acustics/internal/golden"
)

type toleranceProbe struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
}

func TestLoadReadsAFixtureFromTestdataGolden(t *testing.T) {
	var got toleranceProbe
	golden.Load(t, "loader_probe.json", &got)
	if got.Name != "probe" {
		t.Errorf("Name = %q, want %q", got.Name, "probe")
	}
	if got.Value != 42.5 {
		t.Errorf("Value = %v, want 42.5", got.Value)
	}
}

func TestLoadFailsLoudlyOnMissingFixture(t *testing.T) {
	// A silently-skipped golden is worse than no golden at all, so a missing
	// fixture must be a hard failure. We assert via the error-returning form.
	if _, err := golden.ReadFile("definitely_not_here.json"); err == nil {
		t.Fatal("ReadFile on a missing fixture returned nil error")
	}
}

func TestLoadFailsOnMalformedJSON(t *testing.T) {
	var got toleranceProbe
	if err := golden.Unmarshal("loader_probe_malformed.json", &got); err == nil {
		t.Fatal("Unmarshal on malformed JSON returned nil error")
	}
}

func TestDirPointsAtTestdataGolden(t *testing.T) {
	dir := golden.Dir()
	if filepath.Base(dir) != "golden" || filepath.Base(filepath.Dir(dir)) != "testdata" {
		t.Fatalf("Dir() = %q, want a path ending in testdata/golden", dir)
	}
}
