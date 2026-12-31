package modal_test

import (
	"errors"
	"math"
	"testing"

	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/golden"
	"github.com/mburdman/acustics/internal/modal"
	"github.com/mburdman/acustics/internal/reference"
)

func analyze(t *testing.T, opts modal.Options) modal.Analysis {
	t.Helper()
	a, err := modal.Analyze(reference.Room(), opts)
	if err != nil {
		t.Fatalf("modal.Analyze: %v", err)
	}
	return a
}

func overlaps(t *testing.T, modes []modal.Mode, thresholdPct float64) []modal.Overlap {
	t.Helper()
	o, err := modal.FindOverlaps(modes, thresholdPct)
	if err != nil {
		t.Fatalf("modal.FindOverlaps: %v", err)
	}
	return o
}

// --- enumeration -----------------------------------------------------------

func TestModeFrequencyIsTheRectangularEigenvalueFormula(t *testing.T) {
	a := analyze(t, modal.Options{})
	r := reference.Room()
	c := r.SpeedOfSound()
	for _, m := range a.Modes {
		want := (c / 2) * math.Sqrt(
			square(float64(m.NX)/r.Lx)+square(float64(m.NY)/r.Ly)+square(float64(m.NZ)/r.Lz))
		if math.Abs(m.FreqHz-want) > 1e-9 {
			t.Fatalf("mode (%d,%d,%d): f = %v, want %v", m.NX, m.NY, m.NZ, m.FreqHz, want)
		}
	}
}

func TestTheTrivialModeIsExcluded(t *testing.T) {
	for _, m := range analyze(t, modal.Options{}).Modes {
		if m.NX == 0 && m.NY == 0 && m.NZ == 0 {
			t.Fatal("(0,0,0) is not a mode and must not be enumerated")
		}
	}
}

func TestModesAreSortedByFrequencyAndDeterministic(t *testing.T) {
	first := analyze(t, modal.Options{}).Modes
	second := analyze(t, modal.Options{}).Modes
	if len(first) != len(second) {
		t.Fatalf("enumeration is not deterministic: %d vs %d modes", len(first), len(second))
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("enumeration is not deterministic at index %d: %+v vs %+v", i, first[i], second[i])
		}
		if i > 0 && first[i].FreqHz < first[i-1].FreqHz {
			t.Fatalf("modes are not sorted ascending at index %d: %v < %v",
				i, first[i].FreqHz, first[i-1].FreqHz)
		}
	}
}

func TestNoModeExceedsFMax(t *testing.T) {
	for _, fMax := range []float64{100, 300, 500} {
		a := analyze(t, modal.Options{FMaxHz: fMax})
		for _, m := range a.Modes {
			if m.FreqHz > fMax {
				t.Errorf("fMax %v: mode (%d,%d,%d) at %v Hz exceeds the limit",
					fMax, m.NX, m.NY, m.NZ, m.FreqHz)
			}
		}
		if len(a.Modes) == 0 {
			t.Errorf("fMax %v: no modes enumerated", fMax)
		}
	}
}

// A larger ceiling must never lose a mode that a smaller one found: the
// enumeration bound has to be derived from the formula, not guessed.
func TestRaisingFMaxOnlyAddsModes(t *testing.T) {
	small := analyze(t, modal.Options{FMaxHz: 200}).Modes
	large := analyze(t, modal.Options{FMaxHz: 400}).Modes
	seen := map[[3]int]bool{}
	for _, m := range large {
		seen[[3]int{m.NX, m.NY, m.NZ}] = true
	}
	for _, m := range small {
		if !seen[[3]int{m.NX, m.NY, m.NZ}] {
			t.Errorf("mode (%d,%d,%d) at %.2f Hz was dropped when fMax rose", m.NX, m.NY, m.NZ, m.FreqHz)
		}
	}
}

func TestNonPositiveFMaxIsATypedError(t *testing.T) {
	for _, bad := range []float64{-1, math.NaN()} {
		_, err := modal.Analyze(reference.Room(), modal.Options{FMaxHz: bad})
		var oe *modal.OptionError
		if !errors.As(err, &oe) {
			t.Errorf("fMax %v: got %T (%v), want *modal.OptionError", bad, err, err)
		}
	}
}

// An enumeration too large to answer must say so. Truncating would hand back a
// mode census, a third-octave distribution and a Bonello verdict computed over
// an arbitrary subset, with nothing in the result to say it was cut short.
func TestEnumerateRefusesToProduceMoreThanMaxModes(t *testing.T) {
	// The reference room reaches ~18900 modes at 2 kHz, comfortably past the
	// limit; the enumeration stops at the first mode over it, so this is cheap.
	modes, err := modal.Enumerate(reference.Room(), 2000)
	var le *modal.LimitError
	if !errors.As(err, &le) {
		t.Fatalf("got %d modes and %T (%v), want *modal.LimitError", len(modes), err, err)
	}
	if modes != nil {
		t.Error("a rejected enumeration must not also return a partial mode list")
	}
	if le.Limit != modal.MaxModes || le.Count <= modal.MaxModes {
		t.Errorf("error reports %d modes against a limit of %d, want a count over %d",
			le.Count, le.Limit, modal.MaxModes)
	}
	// And the same room at the default ceiling stays well inside the limit.
	if _, err := modal.Enumerate(reference.Room(), modal.DefaultFMaxHz); err != nil {
		t.Fatalf("the reference room at %v Hz must still enumerate: %v", modal.DefaultFMaxHz, err)
	}
}

// The pair count grows with the square of the mode count, so MaxModes does not
// imply MaxOverlaps and the second limit has to be checked on its own.
func TestFindOverlapsRefusesToProduceMoreThanMaxOverlaps(t *testing.T) {
	// Degenerate modes at one frequency: every pair is an overlap, so n modes
	// give n(n-1)/2 pairs. 640 gives 204480, just over the limit.
	degenerate := func(n int) []modal.Mode {
		modes := make([]modal.Mode, n)
		for i := range modes {
			modes[i] = modal.Mode{NX: i, FreqHz: 100, Type: modal.Axial, EnergyWeight: 1}
		}
		return modes
	}

	over, err := modal.FindOverlaps(degenerate(640), 5)
	var le *modal.LimitError
	if !errors.As(err, &le) {
		t.Fatalf("got %d overlaps and %T (%v), want *modal.LimitError", len(over), err, err)
	}
	if over != nil {
		t.Error("a rejected search must not also return a partial overlap list")
	}
	if le.Limit != modal.MaxOverlaps || le.Count <= modal.MaxOverlaps {
		t.Errorf("error reports %d overlaps against a limit of %d, want a count over %d",
			le.Count, le.Limit, modal.MaxOverlaps)
	}
	// 100 modes give 4950 pairs, which must still come back in full.
	if got := overlaps(t, degenerate(100), 5); len(got) != 100*99/2 {
		t.Errorf("got %d overlaps, want %d", len(got), 100*99/2)
	}
}

// The limits exist to refuse requests nobody can read, not to shrink the modal
// regime. ADR 0002 places that regime below the Schröder frequency, and the PRD
// quotes 722 Hz for the untreated reference room (§B4) — the highest frequency
// at which asking for this room's modes is still a fair question. The census
// there is 998 modes and 62842 pairs, so a cap set much below MaxOverlaps would
// refuse it. This guards the limits from being tightened into the physics.
func TestTheReferenceRoomStillAnalysesAtItsSchroederFrequency(t *testing.T) {
	a, err := modal.Analyze(reference.Room(), modal.Options{FMaxHz: 722})
	if err != nil {
		t.Fatalf("the reference room at its untreated Schröder frequency must "+
			"analyse, but the input limits refused it: %v", err)
	}
	if a.Counts.Total < 900 {
		t.Errorf("total modes = %d, want the full census (~998), not a truncated one",
			a.Counts.Total)
	}
}

// modal is a library and the API is only one of its callers, so the float-to-int
// conversion is guarded here rather than left to the caller's own ceiling.
// Without the guard the cast wraps to the most negative int, every loop runs
// zero times, and the room reports no modes at all — an empty answer to a
// question that has none.
func TestEnumerateRejectsAnFMaxTooLargeToIndex(t *testing.T) {
	modes, err := modal.Enumerate(reference.Room(), 1e300)
	var oe *modal.OptionError
	if !errors.As(err, &oe) {
		t.Fatalf("got %d modes and %T (%v), want *modal.OptionError", len(modes), err, err)
	}
	if len(modes) != 0 {
		t.Errorf("got %d modes alongside the error", len(modes))
	}
}

func TestInvalidRoomIsRejected(t *testing.T) {
	_, err := modal.Analyze(geom.Room{Lx: 0, Ly: 2, Lz: 2}, modal.Options{})
	if err == nil {
		t.Fatal("a zero dimension was accepted")
	}
}

// --- classification --------------------------------------------------------

func TestClassificationFollowsTheNonZeroIndexCount(t *testing.T) {
	cases := []struct {
		nx, ny, nz int
		want       modal.Type
		weight     float64
	}{
		{1, 0, 0, modal.Axial, 1.0},
		{0, 3, 0, modal.Axial, 1.0},
		{0, 0, 2, modal.Axial, 1.0},
		{1, 1, 0, modal.Tangential, 0.5},
		{2, 0, 1, modal.Tangential, 0.5},
		{1, 1, 1, modal.Oblique, 0.25},
		{3, 2, 1, modal.Oblique, 0.25},
	}
	for _, c := range cases {
		gotType, gotWeight := modal.Classify(c.nx, c.ny, c.nz)
		if gotType != c.want {
			t.Errorf("(%d,%d,%d) classified %s, want %s", c.nx, c.ny, c.nz, gotType, c.want)
		}
		if gotWeight != c.weight {
			t.Errorf("(%d,%d,%d) weight %v, want %v", c.nx, c.ny, c.nz, gotWeight, c.weight)
		}
	}
}

func TestEveryEnumeratedModeCarriesItsTypeAndWeight(t *testing.T) {
	for _, m := range analyze(t, modal.Options{}).Modes {
		wantType, wantWeight := modal.Classify(m.NX, m.NY, m.NZ)
		if m.Type != wantType || m.EnergyWeight != wantWeight {
			t.Fatalf("mode (%d,%d,%d): got (%s, %v), want (%s, %v)",
				m.NX, m.NY, m.NZ, m.Type, m.EnergyWeight, wantType, wantWeight)
		}
	}
}

func TestCountsAgreeWithTheModeList(t *testing.T) {
	a := analyze(t, modal.Options{})
	var ax, tan, obl int
	for _, m := range a.Modes {
		switch m.Type {
		case modal.Axial:
			ax++
		case modal.Tangential:
			tan++
		case modal.Oblique:
			obl++
		}
	}
	if a.Counts.Axial != ax || a.Counts.Tangential != tan || a.Counts.Oblique != obl {
		t.Errorf("counts %+v disagree with the list (%d/%d/%d)", a.Counts, ax, tan, obl)
	}
	if a.Counts.Total != len(a.Modes) {
		t.Errorf("Total = %d, want %d", a.Counts.Total, len(a.Modes))
	}
}

// PRD 6 modal sanity: in a cube of side L, the axial modes fall exactly at
// n·c/(2L), and all three axes coincide.
func TestCubeAxialModesAreAtNCOverTwoL(t *testing.T) {
	const L = 4.0
	a, err := modal.Analyze(geom.Room{Lx: L, Ly: L, Lz: L}, modal.Options{FMaxHz: 200})
	if err != nil {
		t.Fatal(err)
	}
	c := geom.Room{Lx: L, Ly: L, Lz: L}.SpeedOfSound()
	found := map[int]int{}
	for _, m := range a.Modes {
		if m.Type != modal.Axial {
			continue
		}
		n := m.NX + m.NY + m.NZ
		want := float64(n) * c / (2 * L)
		if math.Abs(m.FreqHz-want) > 1e-9 {
			t.Errorf("cube axial n=%d at %v Hz, want %v", n, m.FreqHz, want)
		}
		found[n]++
	}
	// Each axial order appears once per axis.
	for n, count := range found {
		if count != 3 {
			t.Errorf("cube axial order %d appears %d times, want 3 (one per axis)", n, count)
		}
	}
}

// --- Schroeder -------------------------------------------------------------

func TestSchroederFormula(t *testing.T) {
	// f_s = 2000 * sqrt(RT_mid / V)
	got := modal.SchroederHz(0.40, 21.303)
	want := 2000 * math.Sqrt(0.40/21.303)
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("SchroederHz = %v, want %v", got, want)
	}
}

func TestSchroederIsZeroWhenInputsAreUnusable(t *testing.T) {
	for _, c := range []struct{ rt, v float64 }{{0, 21.3}, {0.4, 0}, {-1, 21.3}, {math.NaN(), 21.3}} {
		if got := modal.SchroederHz(c.rt, c.v); got != 0 {
			t.Errorf("SchroederHz(%v, %v) = %v, want 0 for an unusable input", c.rt, c.v, got)
		}
	}
}

func TestAnalysisReportsSchroederOnlyWhenGivenAnRTMid(t *testing.T) {
	without := analyze(t, modal.Options{})
	if without.SchroederHz != 0 {
		t.Errorf("SchroederHz = %v with no RT_mid supplied, want 0", without.SchroederHz)
	}
	with := analyze(t, modal.Options{RTMid: 2.78})
	if with.SchroederHz <= 0 {
		t.Errorf("SchroederHz = %v with RT_mid 2.78, want a positive frequency", with.SchroederHz)
	}
}

// --- overlaps --------------------------------------------------------------

func TestOverlapDeltaIsRelativeToTheLowerFrequency(t *testing.T) {
	modes := []modal.Mode{
		{NX: 0, NY: 1, NZ: 0, FreqHz: 100, Type: modal.Axial, EnergyWeight: 1},
		{NX: 0, NY: 0, NZ: 1, FreqHz: 103, Type: modal.Axial, EnergyWeight: 1},
	}
	got := overlaps(t, modes, 5)
	if len(got) != 1 {
		t.Fatalf("got %d overlaps, want 1", len(got))
	}
	if math.Abs(got[0].DeltaPct-3.0) > 1e-9 {
		t.Fatalf("DeltaPct = %v, want 3.0 (3 Hz over the lower 100 Hz)", got[0].DeltaPct)
	}
	if got[0].A.FreqHz > got[0].B.FreqHz {
		t.Error("the overlap pair must be ordered low frequency first")
	}
}

func TestOverlapsRespectTheThreshold(t *testing.T) {
	modes := []modal.Mode{
		{FreqHz: 100}, {FreqHz: 104}, {FreqHz: 130},
	}
	if got := overlaps(t, modes, 5); len(got) != 1 {
		t.Errorf("threshold 5%%: got %d overlaps, want 1", len(got))
	}
	if got := overlaps(t, modes, 2); len(got) != 0 {
		t.Errorf("threshold 2%%: got %d overlaps, want 0", len(got))
	}
	if got := overlaps(t, modes, 40); len(got) != 3 {
		t.Errorf("threshold 40%%: got %d overlaps, want all 3 pairs", len(got))
	}
}

func TestOverlapsAreReportedOncePerPair(t *testing.T) {
	modes := []modal.Mode{{FreqHz: 100}, {FreqHz: 101}, {FreqHz: 102}}
	got := overlaps(t, modes, 10)
	if len(got) != 3 { // (0,1), (0,2), (1,2) — each once
		t.Fatalf("got %d overlaps, want 3 unordered pairs", len(got))
	}
	seen := map[[2]float64]bool{}
	for _, o := range got {
		key := [2]float64{o.A.FreqHz, o.B.FreqHz}
		if seen[key] {
			t.Errorf("pair %v reported twice", key)
		}
		seen[key] = true
	}
}

// --- room proportions ------------------------------------------------------

func TestProportionRatiosAreNormalisedToTheSmallestDimension(t *testing.T) {
	a := analyze(t, modal.Options{})
	p := a.Proportion
	if p.Ratios[0] != 1 {
		t.Errorf("Ratios[0] = %v, want 1 (normalised to the smallest dimension)", p.Ratios[0])
	}
	for i := 1; i < len(p.Ratios); i++ {
		if p.Ratios[i] < p.Ratios[i-1] {
			t.Errorf("ratios are not ascending: %v", p.Ratios)
		}
	}
	// 3.0 : 2.7 : 2.63 normalised by 2.63
	want := [3]float64{1, 2.7 / 2.63, 3.0 / 2.63}
	for i := range want {
		if math.Abs(p.Ratios[i]-want[i]) > 1e-9 {
			t.Errorf("Ratios[%d] = %v, want %v", i, p.Ratios[i], want[i])
		}
	}
}

// The reference room is nearly cubic (1 : 1.027 : 1.141), which is exactly the
// shape Bolt's criterion exists to reject: its axial modes pile up instead of
// spreading out.
func TestNearCubicRoomFailsBolt(t *testing.T) {
	if analyze(t, modal.Options{}).Proportion.BoltOK {
		t.Fatal("the near-cubic reference room must not pass the Bolt check")
	}
}

func TestAWellProportionedRoomPassesBolt(t *testing.T) {
	// Louden's optimal ratio 1 : 1.4 : 1.9, a textbook interior point.
	a, err := modal.Analyze(geom.Room{Lx: 1.9 * 2.5, Ly: 1.4 * 2.5, Lz: 2.5}, modal.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !a.Proportion.BoltOK {
		t.Fatalf("the 1:1.4:1.9 ratio must pass Bolt, got ratios %v", a.Proportion.Ratios)
	}
}

func TestACubeFailsBothProportionCriteria(t *testing.T) {
	a, err := modal.Analyze(geom.Room{Lx: 3, Ly: 3, Lz: 3}, modal.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if a.Proportion.BoltOK {
		t.Error("a cube must fail Bolt")
	}
	if a.Proportion.BonelloOK {
		t.Error("a cube must fail Bonello: every axial order is triply degenerate")
	}
}

func TestBonelloReportsItsPerThirdOctaveCounts(t *testing.T) {
	a := analyze(t, modal.Options{})
	if len(a.Proportion.ThirdOctaveCounts) == 0 {
		t.Fatal("Bonello must expose the per-third-octave counts it judged")
	}
	total := 0
	for _, b := range a.Proportion.ThirdOctaveCounts {
		if b.Count < 0 {
			t.Errorf("negative count in band %v Hz", b.CenterHz)
		}
		total += b.Count
	}
	if total != len(a.Modes) {
		t.Errorf("third-octave counts sum to %d, want every one of the %d modes", total, len(a.Modes))
	}
}

// The 315 Hz band spans about 280.6 to 353.6 Hz, so at the default ceiling of
// 300 Hz only part of it is enumerated. Its count is low because of the ceiling,
// not because of the room. In this room that band holds the only drop.
func TestBonelloIgnoresADropInThePartialTopBand(t *testing.T) {
	a, err := modal.Analyze(geom.Room{Lx: 3.5, Ly: 3.0, Lz: 2.5}, modal.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !a.Proportion.BonelloOK {
		t.Errorf("Bonello failed on a band the ceiling cut short: %+v", a.Proportion.ThirdOctaveCounts)
	}

	// Only the verdict leaves the partial band out; the census still lists it.
	want := []int{1, 2, 2, 3, 7, 12, 22, 42, 18}
	got := a.Proportion.ThirdOctaveCounts
	if len(got) != len(want) {
		t.Fatalf("got %d bands, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i].Count != want[i] {
			t.Errorf("band %.1f Hz holds %d modes, want %d", got[i].CenterHz, got[i].Count, want[i])
		}
	}
}

// The reference room holds 3 modes around 63 Hz and 2 around 80 Hz. Both bands
// lie well below the ceiling, so that drop belongs to the room.
func TestBonelloFailsOnADropBetweenCompleteBands(t *testing.T) {
	p := analyze(t, modal.Options{}).Proportion
	if len(p.ThirdOctaveCounts) < 2 || p.ThirdOctaveCounts[0].Count != 3 || p.ThirdOctaveCounts[1].Count != 2 {
		t.Fatalf("want 3 then 2 modes in the two lowest bands, got %+v", p.ThirdOctaveCounts)
	}
	if p.BonelloOK {
		t.Error("Bonello must fail on a drop between two complete bands")
	}
}

// modesAt builds a mode list from bare frequencies, which is all the Bonello
// census reads.
func modesAt(freqs ...float64) []modal.Mode {
	modes := make([]modal.Mode, len(freqs))
	for i, f := range freqs {
		modes[i] = modal.Mode{FreqHz: f}
	}
	return modes
}

// Two modes in the 100 Hz band and one in the 125 Hz band: the verdict depends
// only on whether the ceiling leaves the 125 Hz band complete.
func TestBonelloJudgesABandOnlyOnceTheCeilingReachesItsUpperEdge(t *testing.T) {
	modes := modesAt(99, 100, 125)
	// Written differently from the production arithmetic on purpose.
	edge := 1000 * math.Pow(2, -3+1.0/6)

	for _, c := range []struct {
		name    string
		ceiling float64
		want    bool
	}{
		{"on the edge", edge, false},
		{"one ulp under the edge", math.Nextafter(edge, 0), false},
		{"clearly under the edge", edge - 0.01, true},
	} {
		if got := modal.CheckProportions(reference.Room(), modes, c.ceiling).BonelloOK; got != c.want {
			t.Errorf("ceiling %s (%v Hz): BonelloOK = %v, want %v", c.name, c.ceiling, got, c.want)
		}
	}
}

// The ceiling comes from the caller. The highest mode, 125 Hz, sits below its
// band's upper edge, yet the band is complete when enumeration went to 300 Hz.
func TestBonelloDoesNotInferTheCeilingFromTheHighestMode(t *testing.T) {
	p := modal.CheckProportions(reference.Room(), modesAt(99, 100, 125), 300)
	if p.BonelloOK {
		t.Error("the 125 Hz band is complete below 300 Hz, so its drop must count")
	}
}

func TestBonelloIsFalseWhenNoCompleteBandHoldsAMode(t *testing.T) {
	// 100 Hz is the centre of its band, so a ceiling there cuts the band short.
	p := modal.CheckProportions(reference.Room(), modesAt(95, 99), 100)
	if p.BonelloOK {
		t.Error("with no complete band there is nothing to pass Bonello on")
	}
	if len(p.ThirdOctaveCounts) != 1 || p.ThirdOctaveCounts[0].Count != 2 {
		t.Errorf("the partial band must still be listed with its 2 modes, got %+v", p.ThirdOctaveCounts)
	}
}

// --- B4 goldens ------------------------------------------------------------

// PRD B4: first axials at X=57.17, Y=63.52, Z=65.21 Hz (+/-0.1 Hz);
// tangential (1,1,0)=85.46; oblique (1,1,1)=107.49; 92 modes below 300 Hz
// split 13 axial / 42 tangential / 37 oblique.
func TestGoldenB4ReferenceRoomModes(t *testing.T) {
	var want golden.ModalFixture
	golden.Load(t, "modal_reference_room.json", &want)

	a := analyze(t, modal.Options{FMaxHz: want.FMaxHz})

	if got := reference.Room().SpeedOfSound(); math.Abs(got-want.SpeedOfSound) > 1e-9 {
		t.Fatalf("speed of sound = %v, want %v: the goldens are stated at c = 343", got, want.SpeedOfSound)
	}

	if a.Counts.Total != want.TotalModes {
		t.Errorf("total modes = %d, want %d", a.Counts.Total, want.TotalModes)
	}
	if a.Counts.Axial != want.AxialModes {
		t.Errorf("axial modes = %d, want %d", a.Counts.Axial, want.AxialModes)
	}
	if a.Counts.Tangential != want.TangentialModes {
		t.Errorf("tangential modes = %d, want %d", a.Counts.Tangential, want.TangentialModes)
	}
	if a.Counts.Oblique != want.ObliqueModes {
		t.Errorf("oblique modes = %d, want %d", a.Counts.Oblique, want.ObliqueModes)
	}

	tol := golden.Abs(want.ToleranceHz)
	for i, w := range want.FirstModes {
		if i >= len(a.Modes) {
			t.Fatalf("only %d modes enumerated, expected at least %d", len(a.Modes), len(want.FirstModes))
		}
		got := a.Modes[i]
		if got.NX != w.NX || got.NY != w.NY || got.NZ != w.NZ {
			t.Errorf("mode %d is (%d,%d,%d), want (%d,%d,%d)",
				i, got.NX, got.NY, got.NZ, w.NX, w.NY, w.NZ)
		}
		if err := tol.Check(w.FreqHz, got.FreqHz); err != nil {
			t.Errorf("mode %d (%d,%d,%d): %v", i, w.NX, w.NY, w.NZ, err)
		}
		if string(got.Type) != w.Type {
			t.Errorf("mode %d is %s, want %s", i, got.Type, w.Type)
		}
	}
}

// PRD B4, the batch's own gate: "Y(63.52) and Z(65.21) are 2.7% apart -> MUST
// be flagged as a peak. If not flagged, the batch is NOT DONE."
func TestGoldenB4YAndZAxialsAreFlaggedAsAnOverlap(t *testing.T) {
	var want golden.ModalFixture
	golden.Load(t, "modal_reference_room.json", &want)

	a := analyze(t, modal.Options{FMaxHz: want.FMaxHz})

	const eps = 0.01
	var found *modal.Overlap
	for i := range a.Overlaps {
		o := a.Overlaps[i]
		if math.Abs(o.A.FreqHz-want.ExpectedOverlap.AFreqHz) < eps &&
			math.Abs(o.B.FreqHz-want.ExpectedOverlap.BFreqHz) < eps {
			found = &o
			break
		}
	}
	if found == nil {
		t.Fatalf("the Y (%.2f Hz) / Z (%.2f Hz) axial pair is NOT flagged as an overlap; "+
			"PRD B4 makes this the batch's gating check. Overlaps found: %d",
			want.ExpectedOverlap.AFreqHz, want.ExpectedOverlap.BFreqHz, len(a.Overlaps))
	}
	if err := golden.RelPct(1).Check(want.ExpectedOverlap.DeltaPct, found.DeltaPct); err != nil {
		t.Errorf("overlap separation: %v", err)
	}
	// Both members must be the axial modes they are claimed to be.
	if found.A.Type != modal.Axial || found.B.Type != modal.Axial {
		t.Errorf("the flagged pair is (%s, %s), want two axial modes", found.A.Type, found.B.Type)
	}
	if found.A.NY != 1 || found.B.NZ != 1 {
		t.Errorf("the flagged pair is (%d,%d,%d) and (%d,%d,%d), want the Y and Z first axials",
			found.A.NX, found.A.NY, found.A.NZ, found.B.NX, found.B.NY, found.B.NZ)
	}
}

// PRD B4: RT_mid 0.40 -> 274 Hz, RT_mid 2.78 -> 722 Hz, tolerance +/-2%.
func TestGoldenB4SchroederFrequencies(t *testing.T) {
	var want golden.ModalFixture
	golden.Load(t, "modal_reference_room.json", &want)

	tol := golden.RelPct(2)
	v := reference.Room().Volume()
	for _, c := range want.Schroeder {
		got := modal.SchroederHz(c.RTMid, v)
		if err := tol.Check(c.FreqHz, got); err != nil {
			t.Errorf("Schroeder at RT_mid %v: %v", c.RTMid, err)
		}
		viaAnalysis := analyze(t, modal.Options{RTMid: c.RTMid}).SchroederHz
		if math.Abs(viaAnalysis-got) > 1e-9 {
			t.Errorf("Analyze reports %v but SchroederHz reports %v", viaAnalysis, got)
		}
	}
}

func square(x float64) float64 { return x * x }
