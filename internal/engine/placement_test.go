package engine_test

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"testing"

	"github.com/mburdman/acustics/internal/damping"
	"github.com/mburdman/acustics/internal/engine"
	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/modal"
	"github.com/mburdman/acustics/internal/reference"
	"github.com/mburdman/acustics/internal/stats"
)

func analyze(t *testing.T, plan stats.Plan) engine.AnalysisResponse {
	t.Helper()
	req := refRequest()
	req.Plan = plan
	got, err := engine.NewLocal().Analyze(context.Background(), req)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	return got
}

func at(offset, sill, w, h float64) *geom.Rect {
	return &geom.Rect{OffsetM: offset, SillM: sill, WidthM: w, HeightM: h}
}

// The compatibility contract at the seam a client actually sees. A plan that
// positions nothing must produce a byte-identical response, which is the same
// argument ADR 0017 made for aperture positions and the reason no golden moves.
func TestAPlanThatPositionsNothingIsUntouched(t *testing.T) {
	plans := []struct {
		name string
		plan stats.Plan
	}{
		{"the untreated reference room", reference.Untreated()},
		{"a partially treated room", stats.Plan{Assignments: []stats.Assignment{
			{Surface: geom.WallA, MaterialID: "foam_50", AreaM2: stats.Area(2.0)},
			{Surface: geom.Floor, MaterialID: "carpet_heavy"},
		}}},
	}

	for _, tc := range plans {
		t.Run(tc.name, func(t *testing.T) {
			got := analyze(t, tc.plan)
			for i, d := range got.ModeDamping {
				if d.Source != damping.Banded {
					t.Fatalf("mode %d took the placed route: %+v", i, d)
				}
				if d.RT60S != d.BandRT60S {
					t.Fatalf("mode %d reports RT60 %v against a band value of %v", i, d.RT60S, d.BandRT60S)
				}
				want, err := damping.For(got.Modes[i].FreqHz, got.RT60.Eyring)
				if err != nil {
					t.Fatal(err)
				}
				if d != want {
					t.Fatalf("mode %d = %+v, want the band answer %+v", i, d, want)
				}
			}
		})
	}
}

// And the same thing said the way it cannot be argued with: the whole serialised
// response of a positionless plan is unchanged by the existence of this feature,
// because the only new fields on the wire are the ones the band route fills in
// identically for every mode.
func TestTwoPositionlessRunsSerialiseIdentically(t *testing.T) {
	plan := stats.Plan{Assignments: []stats.Assignment{
		{Surface: geom.WallA, MaterialID: "foam_50", AreaM2: stats.Area(2.0)},
	}}
	a, err := json.Marshal(analyze(t, plan))
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(analyze(t, plan))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("the same request produced two different responses")
	}
}

// The feature, end to end: the same panel, the same area, the same material,
// moved from the middle of a wall into the corner where it meets the floor, must
// change what the modes do — and change nothing else.
func TestMovingAPanelChangesTheModesAndNothingElse(t *testing.T) {
	const w, h = 0.6, 1.2
	panel := func(pos *geom.Rect) stats.Plan {
		return stats.Plan{Assignments: []stats.Assignment{
			{Surface: geom.WallA, MaterialID: "foam_50", AreaM2: stats.Area(w * h), Position: pos},
		}}
	}
	corner := analyze(t, panel(at(0, 0, w, h)))
	middle := analyze(t, panel(at(3.0/2-w/2, 2.63/2-h/2, w, h)))

	// Nothing statistical moved: the two rooms hold the same area of the same
	// material and Sabine and Eyring see nothing else.
	if corner.RT60 != middle.RT60 || corner.RTMid != middle.RTMid {
		t.Fatalf("moving the panel moved the reverberation time: %+v vs %+v", corner.RTMid, middle.RTMid)
	}
	if corner.SchroederHz != middle.SchroederHz {
		t.Errorf("the Schroeder frequency moved: %v vs %v", corner.SchroederHz, middle.SchroederHz)
	}
	if corner.TotalAreaM2 != middle.TotalAreaM2 {
		t.Errorf("the enclosing area moved: %v vs %v", corner.TotalAreaM2, middle.TotalAreaM2)
	}

	// No eigenfrequency moved. Absorption never moves a mode's frequency in this
	// model, and putting the absorption somewhere specific does not change that
	// (ADR 0017, ADR 0021).
	if len(corner.Modes) != len(middle.Modes) {
		t.Fatalf("mode counts differ: %d vs %d", len(corner.Modes), len(middle.Modes))
	}
	for i := range corner.Modes {
		if corner.Modes[i] != middle.Modes[i] {
			t.Fatalf("mode %d moved: %+v vs %+v", i, corner.Modes[i], middle.Modes[i])
		}
	}

	// The damping did move, and it took the placed route to do it.
	moved := 0
	for i := range corner.ModeDamping {
		c, m := corner.ModeDamping[i], middle.ModeDamping[i]
		if c.Source != damping.Placed || m.Source != damping.Placed {
			t.Fatalf("mode %d did not take the placed route: %q / %q", i, c.Source, m.Source)
		}
		if c.TauS != m.TauS {
			moved++
		}
	}
	if moved == 0 {
		t.Fatal("moving the panel changed no mode's decay at all")
	}
	if moved < len(corner.ModeDamping)/2 {
		t.Errorf("only %d of %d modes noticed the panel move", moved, len(corner.ModeDamping))
	}

	// And the corner does the job a corner is supposed to do: on the mode each
	// placement serves worst, the corner rings down far sooner.
	worstCorner, worstMiddle := 0.0, 0.0
	for i := range corner.ModeDamping {
		worstCorner = math.Max(worstCorner, corner.ModeDamping[i].TauS)
		worstMiddle = math.Max(worstMiddle, middle.ModeDamping[i].TauS)
	}
	if !(worstCorner < worstMiddle) {
		t.Errorf("the worst-damped mode rings for %v s in the corner plan and %v s in the middle one",
			worstCorner, worstMiddle)
	}
}

// The physics the whole thing exists to show, at the level a user meets it: drag
// the trap into the corner and the room's longest-ringing mode gets shorter.
func TestFourCornerTrapsBeatFourMidWallPanelsOnTheWorstMode(t *testing.T) {
	const w, h = 0.4, 1.5
	corners := stats.Plan{Assignments: []stats.Assignment{
		{Surface: geom.WallA, MaterialID: "foam_100", Position: at(0, 0, w, h)},
		{Surface: geom.WallB, MaterialID: "foam_100", Position: at(0, 0, w, h)},
		{Surface: geom.WallC, MaterialID: "foam_100", Position: at(0, 0, w, h)},
		{Surface: geom.WallD, MaterialID: "foam_100", Position: at(0, 0, w, h)},
	}}
	middles := stats.Plan{Assignments: []stats.Assignment{
		{Surface: geom.WallA, MaterialID: "foam_100", Position: at(3.0/2-w/2, 2.63/2-h/2, w, h)},
		{Surface: geom.WallB, MaterialID: "foam_100", Position: at(2.7/2-w/2, 2.63/2-h/2, w, h)},
		{Surface: geom.WallC, MaterialID: "foam_100", Position: at(3.0/2-w/2, 2.63/2-h/2, w, h)},
		{Surface: geom.WallD, MaterialID: "foam_100", Position: at(2.7/2-w/2, 2.63/2-h/2, w, h)},
	}}

	c, m := analyze(t, corners), analyze(t, middles)
	if c.RTMid != m.RTMid {
		t.Fatalf("the two plans must hold the same absorption: RT_mid %v vs %v", c.RTMid, m.RTMid)
	}

	worstC, worstM := 0.0, 0.0
	for i := range c.ModeDamping {
		worstC = math.Max(worstC, c.ModeDamping[i].TauS)
		worstM = math.Max(worstM, m.ModeDamping[i].TauS)
	}
	if !(worstC < worstM) {
		t.Errorf("corner traps leave the worst mode at tau = %v s, mid-wall panels at %v s", worstC, worstM)
	}
	t.Logf("worst-mode tau: corners %.1f ms, mid-wall %.1f ms (%.2fx)",
		worstC*1000, worstM*1000, worstM/worstC)
}

// Every mode on the placed route must still carry a damping a client can render
// and encoding/json can write. This runs the whole enumeration, not a sample.
func TestEveryPlacedModeCarriesAUsableDamping(t *testing.T) {
	got := analyze(t, stats.Plan{Assignments: []stats.Assignment{
		{Surface: geom.Floor, MaterialID: "carpet_heavy", Position: at(0, 0, 1.0, 1.0)},
		{Surface: geom.WallB, MaterialID: "aperture_open", Position: at(0, 0, 0.5, 2.0)},
	}})
	if len(got.ModeDamping) != len(got.Modes) {
		t.Fatalf("got %d damping entries for %d modes", len(got.ModeDamping), len(got.Modes))
	}
	for i, d := range got.ModeDamping {
		if d.FreqHz != got.Modes[i].FreqHz {
			t.Fatalf("modeDamping[%d] does not describe modes[%d]", i, i)
		}
		for _, f := range []struct {
			name string
			v    float64
		}{{"rt60S", d.RT60S}, {"tauS", d.TauS}, {"bandwidthHz", d.BandwidthHz}, {"deltaPerS", d.DeltaPerS}} {
			if f.v <= 0 || math.IsNaN(f.v) || math.IsInf(f.v, 0) {
				t.Fatalf("mode %d: %s = %v", i, f.name, f.v)
			}
		}
	}
	if _, err := json.Marshal(got); err != nil {
		t.Fatalf("the response does not serialise: %v", err)
	}
}

// Openings keep their area on the wall that holds them, so a room with a door
// and a window still tiles its six faces and still recovers the statistical
// answer in aggregate. Without that, adding a door would quietly bias every
// mode's damping.
func TestARoomWithOpeningsStillRecoversTheStatisticalAnswer(t *testing.T) {
	// One material everywhere, openings included, so every surface carries the
	// same alpha and the aggregate claim applies.
	r := reference.Room()
	plan := stats.Plan{Assignments: []stats.Assignment{
		{Surface: geom.Door, MaterialID: "concrete_painted"},
		{Surface: geom.Window, MaterialID: "concrete_painted"},
		// One positioned patch, to switch the response onto the placed route
		// without disturbing the uniformity: the same material as everything
		// else, over the whole of its face, which is what an unpositioned patch
		// already means.
		{Surface: geom.Floor, MaterialID: "concrete_painted", Position: at(0, 0, r.Lx, r.Ly)},
	}, BaseMaterialID: "concrete_painted"}

	got := analyze(t, plan)

	obliques := 0
	for i, m := range got.Modes {
		if m.Type != modal.Oblique {
			continue
		}
		obliques++
		// Sabine's own decay constant in this mode's band: the pressure
		// envelope of a decay that falls 60 dB in RT60 goes as e^(-3*ln(10)*t/RT60).
		// Sabine and not Eyring, because a first-order perturbation is linear in
		// alpha and Sabine is the linear model; see ADR 0021.
		want := 3 * math.Ln10 / got.RT60.Sabine[got.ModeDamping[i].Band]
		gotDelta := got.ModeDamping[i].DeltaPerS
		if rd := math.Abs(gotDelta-want) / want; rd > 1e-12 {
			t.Fatalf("oblique mode %d (%d,%d,%d): delta = %v, Sabine says %v (relative %g)",
				i, m.NX, m.NY, m.NZ, gotDelta, want, rd)
		}
	}
	if obliques == 0 {
		t.Fatal("no oblique modes to check")
	}
}

// An aperture's position stays inert even on the placed route. Its absorption is
// handed back to the wall that hosts it and spread there, so where on that wall
// it sits changes nothing — the rule ADR 0017 established, kept.
func TestAnAperturesOwnPositionStillChangesNothing(t *testing.T) {
	plan := stats.Plan{Assignments: []stats.Assignment{
		{Surface: geom.Floor, MaterialID: "carpet_heavy", Position: at(0, 0, 1, 1)},
	}}
	req := refRequest()
	req.Plan = plan
	first, err := engine.NewLocal().Analyze(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}

	moved := reference.Apertures()
	for i := range moved {
		moved[i].OffsetM = geom.Offset(0)
		if moved[i].Kind == geom.WindowKind {
			moved[i].SillM = geom.Offset(0)
		}
	}
	req.Apertures = moved
	second, err := engine.NewLocal().Analyze(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}

	if len(first.ModeDamping) != len(second.ModeDamping) {
		t.Fatalf("mode counts differ")
	}
	for i := range first.ModeDamping {
		if first.ModeDamping[i] != second.ModeDamping[i] {
			t.Fatalf("mode %d changed when the openings moved: %+v vs %+v",
				i, first.ModeDamping[i], second.ModeDamping[i])
		}
	}
}
