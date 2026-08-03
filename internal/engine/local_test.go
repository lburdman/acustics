package engine_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"testing"

	"github.com/mburdman/acustics/internal/compare"
	"github.com/mburdman/acustics/internal/damping"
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
	  {"id":"concrete_painted","name":"Measured plaster","alpha":[0.5,0.5,0.5,0.5,0.5,0.5],
	   "category":"structural","appliesTo":"all"}]}`)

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

// --- Aperture position is presentation only --------------------------------

// The load-bearing assertion behind ADR 0017. Positioning every aperture must
// leave the *entire* analysis byte-identical apart from the placement echo
// itself — not merely close, and not merely equal in the fields this test
// thought to name.
func TestPositioningTheAperturesChangesNothingButThePlacements(t *testing.T) {
	bare := refRequest()

	positioned := refRequest()
	positioned.Apertures = reference.Apertures()
	positioned.Apertures[0].OffsetM = geom.Offset(0)   // door shoved into the corner
	positioned.Apertures[0].SillM = geom.Offset(0.6)   // and hung off the floor
	positioned.Apertures[1].OffsetM = geom.Offset(0.8) // window slid along wall B
	positioned.Apertures[1].SillM = geom.Offset(1.4)

	ctx := context.Background()
	before, err := engine.NewLocal().Analyze(ctx, bare)
	if err != nil {
		t.Fatalf("bare: %v", err)
	}
	after, err := engine.NewLocal().Analyze(ctx, positioned)
	if err != nil {
		t.Fatalf("positioned: %v", err)
	}

	// The echo is the one field that is *supposed* to move, so it is the one
	// field excluded — and it is asserted to have moved, or this test would pass
	// on an implementation that ignored position entirely.
	if before.Placements[0] == after.Placements[0] {
		t.Fatal("the placement echo did not respond to an explicit position")
	}
	before.Placements, after.Placements = nil, nil

	a, err := json.Marshal(before)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(after)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatalf("moving the apertures moved an acoustic result\n bare: %s\n moved: %s", a, b)
	}
}

func TestAnalyzeEchoesTheResolvedPlacements(t *testing.T) {
	got, err := engine.NewLocal().Analyze(context.Background(), refRequest())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Placements) != len(reference.Apertures()) {
		t.Fatalf("got %d placements, want %d", len(got.Placements), len(reference.Apertures()))
	}
	// The reference room supplies no positions, so this is the default rule
	// travelling across the seam: door centred on wall A and on the floor.
	door := got.Placements[0]
	if door.SillM != 0 || math.Abs(door.OffsetM-(3.0-0.62)/2) > 1e-9 {
		t.Errorf("door placement = %+v, want it centred on wall A at sillM 0", door)
	}
}

// --- Modal damping ----------------------------------------------------------

// Damping is the one quantity that needs both regimes, so the seam is where it
// has to be assembled. If it is not parallel to Modes a client cannot use it.
func TestAnalyzeReturnsDampingParallelToTheModes(t *testing.T) {
	got, err := engine.NewLocal().Analyze(context.Background(), refRequest())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.ModeDamping) != len(got.Modes) {
		t.Fatalf("got %d damping entries for %d modes", len(got.ModeDamping), len(got.Modes))
	}
	for i, d := range got.ModeDamping {
		if d.FreqHz != got.Modes[i].FreqHz {
			t.Fatalf("damping[%d] describes %v Hz but modes[%d] is %v Hz",
				i, d.FreqHz, i, got.Modes[i].FreqHz)
		}
	}
}

// The reference room untreated: RT60[125] = 2.476025 s, and every mode below
// 88.4 Hz borrows it.
func TestDampingOfTheFirstAxialModeCarriesTheB2Numbers(t *testing.T) {
	got, err := engine.NewLocal().Analyze(context.Background(), refRequest())
	if err != nil {
		t.Fatal(err)
	}
	first := got.ModeDamping[0]

	if math.Abs(got.Modes[0].FreqHz-57.1667) > 1e-3 {
		t.Fatalf("the first mode is at %v Hz, not the B4 golden's 57.17", got.Modes[0].FreqHz)
	}
	if !first.OutOfBandRange {
		t.Error("57.17 Hz is an octave below the 125 Hz band and must be marked out of range")
	}
	if first.Band != octave.B125 {
		t.Errorf("Band = %s, want %s", first.Band, octave.B125)
	}
	if math.Abs(first.RT60S-2.476025) > 1e-5 {
		t.Errorf("RT60S = %v, want the B2 golden's 2.476025", first.RT60S)
	}
	if math.Abs(first.TauS-damping.Tau(first.RT60S)) > 1e-12 {
		t.Errorf("TauS = %v, want %v", first.TauS, damping.Tau(first.RT60S))
	}
	if math.Abs(first.BandwidthHz-damping.Bandwidth(first.RT60S)) > 1e-12 {
		t.Errorf("BandwidthHz = %v, want %v", first.BandwidthHz, damping.Bandwidth(first.RT60S))
	}
}

// Treating the room must change the damping and nothing else about a mode. This
// is the misconception the feature exists to get right: absorption does not
// retune a room.
func TestTreatmentShortensTheDecayWithoutMovingAnyMode(t *testing.T) {
	ctx := context.Background()
	bare, err := engine.NewLocal().Analyze(ctx, refRequest())
	if err != nil {
		t.Fatal(err)
	}
	treatedReq := refRequest()
	treatedReq.Plan = reference.Optimal()
	treated, err := engine.NewLocal().Analyze(ctx, treatedReq)
	if err != nil {
		t.Fatal(err)
	}

	if len(bare.Modes) != len(treated.Modes) {
		t.Fatalf("treatment changed the mode count from %d to %d", len(bare.Modes), len(treated.Modes))
	}
	for i := range bare.Modes {
		if bare.Modes[i] != treated.Modes[i] {
			t.Fatalf("treatment moved mode %d: %+v became %+v", i, bare.Modes[i], treated.Modes[i])
		}
	}
	if bare.ModeCounts != treated.ModeCounts {
		t.Errorf("treatment changed the census from %+v to %+v", bare.ModeCounts, treated.ModeCounts)
	}

	b, tr := bare.ModeDamping[0], treated.ModeDamping[0]
	if !(tr.TauS < b.TauS) {
		t.Errorf("treated tau %v is not shorter than bare tau %v", tr.TauS, b.TauS)
	}
	if !(tr.BandwidthHz > b.BandwidthHz) {
		t.Errorf("treated bandwidth %v is not wider than bare bandwidth %v", tr.BandwidthHz, b.BandwidthHz)
	}
	// The two figures the frontend animates, at the 125 Hz band the reference
	// room's low modes all borrow.
	//
	// Note how much smaller the improvement is here than in RT_mid: 2.785 s to
	// 0.448 s is a factor of 6.2, but at 125 Hz it is 2.476 s to 2.033 s, a
	// factor of 1.2. Carpet, thin panels and a curtain barely touch the bottom
	// octave. A visualisation driven by RT_mid would show the low modes stopping
	// dead; driven per band, it shows them still ringing, which is what the room
	// actually does.
	if math.Abs(b.TauS-0.179228) > 1e-5 {
		t.Errorf("bare tau = %v s, want 0.179228 (RT60[125] = 2.476025 s)", b.TauS)
	}
	if math.Abs(tr.TauS-0.147154) > 1e-5 {
		t.Errorf("treated tau = %v s, want 0.147154 (RT60[125] = 2.03293 s)", tr.TauS)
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
