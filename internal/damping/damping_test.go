package damping_test

import (
	"errors"
	"math"
	"testing"

	"github.com/mburdman/acustics/internal/damping"
	"github.com/mburdman/acustics/internal/octave"
)

// The two figures the whole feature rests on, at the two RT60 values the PRD
// reference room actually produces. If either drifts, every animation built on
// them is showing the wrong physics.
func TestTauAndBandwidthAtKnownReverberationTimes(t *testing.T) {
	cases := []struct {
		name          string
		rt60S         float64
		wantTauS      float64
		wantBandwidth float64
	}{
		{"the reference room untreated (B2)", 2.785486, 0.201620200, 0.789808314},
		{"the reference room optimally treated (B2)", 0.448027, 0.032429276, 4.910418345},
		// A round number, to make the formulas readable independently of the
		// goldens: tau = 1/(6*ln 10), deltaF = 2.2.
		{"one second", 1.0, 1 / (6 * math.Ln10), 2.2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := damping.Tau(c.rt60S); math.Abs(got-c.wantTauS) > 1e-6 {
				t.Errorf("Tau(%v) = %v, want %v", c.rt60S, got, c.wantTauS)
			}
			if got := damping.Bandwidth(c.rt60S); math.Abs(got-c.wantBandwidth) > 1e-6 {
				t.Errorf("Bandwidth(%v) = %v, want %v", c.rt60S, got, c.wantBandwidth)
			}
		})
	}
}

// Tau and Bandwidth are two statements of one damping, so they must satisfy
// deltaF = 1/(2*pi*tau). They are computed independently, so this catches a
// change to either constant that the fixed values above would not explain.
func TestTauAndBandwidthAreTheSameDampingTwice(t *testing.T) {
	for _, rt60 := range []float64{0.2, 0.448027, 1.0, 2.785486, 6.0} {
		want := 1 / (2 * math.Pi * damping.Tau(rt60))
		got := damping.Bandwidth(rt60)
		// The relation is exact for 3*ln(10)/pi = 2.198807; the package uses the
		// conventional 2.2, which is 0.054% high.
		if math.Abs(got-want)/want > 1e-3 {
			t.Errorf("RT60 = %v: Bandwidth = %v but 1/(2*pi*Tau) = %v", rt60, got, want)
		}
	}
}

// More absorption means a shorter ring and a wider peak. This is the property
// the visualisation exists to show, so it is asserted as a property rather than
// left implied by the two fixed cases above.
func TestATreatedRoomDecaysFasterAndRingsWider(t *testing.T) {
	bare, err := damping.For(120, octave.Uniform(2.785486))
	if err != nil {
		t.Fatal(err)
	}
	treated, err := damping.For(120, octave.Uniform(0.448027))
	if err != nil {
		t.Fatal(err)
	}
	if !(treated.TauS < bare.TauS) {
		t.Errorf("treated tau %v is not shorter than bare tau %v", treated.TauS, bare.TauS)
	}
	if !(treated.BandwidthHz > bare.BandwidthHz) {
		t.Errorf("treated bandwidth %v is not wider than bare bandwidth %v",
			treated.BandwidthHz, bare.BandwidthHz)
	}
	// Both figures are linear in RT60, so the ratio is the RT60 ratio: about 6x.
	if ratio := bare.TauS / treated.TauS; math.Abs(ratio-6.217) > 0.01 {
		t.Errorf("tau ratio = %v, want ~6.22 (the RT60 ratio)", ratio)
	}
}

// Octave edges run f/sqrt(2) to f*sqrt(2), so the 125 Hz band covers 88.4 to
// 176.8 Hz and the grid as a whole covers 88.4 to 5656.9 Hz.
func TestBandSelectionFollowsTheOctaveEdges(t *testing.T) {
	cases := []struct {
		name        string
		freqHz      float64
		wantBand    octave.Band
		wantClamped bool
	}{
		{"the reference room's first axial mode", 57.1667, octave.B125, true},
		{"just below the 125 band's lower edge", 88.0, octave.B125, true},
		{"just inside the 125 band's lower edge", 88.5, octave.B125, false},
		{"a band centre", 125, octave.B125, false},
		{"just below the 125/250 boundary", 176.0, octave.B125, false},
		{"just above the 125/250 boundary", 177.0, octave.B250, false},
		{"a mid-band mode", 400, octave.B500, false},
		{"the top band's centre", 4000, octave.B4k, false},
		{"just inside the top band's upper edge", 5650, octave.B4k, false},
		{"above the grid entirely", 8000, octave.B4k, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b, clamped := damping.BandFor(c.freqHz)
			if b != c.wantBand {
				t.Errorf("BandFor(%v) = %s, want %s", c.freqHz, b, c.wantBand)
			}
			if clamped != c.wantClamped {
				t.Errorf("BandFor(%v) clamped = %v, want %v", c.freqHz, clamped, c.wantClamped)
			}
		})
	}
}

// The sub-125 Hz case is the common one for a small room, not an edge case, so
// the marker has to be set for the reference room's very first mode.
func TestTheFirstAxialModeIsMarkedBelowTheCatalogsLowestBand(t *testing.T) {
	// The B4 golden: the reference room's lowest mode, c/(2*Lx) = 343/6.
	const firstAxialHz = 57.166666666666664

	rt60 := octave.Values{2.476025, 2.6, 2.7, 2.8, 2.9, 3.0}
	got, err := damping.For(firstAxialHz, rt60)
	if err != nil {
		t.Fatalf("For(%v): %v", firstAxialHz, err)
	}
	if !got.OutOfBandRange {
		t.Error("a 57.17 Hz mode is an octave below the 125 Hz band and must be marked as clamped")
	}
	if got.Band != octave.B125 {
		t.Errorf("Band = %s, want %s", got.Band, octave.B125)
	}
	if got.BandHz != 125 {
		t.Errorf("BandHz = %v, want 125", got.BandHz)
	}
	if got.RT60S != rt60[octave.B125] {
		t.Errorf("RT60S = %v, want the 125 Hz band's %v", got.RT60S, rt60[octave.B125])
	}
	if got.FreqHz != firstAxialHz {
		t.Errorf("FreqHz = %v, want the mode's own %v", got.FreqHz, firstAxialHz)
	}
}

// A mode inside the grid must not carry the caveat; otherwise the marker says
// nothing and a client cannot use it to qualify anything.
func TestAnInBandModeIsNotMarked(t *testing.T) {
	got, err := damping.For(500, octave.Uniform(1.0))
	if err != nil {
		t.Fatal(err)
	}
	if got.OutOfBandRange {
		t.Error("a 500 Hz mode sits squarely in the 500 Hz band and must not be marked as clamped")
	}
}

func TestForRejectsInputsThatWouldSerialiseAsNaNOrInf(t *testing.T) {
	cases := []struct {
		name   string
		freqHz float64
		rt60   octave.Values
	}{
		{"a NaN frequency", math.NaN(), octave.Uniform(1)},
		{"an infinite frequency", math.Inf(1), octave.Uniform(1)},
		{"a zero frequency", 0, octave.Uniform(1)},
		{"a negative frequency", -100, octave.Uniform(1)},
		{"a zero reverberation time", 125, octave.Uniform(0)},
		{"a negative reverberation time", 125, octave.Uniform(-1)},
		{"a NaN reverberation time", 125, octave.Uniform(math.NaN())},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := damping.For(c.freqHz, c.rt60)
			if err == nil {
				t.Fatalf("For(%v, %v) = nil error, want a typed rejection", c.freqHz, c.rt60)
			}
			var ie *damping.InputError
			if !errors.As(err, &ie) {
				t.Fatalf("got %T (%v), want *damping.InputError", err, err)
			}
		})
	}
}

// Only the band a mode lands in may affect it. A change to any other band's
// RT60 must leave the mode alone, or the band selection is not doing its job.
func TestOnlyTheModesOwnBandFeedsItsDamping(t *testing.T) {
	base := octave.Uniform(1.0)
	perturbed := base
	perturbed[octave.B4k] = 99

	before, err := damping.For(500, base)
	if err != nil {
		t.Fatal(err)
	}
	after, err := damping.For(500, perturbed)
	if err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Fatalf("a 500 Hz mode changed when the 4 kHz band did: %+v vs %+v", before, after)
	}
}
