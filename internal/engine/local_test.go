package engine_test

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/mburdman/acustics/internal/compare"
	"github.com/mburdman/acustics/internal/engine"
	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/golden"
	"github.com/mburdman/acustics/internal/material"
	"github.com/mburdman/acustics/internal/modal"
	"github.com/mburdman/acustics/internal/octave"
	"github.com/mburdman/acustics/internal/reference"
	"github.com/mburdman/acustics/internal/stats"
)

func refRequest() engine.AnalysisRequest {
	return engine.AnalysisRequest{
		Room:      reference.Room(),
		Apertures: reference.Apertures(),
		Plan:      reference.Untreated(),
	}
}

// The interface is the point of the package, so assert that Local satisfies it.
var _ engine.CalcEngine = engine.NewLocal()

func TestAnalyzeReproducesTheB2AndB4Goldens(t *testing.T) {
	got, err := engine.NewLocal().Analyze(context.Background(), refRequest())
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}

	if math.Abs(got.RTMid.Eyring-2.785486) > 1e-5 {
		t.Errorf("RT_mid Eyring = %v, want 2.785486", got.RTMid.Eyring)
	}
	if math.Abs(got.RT60.Eyring[octave.B125]-2.476025) > 1e-5 {
		t.Errorf("RT60[125] Eyring = %v, want 2.476025", got.RT60.Eyring[octave.B125])
	}
	if got.ModeCounts.Total != 92 {
		t.Errorf("total modes = %d, want 92", got.ModeCounts.Total)
	}
	if got.ModeCounts.Axial != 13 || got.ModeCounts.Tangential != 42 || got.ModeCounts.Oblique != 37 {
		t.Errorf("mode census = %+v, want 13/42/37", got.ModeCounts)
	}
	if math.Abs(got.VolumeM3-21.303) > 1e-9 {
		t.Errorf("V = %v, want 21.303", got.VolumeM3)
	}
	if got.CatalogVersion != material.CatalogVersion {
		t.Errorf("CatalogVersion = %q, want %q", got.CatalogVersion, material.CatalogVersion)
	}
}

// The Schroeder frequency is where the two regimes meet, so the engine must
// feed the statistical RT_mid into the modal side. Computing them in isolation
// and leaving it at zero would silently drop the only legitimate coupling.
func TestAnalyzeDerivesSchroederFromTheComputedRTMid(t *testing.T) {
	got, err := engine.NewLocal().Analyze(context.Background(), refRequest())
	if err != nil {
		t.Fatal(err)
	}
	want := modal.SchroederHz(got.RTMid.Eyring, got.VolumeM3)
	if math.Abs(got.SchroederHz-want) > 1e-9 {
		t.Fatalf("SchroederHz = %v, want %v (2000*sqrt(RT_mid/V) with the Eyring RT_mid)",
			got.SchroederHz, want)
	}
	// The PRD B4 golden is 722 Hz +/-2% at RT_mid = 2.78. The engine feeds it
	// the exact computed RT_mid (2.785486) rather than the rounded figure, so
	// the result is 723.2 Hz — still inside the golden's band.
	if err := golden.RelPct(2).Check(722, got.SchroederHz); err != nil {
		t.Errorf("Schroeder against the PRD B4 golden: %v", err)
	}
}

func TestAnalyzeHonoursFMax(t *testing.T) {
	req := refRequest()
	req.FMaxHz = 120
	got, err := engine.NewLocal().Analyze(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if got.FMaxHz != 120 {
		t.Errorf("FMaxHz = %v, want 120", got.FMaxHz)
	}
	for _, m := range got.Modes {
		if m.FreqHz > 120 {
			t.Fatalf("mode at %v Hz exceeds fMax 120", m.FreqHz)
		}
	}
}

func TestAnalyzePropagatesTypedErrors(t *testing.T) {
	req := refRequest()
	req.Room.Lx = 0
	_, err := engine.NewLocal().Analyze(context.Background(), req)
	var de *geom.DimensionError
	if !errors.As(err, &de) {
		t.Fatalf("got %T (%v), want *geom.DimensionError to survive the seam", err, err)
	}
}

func TestAnalyzeRespectsACancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := engine.NewLocal().Analyze(ctx, refRequest())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
}

func TestAnalyzeAcceptsACatalogOverride(t *testing.T) {
	req := refRequest()
	req.CatalogRaw = []byte(`{"version":"site","materials":[
	  {"id":"concrete_painted","name":"Measured plaster","alpha":[0.5,0.5,0.5,0.5,0.5,0.5]}]}`)

	got, err := engine.NewLocal().Analyze(context.Background(), req)
	if err != nil {
		t.Fatalf("Analyze with override: %v", err)
	}
	if got.CatalogVersion != "site" {
		t.Errorf("CatalogVersion = %q, want %q", got.CatalogVersion, "site")
	}
	// Far more absorption than the pinned catalog, so a far shorter decay.
	if got.RTMid.Eyring > 0.5 {
		t.Errorf("RT_mid = %v; the override did not take effect", got.RTMid.Eyring)
	}
	// And the pinned seed is untouched for the next caller.
	seed, _ := material.Catalog().Get("concrete_painted")
	if seed.Alpha[octave.B125] != 0.01 {
		t.Fatalf("the pinned catalog leaked an override: alpha125 = %v", seed.Alpha[octave.B125])
	}
}

func TestAnalyzeRejectsAMalformedCatalogOverride(t *testing.T) {
	req := refRequest()
	req.CatalogRaw = []byte(`{"version":"site","materials":[{"id":"x","name":"x","alpha":[9,9,9,9,9,9]}]}`)
	if _, err := engine.NewLocal().Analyze(context.Background(), req); err == nil {
		t.Fatal("an out-of-range alpha was accepted")
	}
}

func TestCompareReturnsATableThatMatchesAnalyze(t *testing.T) {
	got, err := engine.NewLocal().Compare(context.Background(), engine.CompareRequest{
		Room:      reference.Room(),
		Apertures: reference.Apertures(),
		Scenarios: []compare.Scenario{
			{Name: "untreated", Plan: reference.Untreated()},
			{Name: "optimal", Plan: reference.Optimal()},
		},
	})
	if err != nil {
		t.Fatalf("Compare: %v", err)
	}
	if len(got.Table.Rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(got.Table.Rows))
	}

	analysis, err := engine.NewLocal().Analyze(context.Background(), refRequest())
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(got.Table.Rows[0].EyringMid-analysis.RTMid.Eyring) > 1e-12 {
		t.Errorf("compare says %v and analyze says %v for the same scenario",
			got.Table.Rows[0].EyringMid, analysis.RTMid.Eyring)
	}
}

func TestCompareReportsWhichScenarioFailed(t *testing.T) {
	_, err := engine.NewLocal().Compare(context.Background(), engine.CompareRequest{
		Room:      reference.Room(),
		Apertures: reference.Apertures(),
		Scenarios: []compare.Scenario{{Name: "bad", Plan: stats.Plan{
			Assignments: []stats.Assignment{{Surface: geom.Floor, MaterialID: "nope"}},
		}}},
	})
	var se *compare.ScenarioError
	if !errors.As(err, &se) {
		t.Fatalf("got %T (%v), want *compare.ScenarioError", err, err)
	}
}

func TestModeFieldReturnsTheGrid(t *testing.T) {
	got, err := engine.NewLocal().ModeField(context.Background(), engine.ModeFieldRequest{
		Room:  reference.Room(),
		Field: modal.FieldRequest{NX: 1, PlaneZM: modal.Plane(0), GridW: 16, GridH: 16},
	})
	if err != nil {
		t.Fatalf("ModeField: %v", err)
	}
	if got.Field.GridW != 16 || got.Field.GridH != 16 {
		t.Errorf("grid is %dx%d, want 16x16", got.Field.GridW, got.Field.GridH)
	}
	if math.Abs(math.Abs(got.Field.Values[0][0])-1) > 1e-12 {
		t.Error("wall sample is not an antinode")
	}
}

func TestMaterialsReturnsThePinnedCatalog(t *testing.T) {
	got, err := engine.NewLocal().Materials(context.Background())
	if err != nil {
		t.Fatalf("Materials: %v", err)
	}
	if got.Version != material.CatalogVersion {
		t.Errorf("Version = %q, want %q", got.Version, material.CatalogVersion)
	}
	if len(got.Materials) != 46 {
		t.Errorf("got %d materials, want 46", len(got.Materials))
	}
	for _, m := range got.Materials {
		if m.ID == "" || m.Name == "" {
			t.Errorf("material %+v is missing an id or name", m)
		}
	}
}

// A room whose apertures do not fit must fail at the seam, not produce a
// silently wrong geometry.
func TestApertureValidationHappensBehindTheSeam(t *testing.T) {
	req := refRequest()
	req.Apertures = []geom.Aperture{
		{Kind: geom.WindowKind, WidthM: 10, HeightM: 10, OnWall: geom.WallB},
	}
	_, err := engine.NewLocal().Analyze(context.Background(), req)
	var oe *geom.ApertureOverflowError
	if !errors.As(err, &oe) {
		t.Fatalf("got %T (%v), want *geom.ApertureOverflowError", err, err)
	}
}
