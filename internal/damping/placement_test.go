package damping_test

import (
	"errors"
	"math"
	"testing"

	"github.com/mburdman/acustics/internal/damping"
	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/modal"
	"github.com/mburdman/acustics/internal/octave"
)

// The PRD reference room, which every golden figure in this project is stated
// against.
var reference = geom.Room{Lx: 3.0, Ly: 2.7, Lz: 2.63}

// faces lists the six structural surfaces, in canonical order.
var faces = []geom.SurfaceID{
	geom.Floor, geom.Ceiling, geom.WallA, geom.WallB, geom.WallC, geom.WallD,
}

// uniformly returns a distribution with alpha spread evenly over every surface,
// each patch claiming the whole of its face and positioning nothing. This is the
// room the statistical model describes, stated in modal terms.
func uniformly(t *testing.T, r geom.Room, alpha float64) damping.Distribution {
	t.Helper()
	patches := make([]damping.Patch, 0, len(faces))
	for _, id := range faces {
		f, err := r.Frame(id)
		if err != nil {
			t.Fatalf("Frame(%s): %v", id, err)
		}
		patches = append(patches, damping.Patch{Surface: id, AreaM2: f.AreaM2(), Alpha: alpha})
	}
	d, err := damping.NewDistribution(r, patches)
	if err != nil {
		t.Fatalf("NewDistribution: %v", err)
	}
	return d
}

// placedOn returns a distribution holding one fully absorbing patch at a stated
// rectangle. Alpha is 1 so the numbers below are the geometry and nothing else.
func placedOn(t *testing.T, r geom.Room, id geom.SurfaceID, rect geom.Rect) damping.Distribution {
	t.Helper()
	d, err := damping.NewDistribution(r, []damping.Patch{{
		Surface: id, AreaM2: rect.AreaM2(), Alpha: 1, Position: &rect,
	}})
	if err != nil {
		t.Fatalf("NewDistribution: %v", err)
	}
	return d
}

func delta(t *testing.T, d damping.Distribution, nx, ny, nz int) float64 {
	t.Helper()
	v, err := d.Delta(nx, ny, nz)
	if err != nil {
		t.Fatalf("Delta(%d,%d,%d): %v", nx, ny, nz, err)
	}
	return v
}

// sabineDelta is the statistical decay constant of the pressure envelope,
// 3*ln(10)/RT60, written out in terms of the absorption rather than the
// reverberation time: RT60 = 24*ln(10)*V/(c*S*alpha), so
// delta = c*S*alpha/(8*V). It is the figure every modal result below is measured
// against, and it is deliberately derived here from the Sabine formula rather
// than borrowed from the code under test.
func sabineDelta(r geom.Room, alpha float64) float64 {
	s := 2 * (r.Lx*r.Ly + r.Ly*r.Lz + r.Lz*r.Lx)
	return r.SpeedOfSound() * s * alpha / (8 * r.Volume())
}

func relDiff(got, want float64) float64 { return math.Abs(got-want) / math.Abs(want) }

// THE test the whole feature stands or falls on.
//
// With absorption spread uniformly over every surface, an oblique mode's damping
// constant must come out at exactly the Sabine value for that alpha. Not
// approximately, and not on average — exactly, for every oblique mode, in every
// room, at every alpha. Every one of a mode's three axes then contributes the
// same cos^2 average of 1/2 on the surface as in the volume, the geometry
// cancels, and what is left is c*alpha*S/(8*V).
//
// This is what fixes the constant. Using beta = alpha/4, the normal-incidence
// admittance relation, every number below would come out exactly twice the
// Sabine value; alpha/8, the random-incidence relation that matches the
// coefficients this project's catalog actually stores, is what makes the two
// agree. See damping.AdmittanceFromAlpha and ADR 0021.
func TestUniformAbsorptionGivesEveryObliqueModeTheSabineDecayConstant(t *testing.T) {
	rooms := []struct {
		name string
		room geom.Room
	}{
		{"the PRD reference room", reference},
		{"a cube, where every axis is degenerate", geom.Room{Lx: 3, Ly: 3, Lz: 3}},
		{"a long corridor", geom.Room{Lx: 12, Ly: 2.4, Lz: 2.5}},
		{"a room at 25 C, so c is not the default", geom.Room{Lx: 4.1, Ly: 3.3, Lz: 2.9, TemperatureC: geom.Temp(25)}},
	}
	alphas := []float64{0.02, 0.1, 0.35, 1.0}
	oblique := [][3]int{{1, 1, 1}, {2, 1, 3}, {4, 4, 4}, {7, 2, 5}}

	for _, rc := range rooms {
		t.Run(rc.name, func(t *testing.T) {
			for _, alpha := range alphas {
				d := uniformly(t, rc.room, alpha)
				want := sabineDelta(rc.room, alpha)
				for _, m := range oblique {
					got := delta(t, d, m[0], m[1], m[2])
					if rd := relDiff(got, want); rd > 1e-12 {
						t.Errorf("alpha %v, mode (%d,%d,%d): delta = %v, Sabine says %v (relative %g)",
							alpha, m[0], m[1], m[2], got, want, rd)
					}
				}
			}
		})
	}
}

// The axial and tangential closed forms, worked by hand and reproduced by the
// integral.
//
// Writing Sx = Ly*Lz for the pair of walls perpendicular to x and so on, uniform
// absorption gives
//
//	delta_n = (c*alpha/(8*V)) * [ Sx/<x> + Sy/<y> + Sz/<z> ]
//
// where <q> is the cos^2 average along axis q: 1 when that index is zero and 1/2
// otherwise. For the axial mode (1,0,0) that is
//
//	delta = (c*alpha/8) * (2*Ly*Lz + Lx*Lz + Lx*Ly) / V
//
// The walls the mode bounces between count DOUBLE — they are its antinodes — and
// the four it grazes count once, at the cos^2 average of 1/2 against the same 1/2
// in the volume normaliser. Against the Sabine equivalent,
// (c*alpha/8)*2*(LxLy + LyLz + LzLx)/V, the axial mode therefore comes out
// damped LESS than the band average, which is the right way round: it only ever
// meets two of the six surfaces head on, and a pure axial ray reflecting at
// c/Lx = 114 times a second loses energy more slowly than the diffuse field's
// c*S/(4*V) = 186 times a second.
func TestTheAxialAndTangentialClosedFormsComeOutOfTheIntegral(t *testing.T) {
	const alpha = 0.1
	r := reference
	c := r.SpeedOfSound()
	v := r.Volume()
	sx, sy, sz := r.Ly*r.Lz, r.Lx*r.Lz, r.Lx*r.Ly
	d := uniformly(t, r, alpha)
	sab := sabineDelta(r, alpha)

	cases := []struct {
		name           string
		nx, ny, nz     int
		want           float64
		wantSabineFrac float64
	}{
		{"axial along x", 1, 0, 0, c * alpha / 8 * (2*sx + sy + sz) / v, 0.653761205665},
		{"axial along y", 0, 1, 0, c * alpha / 8 * (sx + 2*sy + sz) / v, 0.670845784072},
		{"axial along z", 0, 0, 1, c * alpha / 8 * (sx + sy + 2*sz) / v, 0.675393010264},
		{"tangential in the xy plane", 1, 1, 0, c * alpha / 8 * (2*sx + 2*sy + sz) / v, 0.824606989736},
		{"tangential in the xz plane", 1, 0, 1, c * alpha / 8 * (2*sx + sy + 2*sz) / v, 0.829154215928},
		{"tangential in the yz plane", 0, 1, 1, c * alpha / 8 * (sx + 2*sy + 2*sz) / v, 0.846238794335},
		{"oblique", 1, 1, 1, c * alpha / 8 * (2*sx + 2*sy + 2*sz) / v, 1.0},
		// The index does not matter, only which axes are excited: cos^2
		// integrates to L/2 over a whole axis for every n >= 1.
		{"the fifth axial along x is damped exactly like the first", 5, 0, 0,
			c * alpha / 8 * (2*sx + sy + sz) / v, 0.653761205665},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := delta(t, d, tc.nx, tc.ny, tc.nz)
			if rd := relDiff(got, tc.want); rd > 1e-12 {
				t.Errorf("delta = %v, the hand-worked closed form says %v (relative %g)", got, tc.want, rd)
			}
			if rd := relDiff(got/sab, tc.wantSabineFrac); rd > 1e-9 {
				t.Errorf("delta/sabine = %.12f, want %.12f", got/sab, tc.wantSabineFrac)
			}
		})
	}
}

// Absorption is linear, so a damping constant must be too: doubling every alpha
// doubles every delta. Asserted as a property because the closed forms above all
// hold alpha fixed.
func TestDampingIsLinearInAbsorption(t *testing.T) {
	base := uniformly(t, reference, 0.1)
	twice := uniformly(t, reference, 0.2)
	for _, m := range [][3]int{{1, 0, 0}, {2, 1, 0}, {3, 2, 1}} {
		a := delta(t, base, m[0], m[1], m[2])
		b := delta(t, twice, m[0], m[1], m[2])
		if rd := relDiff(b, 2*a); rd > 1e-12 {
			t.Errorf("mode (%d,%d,%d): doubling alpha gave %v, want %v", m[0], m[1], m[2], b, 2*a)
		}
	}
}

// The aggregate statement, which is what licenses using this at all: averaged
// over the modes, uniform absorption reproduces the statistical answer.
//
// It converges rather than holding exactly at any one ceiling, and the reason is
// the mode census. Only oblique modes sit exactly at Sabine; axial and
// tangential modes are damped less, because they graze four or two of the six
// surfaces. The oblique share of the census grows towards 1 with frequency, so
// the mean climbs towards Sabine from below — and it is at high frequency, above
// the Schroeder frequency, that the statistical model claims to apply in the
// first place (ADR 0002). The two models therefore agree exactly where both are
// meant to be read, and differ exactly where the modal one is the only one worth
// reading.
func TestTheModeAveragedDampingConvergesOnSabine(t *testing.T) {
	const alpha = 0.1
	d := uniformly(t, reference, alpha)
	sab := sabineDelta(reference, alpha)

	cases := []struct {
		fMaxHz          float64
		wantModes       int
		wantObliqueFrac float64
		wantMeanFrac    float64
	}{
		{300, 92, 0.402, 0.876436},
		{600, 594, 0.626, 0.929636},
		{1200, 4274, 0.793, 0.963157},
	}
	previous := 0.0
	for _, tc := range cases {
		modes, err := modal.Enumerate(reference, tc.fMaxHz)
		if err != nil {
			t.Fatalf("Enumerate(%v): %v", tc.fMaxHz, err)
		}
		if len(modes) != tc.wantModes {
			t.Fatalf("fMax %v: %d modes, want %d", tc.fMaxHz, len(modes), tc.wantModes)
		}
		sum, obliques := 0.0, 0
		for _, m := range modes {
			sum += delta(t, d, m.NX, m.NY, m.NZ)
			if m.Type == modal.Oblique {
				obliques++
			}
		}
		mean := sum / float64(len(modes))
		frac := float64(obliques) / float64(len(modes))
		if math.Abs(frac-tc.wantObliqueFrac) > 5e-4 {
			t.Errorf("fMax %v: oblique share %.4f, want %.3f", tc.fMaxHz, frac, tc.wantObliqueFrac)
		}
		if math.Abs(mean/sab-tc.wantMeanFrac) > 1e-5 {
			t.Errorf("fMax %v: mean delta is %.6f of Sabine, want %.6f", tc.fMaxHz, mean/sab, tc.wantMeanFrac)
		}
		if mean/sab <= previous {
			t.Errorf("fMax %v: mean is %.6f of Sabine, not above the previous ceiling's %.6f",
				tc.fMaxHz, mean/sab, previous)
		}
		if mean > sab {
			t.Errorf("fMax %v: mean %.6f overshoots Sabine %.6f; the approach must be from below",
				tc.fMaxHz, mean, sab)
		}
		previous = mean / sab
	}
}

// The point of the whole exercise: where a panel sits decides how much it does.
//
// A 0.6 m square on the floor centred on x = Lx/2 straddles the nodal plane of
// the (1,0,0) mode and sees a mean square pressure of 0.0323; the same square
// pushed against the x = 0 wall sits on that mode's antinode and sees 0.878. The
// damping ratio is the ratio of those two numbers, 27.2, and it grows without
// bound as the patch shrinks onto the node, because a point on a nodal plane
// absorbs nothing at all.
func TestAPatchOnANodalPlaneDampsFarLessThanTheSameOneAtAnAntinode(t *testing.T) {
	r := reference
	const side = 0.6
	node := placedOn(t, r, geom.Floor, geom.Rect{
		OffsetM: r.Lx/2 - side/2, SillM: r.Ly/2 - side/2, WidthM: side, HeightM: side,
	})
	antinode := placedOn(t, r, geom.Floor, geom.Rect{
		OffsetM: 0, SillM: r.Ly/2 - side/2, WidthM: side, HeightM: side,
	})

	dn := delta(t, node, 1, 0, 0)
	da := delta(t, antinode, 1, 0, 0)
	if got := da / dn; math.Abs(got-27.2331) > 1e-3 {
		t.Errorf("antinode/node damping ratio = %.4f, want 27.2331", got)
	}

	// The same statement in the one factor it comes from, and the limit it tends
	// to: the mean square of cos(pi*x/Lx) over the patch.
	widths := []struct {
		widthM        float64
		wantNode      float64
		wantAntinode  float64
		wantRatioAtLo float64
	}{
		{0.6, 0.0322554, 0.878413, 27.23},
		{0.3, 0.00818418, 0.967745, 118.25},
		{0.1, 0.000913351, 0.996353, 1090.88},
	}
	for _, w := range widths {
		gotNode := damping.MeanSquare(1, r.Lx, r.Lx/2-w.widthM/2, r.Lx/2+w.widthM/2)
		gotAnti := damping.MeanSquare(1, r.Lx, 0, w.widthM)
		if relDiff(gotNode, w.wantNode) > 1e-5 {
			t.Errorf("width %v: nodal mean square = %.7g, want %.7g", w.widthM, gotNode, w.wantNode)
		}
		if relDiff(gotAnti, w.wantAntinode) > 1e-5 {
			t.Errorf("width %v: antinodal mean square = %.7g, want %.7g", w.widthM, gotAnti, w.wantAntinode)
		}
		if got := gotAnti / gotNode; math.Abs(got-w.wantRatioAtLo)/w.wantRatioAtLo > 1e-3 {
			t.Errorf("width %v: ratio = %.2f, want %.2f", w.widthM, got, w.wantRatioAtLo)
		}
	}
}

// Why bass traps go in corners, stated as the thing that is actually provable.
//
// A corner is an antinode of EVERY mode at once, so a corner patch never sees
// less than the surface average. The bound is exact and has a condition: the
// mean square of cos^2 over [0, w] is 1/2 + sin(2*k*w)/(4*k*w) with k = n*pi/L,
// which is at or above the axis average of 1/2 exactly while 2*k*w <= pi, that
// is while the patch is no longer than a quarter of that mode's wavelength along
// that axis. For the reference room's 92 modes to 300 Hz the shortest quarter
// wavelength is Lx/(2*5) = 0.30 m, so a 0.30 m corner patch is at the limit and
// smaller ones are inside it.
//
// The comparison is against the same area SPREAD over the whole surface, which
// is what an unpositioned patch does and therefore what today's model assumes.
// Read the other way round, this is the guarantee that positioning a small patch
// into a corner can never make a mode ring longer than leaving it unpositioned.
func TestACornerPatchNeverDoesWorseThanSpreadingTheSameArea(t *testing.T) {
	r := reference
	modes, err := modal.Enumerate(r, 300)
	if err != nil {
		t.Fatal(err)
	}
	for _, side := range []float64{0.30, 0.20, 0.10} {
		corner := placedOn(t, r, geom.Floor, geom.Rect{WidthM: side, HeightM: side})
		spread, err := damping.NewDistribution(r, []damping.Patch{
			{Surface: geom.Floor, AreaM2: side * side, Alpha: 1},
		})
		if err != nil {
			t.Fatal(err)
		}
		low := math.Inf(1)
		for _, m := range modes {
			ratio := delta(t, corner, m.NX, m.NY, m.NZ) / delta(t, spread, m.NX, m.NY, m.NZ)
			low = math.Min(low, ratio)
		}
		// The floor is exactly 1 and it is reached: mode (5,0,0) has
		// Lx/(2*5) = 0.30 m, so at side = 0.30 the corner patch sees precisely
		// the axis average and the inequality is tight.
		if low < 1-1e-12 {
			t.Errorf("a %v m corner patch damps some mode only %.9f as much as spreading it", side, low)
		}
	}
}

// The claim a corner patch does NOT support, checked so nobody re-derives it
// from the sentence above.
//
// "A corner beats mid-wall for every mode" is false for a patch of finite size.
// The mean square over a strip is 1/2 + cos(k*(2*a+w))*sin(k*w)/(2*k*w), which is
// maximised when the strip is CENTRED on an antinode, not when it starts on one.
// A mid-floor patch is centred on x = Lx/2, which is an antinode of every
// even-indexed mode, and for those it beats the corner — measured worst case
// 0.4325 at mode (4,2,1). What the corner buys is that it is never bad: averaged
// over the 92 modes it does 1.86 times the work of the mid-floor patch, and on
// the mode each does least for, 126 times as much. A trap that helps every mode
// a little beats one that helps half of them twice and the other half not at all,
// which is the whole argument for corners.
func TestACornerPatchWinsOnTheWorstModeAndOnAverageButNotOnEveryMode(t *testing.T) {
	r := reference
	const side = 0.6
	corner := placedOn(t, r, geom.Floor, geom.Rect{WidthM: side, HeightM: side})
	mid := placedOn(t, r, geom.Floor, geom.Rect{
		OffsetM: r.Lx/2 - side/2, SillM: r.Ly/2 - side/2, WidthM: side, HeightM: side,
	})
	modes, err := modal.Enumerate(r, 300)
	if err != nil {
		t.Fatal(err)
	}

	worst, worstAt := math.Inf(1), modal.Mode{}
	sumCorner, sumMid := 0.0, 0.0
	minCorner, minMid := math.Inf(1), math.Inf(1)
	for _, m := range modes {
		c := delta(t, corner, m.NX, m.NY, m.NZ)
		x := delta(t, mid, m.NX, m.NY, m.NZ)
		sumCorner, sumMid = sumCorner+c, sumMid+x
		minCorner, minMid = math.Min(minCorner, c), math.Min(minMid, x)
		if c/x < worst {
			worst, worstAt = c/x, m
		}
	}
	if math.Abs(worst-0.4325) > 1e-3 {
		t.Errorf("worst corner/mid ratio = %.4f, want 0.4325", worst)
	}
	if worstAt.NX != 4 || worstAt.NY != 2 || worstAt.NZ != 1 {
		t.Errorf("the worst mode for the corner is (%d,%d,%d), want (4,2,1)", worstAt.NX, worstAt.NY, worstAt.NZ)
	}
	if got := sumCorner / sumMid; math.Abs(got-1.8552) > 1e-3 {
		t.Errorf("mean corner/mid ratio = %.4f, want 1.8552", got)
	}
	if got := minCorner / minMid; math.Abs(got-125.8)/125.8 > 1e-2 {
		t.Errorf("worst-mode corner/mid ratio = %.1f, want ~125.8", got)
	}
	// And the negative half of the same statement: a mid-floor patch can be
	// worse than not positioning it at all, by a factor of nearly 200.
	spread, err := damping.NewDistribution(r, []damping.Patch{
		{Surface: geom.Floor, AreaM2: side * side, Alpha: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	low := math.Inf(1)
	for _, m := range modes {
		low = math.Min(low, delta(t, mid, m.NX, m.NY, m.NZ)/delta(t, spread, m.NX, m.NY, m.NZ))
	}
	if math.Abs(low-0.005114)/0.005114 > 1e-2 {
		t.Errorf("worst mid/spread ratio = %.6f, want ~0.005114", low)
	}
}

// A rectangle covering the whole face says the same thing as no rectangle at
// all, and must compute the same number. This is the hinge of the compatibility
// rule: "spread over the surface" is not a special case in the arithmetic, it is
// the positioned case with the surface's own rectangle.
func TestAPatchCoveringAWholeSurfaceEqualsAnUnpositionedOne(t *testing.T) {
	r := reference
	for _, id := range faces {
		f, err := r.Frame(id)
		if err != nil {
			t.Fatal(err)
		}
		whole := placedOn(t, r, id, geom.Rect{WidthM: f.USpanM, HeightM: f.VSpanM})
		loose, err := damping.NewDistribution(r, []damping.Patch{
			{Surface: id, AreaM2: f.AreaM2(), Alpha: 1},
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range [][3]int{{1, 0, 0}, {0, 2, 1}, {3, 1, 2}} {
			a := delta(t, whole, m[0], m[1], m[2])
			b := delta(t, loose, m[0], m[1], m[2])
			if a != b {
				t.Errorf("%s mode (%d,%d,%d): positioned over the whole face gives %v, unpositioned %v",
					id, m[0], m[1], m[2], a, b)
			}
		}
	}
	if !placedOn(t, r, geom.Floor, geom.Rect{WidthM: r.Lx, HeightM: r.Ly}).Positioned() {
		t.Error("a distribution holding a rectangle must report itself positioned even if the rectangle is the whole face")
	}
}

// Halving the area halves the damping, whatever the rectangle. The amount comes
// from AreaM2 and only the shape comes from the rectangle, because the two are
// allowed to disagree in their last digits: the statistical layer rounds patch
// areas and hands the last patch of a covered surface the exact remainder
// (ADR 0009).
func TestTheAmountComesFromAreaAndOnlyTheShapeFromThePosition(t *testing.T) {
	r := reference
	rect := geom.Rect{OffsetM: 0.4, SillM: 0.3, WidthM: 0.8, HeightM: 0.6}
	full, err := damping.NewDistribution(r, []damping.Patch{
		{Surface: geom.WallA, AreaM2: rect.AreaM2(), Alpha: 0.5, Position: &rect},
	})
	if err != nil {
		t.Fatal(err)
	}
	half, err := damping.NewDistribution(r, []damping.Patch{
		{Surface: geom.WallA, AreaM2: rect.AreaM2() / 2, Alpha: 0.5, Position: &rect},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range [][3]int{{1, 0, 0}, {2, 1, 1}} {
		a := delta(t, full, m[0], m[1], m[2])
		b := delta(t, half, m[0], m[1], m[2])
		if rd := relDiff(b, a/2); rd > 1e-14 {
			t.Errorf("mode (%d,%d,%d): half the area gave %v, want %v", m[0], m[1], m[2], b, a/2)
		}
	}
}

// No mode may come out with a damping that cannot be serialised or cannot be
// believed. Everything here is a room a caller can actually ask for, including
// the two ends of the alpha range.
func TestDampingStaysPositiveAndFiniteAtEveryExtreme(t *testing.T) {
	r := reference
	small := geom.Rect{OffsetM: 0, SillM: 0, WidthM: 0.01, HeightM: 0.01}

	cases := []struct {
		name    string
		patches []damping.Patch
	}{
		{"a fully absorbing room", func() []damping.Patch {
			var out []damping.Patch
			for _, id := range faces {
				f, _ := r.Frame(id)
				out = append(out, damping.Patch{Surface: id, AreaM2: f.AreaM2(), Alpha: 1})
			}
			return out
		}()},
		{"one square centimetre of absorption in a corner and nothing else",
			[]damping.Patch{{Surface: geom.Floor, AreaM2: small.AreaM2(), Alpha: 1, Position: &small}}},
		{"a patch of alpha zero beside a patch that absorbs", []damping.Patch{
			{Surface: geom.Floor, AreaM2: reference.Lx * reference.Ly, Alpha: 0},
			{Surface: geom.Ceiling, AreaM2: reference.Lx * reference.Ly, Alpha: 0.02},
		}},
		{"a patch pressed into the nodal plane of the lowest mode", []damping.Patch{{
			Surface: geom.Floor, AreaM2: 0.0001, Alpha: 1,
			Position: &geom.Rect{OffsetM: r.Lx/2 - 0.005, SillM: 1.0, WidthM: 0.01, HeightM: 0.01},
		}}},
	}

	modes, err := modal.Enumerate(r, 300)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, err := damping.NewDistribution(r, tc.patches)
			if err != nil {
				t.Fatalf("NewDistribution: %v", err)
			}
			for _, m := range modes {
				got, err := d.Delta(m.NX, m.NY, m.NZ)
				if err != nil {
					t.Fatalf("mode (%d,%d,%d): %v", m.NX, m.NY, m.NZ, err)
				}
				if got <= 0 || math.IsNaN(got) || math.IsInf(got, 0) {
					t.Fatalf("mode (%d,%d,%d): delta = %v", m.NX, m.NY, m.NZ, got)
				}
				rt := damping.ReverberationTime(got)
				if rt <= 0 || math.IsNaN(rt) || math.IsInf(rt, 0) {
					t.Fatalf("mode (%d,%d,%d): RT60 = %v", m.NX, m.NY, m.NZ, rt)
				}
			}
		})
	}
}

// A room whose every surface is perfectly reflective has no decay to report, and
// saying so is better than returning an infinity that encoding/json refuses to
// write. internal/stats already refuses this room one layer up; the guard is
// here because this package is reachable on its own.
func TestARoomWithNoAbsorptionIsRefusedRatherThanReturnedAsInfinity(t *testing.T) {
	d := uniformly(t, reference, 0)
	if _, err := d.Delta(1, 0, 0); err == nil {
		t.Fatal("a room with alpha = 0 everywhere returned a damping constant")
	}
}

// A zero-area patch is a no-op, the same way a zero-area assignment is one layer
// up: it is a caller saying "none of this", not a caller making a mistake.
func TestZeroAreaPatchesAreDroppedRatherThanRefused(t *testing.T) {
	r := reference
	rect := geom.Rect{OffsetM: 0, SillM: 0, WidthM: 0.5, HeightM: 0.5}
	with, err := damping.NewDistribution(r, []damping.Patch{
		{Surface: geom.Floor, AreaM2: 4, Alpha: 0.3},
		{Surface: geom.WallA, AreaM2: 0, Alpha: 0.9, Position: &rect},
	})
	if err != nil {
		t.Fatalf("NewDistribution: %v", err)
	}
	without, err := damping.NewDistribution(r, []damping.Patch{
		{Surface: geom.Floor, AreaM2: 4, Alpha: 0.3},
	})
	if err != nil {
		t.Fatal(err)
	}
	if a, b := delta(t, with, 1, 0, 0), delta(t, without, 1, 0, 0); a != b {
		t.Errorf("a zero-area patch moved the damping: %v vs %v", a, b)
	}
	// It also cannot make the distribution count as positioned: there is nothing
	// there to be positioned.
	if with.Positioned() {
		t.Error("a zero-area patch made the distribution report itself positioned")
	}
}

func TestNewDistributionRejectsPatchesItCannotPlace(t *testing.T) {
	r := reference
	cases := []struct {
		name  string
		patch damping.Patch
	}{
		{"an opening, which is not a face of the room",
			damping.Patch{Surface: geom.Door, AreaM2: 1.24, Alpha: 0.1}},
		{"a surface that does not exist",
			damping.Patch{Surface: "WALL_E", AreaM2: 1, Alpha: 0.1}},
		{"a negative area",
			damping.Patch{Surface: geom.Floor, AreaM2: -1, Alpha: 0.1}},
		{"a NaN area",
			damping.Patch{Surface: geom.Floor, AreaM2: math.NaN(), Alpha: 0.1}},
		{"an alpha above one",
			damping.Patch{Surface: geom.Floor, AreaM2: 1, Alpha: 1.5}},
		{"a negative alpha",
			damping.Patch{Surface: geom.Floor, AreaM2: 1, Alpha: -0.1}},
		{"a rectangle hanging off the far edge",
			damping.Patch{Surface: geom.Floor, AreaM2: 1, Alpha: 0.1,
				Position: &geom.Rect{OffsetM: 2.9, WidthM: 0.5, HeightM: 0.5}}},
		{"a rectangle taller than the wall",
			damping.Patch{Surface: geom.WallA, AreaM2: 1, Alpha: 0.1,
				Position: &geom.Rect{WidthM: 0.5, HeightM: 3.0}}},
		{"a rectangle at a negative offset",
			damping.Patch{Surface: geom.Floor, AreaM2: 1, Alpha: 0.1,
				Position: &geom.Rect{OffsetM: -0.1, WidthM: 0.5, HeightM: 0.5}}},
		{"a rectangle of no width",
			damping.Patch{Surface: geom.Floor, AreaM2: 1, Alpha: 0.1,
				Position: &geom.Rect{WidthM: 0, HeightM: 0.5}}},
		{"a rectangle of infinite height",
			damping.Patch{Surface: geom.Floor, AreaM2: 1, Alpha: 0.1,
				Position: &geom.Rect{WidthM: 0.5, HeightM: math.Inf(1)}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := damping.NewDistribution(r, []damping.Patch{tc.patch})
			if err == nil {
				t.Fatalf("NewDistribution(%+v) = nil error, want a typed rejection", tc.patch)
			}
			var pe *damping.PatchError
			if !errors.As(err, &pe) {
				t.Fatalf("got %T (%v), want *damping.PatchError", err, err)
			}
		})
	}
}

func TestDeltaRejectsIndicesThatAreNotAMode(t *testing.T) {
	d := uniformly(t, reference, 0.1)
	cases := []struct {
		name       string
		nx, ny, nz int
	}{
		{"the static pressure case", 0, 0, 0},
		{"a negative index", -1, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := d.Delta(tc.nx, tc.ny, tc.nz)
			if err == nil {
				t.Fatal("want a typed rejection")
			}
			var ie *damping.InputError
			if !errors.As(err, &ie) {
				t.Fatalf("got %T (%v), want *damping.InputError", err, err)
			}
		})
	}
}

// ForMode replaces the damping and keeps everything that describes the band, so
// an entry stays self-describing and a client can show how far placement moved
// the answer.
func TestForModeKeepsTheBandFieldsAndReplacesTheDampingOnes(t *testing.T) {
	r := reference
	rt60 := octave.Uniform(1.0)
	rect := geom.Rect{WidthM: 0.6, HeightM: 0.6}
	d, err := damping.NewDistribution(r, []damping.Patch{
		{Surface: geom.Floor, AreaM2: rect.AreaM2(), Alpha: 1, Position: &rect},
		{Surface: geom.Ceiling, AreaM2: r.Lx * r.Ly, Alpha: 0.05},
	})
	if err != nil {
		t.Fatal(err)
	}

	// 57.17 Hz is the reference room's first axial mode, an octave below the
	// lowest band in the catalog, so the borrowed-band caveat must survive.
	const firstAxialHz = 57.166666666666664
	got, err := d.ForMode(1, 0, 0, firstAxialHz, rt60)
	if err != nil {
		t.Fatal(err)
	}
	banded, err := damping.For(firstAxialHz, rt60)
	if err != nil {
		t.Fatal(err)
	}

	if got.Source != damping.Placed {
		t.Errorf("Source = %q, want %q", got.Source, damping.Placed)
	}
	if banded.Source != damping.Banded {
		t.Errorf("the band route reported Source = %q, want %q", banded.Source, damping.Banded)
	}
	if got.Band != banded.Band || got.BandHz != banded.BandHz || got.OutOfBandRange != banded.OutOfBandRange {
		t.Errorf("the band fields moved: %+v vs %+v", got, banded)
	}
	if got.BandRT60S != rt60[octave.B125] {
		t.Errorf("BandRT60S = %v, want the band's %v", got.BandRT60S, rt60[octave.B125])
	}
	if got.FreqHz != firstAxialHz {
		t.Errorf("FreqHz = %v, want %v", got.FreqHz, firstAxialHz)
	}
	if got.RT60S == got.BandRT60S {
		t.Error("the placed route returned the band's own RT60; nothing was computed")
	}
	// The three damping figures must stay one damping stated three ways.
	if rd := relDiff(got.TauS, damping.Tau(got.RT60S)); rd > 1e-15 {
		t.Errorf("TauS = %v, want Tau(%v) = %v", got.TauS, got.RT60S, damping.Tau(got.RT60S))
	}
	if rd := relDiff(got.BandwidthHz, damping.Bandwidth(got.RT60S)); rd > 1e-15 {
		t.Errorf("BandwidthHz = %v, want Bandwidth(%v)", got.BandwidthHz, got.RT60S)
	}
	if rd := relDiff(got.DeltaPerS, damping.DecayConstant(got.RT60S)); rd > 1e-14 {
		t.Errorf("DeltaPerS = %v, want DecayConstant(%v)", got.DeltaPerS, got.RT60S)
	}
	if rd := relDiff(damping.ReverberationTime(got.DeltaPerS), got.RT60S); rd > 1e-14 {
		t.Errorf("ReverberationTime and DecayConstant do not invert each other: %v vs %v",
			damping.ReverberationTime(got.DeltaPerS), got.RT60S)
	}
}

// Two modes in one band must be allowed to differ, or nothing has changed. The
// (1,0,0) and (0,1,0) modes of the reference room are 6 Hz apart and share the
// borrowed 125 Hz band; with a patch on the floor at x = 0 they cannot share a
// damping, because that patch sits on one mode's antinode and across the other's
// whole length.
func TestTwoModesInOneBandNoLongerShareADamping(t *testing.T) {
	r := reference
	rect := geom.Rect{OffsetM: 0, SillM: 0, WidthM: 0.5, HeightM: 2.7}
	d, err := damping.NewDistribution(r, []damping.Patch{
		{Surface: geom.Floor, AreaM2: rect.AreaM2(), Alpha: 0.8, Position: &rect},
		{Surface: geom.Ceiling, AreaM2: r.Lx * r.Ly, Alpha: 0.02},
	})
	if err != nil {
		t.Fatal(err)
	}
	rt60 := octave.Uniform(1.5)
	a, err := d.ForMode(1, 0, 0, 57.1667, rt60)
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.ForMode(0, 1, 0, 63.5185, rt60)
	if err != nil {
		t.Fatal(err)
	}
	if a.Band != b.Band {
		t.Fatalf("the two modes are meant to share a band, got %s and %s", a.Band, b.Band)
	}
	if a.TauS == b.TauS || a.BandwidthHz == b.BandwidthHz {
		t.Fatalf("two modes in one band still share a damping: %+v vs %+v", a, b)
	}
	// The patch runs the full depth of the room at x = 0, so it covers the
	// (1,0,0) antinode and averages over the whole of the (0,1,0) mode. The
	// first must therefore be the more strongly damped.
	if !(a.TauS < b.TauS) {
		t.Errorf("the mode whose antinode the patch covers rings longer: %v vs %v", a.TauS, b.TauS)
	}
}

func TestPositionedReportsWhetherAnythingWasPlaced(t *testing.T) {
	if uniformly(t, reference, 0.1).Positioned() {
		t.Error("a distribution that positions nothing must not report itself positioned")
	}
	rect := geom.Rect{WidthM: 0.5, HeightM: 0.5}
	d, err := damping.NewDistribution(reference, []damping.Patch{
		{Surface: geom.Floor, AreaM2: 1, Alpha: 0.1},
		{Surface: geom.WallA, AreaM2: 0.25, Alpha: 0.9, Position: &rect},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !d.Positioned() {
		t.Error("one positioned patch must make the whole distribution positioned")
	}
}

// The mode-shape average is the factor the whole feature is built on, so its two
// closed forms are checked against values that can be read off by hand.
func TestMeanSquareMatchesTheClosedForm(t *testing.T) {
	cases := []struct {
		name       string
		n          int
		lengthM    float64
		from, to   float64
		want       float64
		wantExact  bool
		tolerances float64
	}{
		{"a flat mode over any interval", 0, 3, 0.4, 1.1, 1, true, 0},
		{"a whole axis, first mode", 1, 3, 0, 3, 0.5, false, 1e-15},
		{"a whole axis, fifth mode", 5, 3, 0, 3, 0.5, false, 1e-15},
		{"the first half of the first mode", 1, 3, 0, 1.5, 0.5, false, 1e-15},
		// L = 4 m and n = 1 is an 8 m wavelength, so a 1 m strip spans an eighth
		// of it. Starting at the antinode: 1/2 + sin(pi/2)/(4*(pi/4)*1) = 1/2 +
		// 1/pi. Centred on the node at x = 2: 1/2 - sqrt(2)/pi, the sine landing
		// at 5*pi/4 rather than pi/2.
		{"an eighth of a wavelength from the antinode", 1, 4, 0, 1, 0.5 + 1/math.Pi, false, 1e-15},
		{"an eighth of a wavelength centred on the node", 1, 4, 1.5, 2.5, 0.5 - math.Sqrt2/math.Pi, false, 1e-15},
		{"an empty interval", 1, 3, 1.2, 1.2, 0, true, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := damping.MeanSquare(tc.n, tc.lengthM, tc.from, tc.to)
			if tc.wantExact {
				if got != tc.want {
					t.Errorf("MeanSquare = %v, want exactly %v", got, tc.want)
				}
				return
			}
			if math.Abs(got-tc.want) > tc.tolerances {
				t.Errorf("MeanSquare = %v, want %v", got, tc.want)
			}
		})
	}
}
