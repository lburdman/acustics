package modal_test

import (
	"errors"
	"math"
	"testing"

	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/modal"
	"github.com/mburdman/acustics/internal/reference"
)

func field(t *testing.T, req modal.FieldRequest) modal.Field {
	t.Helper()
	f, err := modal.PressureField(reference.Room(), req)
	if err != nil {
		t.Fatalf("modal.PressureField: %v", err)
	}
	return f
}

func TestFieldDefaultsToA64x64GridAtHalfHeight(t *testing.T) {
	f := field(t, modal.FieldRequest{NX: 1})
	if f.GridW != 64 || f.GridH != 64 {
		t.Errorf("grid is %dx%d, want 64x64", f.GridW, f.GridH)
	}
	if want := reference.Room().Lz / 2; math.Abs(f.PlaneZM-want) > 1e-12 {
		t.Errorf("plane z = %v, want Lz/2 = %v", f.PlaneZM, want)
	}
	if len(f.Values) != f.GridH {
		t.Fatalf("got %d rows, want %d", len(f.Values), f.GridH)
	}
	for y, row := range f.Values {
		if len(row) != f.GridW {
			t.Fatalf("row %d has %d columns, want %d", y, len(row), f.GridW)
		}
	}
}

func TestFieldGridIsParametrizable(t *testing.T) {
	f := field(t, modal.FieldRequest{NX: 1, GridW: 16, GridH: 8})
	if f.GridW != 16 || f.GridH != 8 {
		t.Fatalf("grid is %dx%d, want 16x8", f.GridW, f.GridH)
	}
}

func TestFieldMatchesTheCosineProductExactly(t *testing.T) {
	r := reference.Room()
	const z = 0.7
	f := field(t, modal.FieldRequest{NX: 2, NY: 1, NZ: 1, PlaneZM: modal.Plane(z), GridW: 9, GridH: 7})

	for yi, row := range f.Values {
		y := float64(yi) * r.Ly / float64(f.GridH-1)
		for xi, got := range row {
			x := float64(xi) * r.Lx / float64(f.GridW-1)
			want := math.Cos(2*math.Pi*x/r.Lx) * math.Cos(1*math.Pi*y/r.Ly) * math.Cos(1*math.Pi*z/r.Lz)
			if math.Abs(got-want) > 1e-12 {
				t.Fatalf("p(%v, %v) = %v, want %v", x, y, got, want)
			}
		}
	}
}

// Rigid walls are a Neumann boundary: zero particle velocity means a pressure
// ANTINODE at every wall, which is why the field uses cos and not sin. If this
// ever flips, the whole picture inverts (ADR 0003).
func TestWallsArePressureAntinodesNotNodes(t *testing.T) {
	f := field(t, modal.FieldRequest{NX: 1, PlaneZM: modal.Plane(0)})
	corners := []float64{
		f.Values[0][0],
		f.Values[0][f.GridW-1],
		f.Values[f.GridH-1][0],
		f.Values[f.GridH-1][f.GridW-1],
	}
	for i, v := range corners {
		if math.Abs(math.Abs(v)-1) > 1e-12 {
			t.Errorf("corner %d has |p| = %v, want 1: rigid walls are pressure antinodes", i, math.Abs(v))
		}
	}
}

func TestFieldValuesStayWithinMinusOneToOne(t *testing.T) {
	for _, req := range []modal.FieldRequest{
		{NX: 1}, {NY: 2}, {NZ: 1, PlaneZM: modal.Plane(0)}, {NX: 3, NY: 2, NZ: 1, PlaneZM: modal.Plane(0.3)},
	} {
		f := field(t, req)
		for _, row := range f.Values {
			for _, v := range row {
				if v < -1-1e-12 || v > 1+1e-12 {
					t.Fatalf("p = %v is outside [-1, 1]", v)
				}
			}
		}
		if f.MinValue < -1-1e-12 || f.MaxValue > 1+1e-12 {
			t.Errorf("reported range [%v, %v] is outside [-1, 1]", f.MinValue, f.MaxValue)
		}
	}
}

func TestFieldReportsTheModeFrequency(t *testing.T) {
	f := field(t, modal.FieldRequest{NY: 1})
	want := 63.5185
	if math.Abs(f.FreqHz-want) > 0.01 {
		t.Fatalf("FreqHz = %v, want the Y axial at ~%v", f.FreqHz, want)
	}
}

// --- validation ------------------------------------------------------------

func TestFieldRejectsTheTrivialMode(t *testing.T) {
	_, err := modal.PressureField(reference.Room(), modal.FieldRequest{})
	if err == nil {
		t.Fatal("(0,0,0) is not a mode and must be rejected")
	}
}

func TestFieldRejectsNegativeIndices(t *testing.T) {
	_, err := modal.PressureField(reference.Room(), modal.FieldRequest{NX: -1})
	var fe *modal.FieldError
	if !errors.As(err, &fe) {
		t.Fatalf("got %T (%v), want *modal.FieldError", err, err)
	}
}

func TestFieldRejectsAPlaneOutsideTheRoom(t *testing.T) {
	for _, z := range []float64{-0.1, 3.0, math.NaN()} {
		_, err := modal.PressureField(reference.Room(), modal.FieldRequest{NX: 1, PlaneZM: modal.Plane(z)})
		if err == nil {
			t.Errorf("plane z = %v is outside the room and must be rejected", z)
		}
	}
}

func TestFieldAcceptsBothWallPlanes(t *testing.T) {
	r := reference.Room()
	for _, z := range []float64{0, r.Lz} {
		if _, err := modal.PressureField(r, modal.FieldRequest{NX: 1, PlaneZM: modal.Plane(z)}); err != nil {
			t.Errorf("plane z = %v is a wall of the room and must be accepted: %v", z, err)
		}
	}
}

// A grid needs at least two samples per axis to have any extent, and an
// unbounded one lets a single request allocate arbitrary memory.
func TestFieldRejectsDegenerateAndOversizedGrids(t *testing.T) {
	for _, req := range []modal.FieldRequest{
		{NX: 1, GridW: 1, GridH: 8},
		{NX: 1, GridW: 8, GridH: 1},
		{NX: 1, GridW: -4, GridH: 8},
		{NX: 1, GridW: modal.MaxGridSize + 1, GridH: 8},
		{NX: 1, GridW: 8, GridH: modal.MaxGridSize + 1},
	} {
		if _, err := modal.PressureField(reference.Room(), req); err == nil {
			t.Errorf("grid %dx%d was accepted", req.GridW, req.GridH)
		}
	}
}

func TestFieldRejectsAnInvalidRoom(t *testing.T) {
	_, err := modal.PressureField(geom.Room{Lx: 0, Ly: 1, Lz: 1}, modal.FieldRequest{NX: 1})
	if err == nil {
		t.Fatal("a zero dimension was accepted")
	}
}

// A room can be valid (positive, finite dimensions) and still push the frequency
// or the sampling arithmetic past the float64 range. Such a field has no JSON
// encoding, so it must be an error rather than a result carrying Inf or NaN.
func TestFieldRejectsAResultThatIsNotFinite(t *testing.T) {
	for _, c := range []struct {
		name string
		room geom.Room
		req  modal.FieldRequest
	}{
		// The frequency overflows to +Inf.
		{"tiny Lx", geom.Room{Lx: 1e-300, Ly: 2.7, Lz: 2.63}, modal.FieldRequest{NX: 1}},
		{"tiny Ly", geom.Room{Lx: 3, Ly: 1e-300, Lz: 2.63}, modal.FieldRequest{NY: 1}},
		{"tiny Lz", geom.Room{Lx: 3, Ly: 2.7, Lz: 1e-300}, modal.FieldRequest{NZ: 1}},
		// A sample coordinate or phase overflows, so its cosine is NaN.
		{"huge Lx", geom.Room{Lx: 1e308, Ly: 2.7, Lz: 2.63}, modal.FieldRequest{NX: 1}},
		{"huge Ly", geom.Room{Lx: 3, Ly: 1e308, Lz: 2.63}, modal.FieldRequest{NY: 1}},
		{"huge Lz", geom.Room{Lx: 3, Ly: 2.7, Lz: 1e308}, modal.FieldRequest{NZ: 2}},
		{"huge Lx, mode along another axis", geom.Room{Lx: 1e308, Ly: 2.7, Lz: 2.63}, modal.FieldRequest{NY: 1}},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := modal.PressureField(c.room, c.req)
			var fe *modal.FieldError
			if !errors.As(err, &fe) {
				t.Fatalf("got %T (%v), want *modal.FieldError", err, err)
			}
			if fe.Reason == "" {
				t.Error("FieldError has no reason")
			}
		})
	}
}

// --- B5 goldens ------------------------------------------------------------

// PRD B5: the axial mode (1,0,0) has exactly one node at x = Lx/2 (a sign
// change) and is constant in y.
func TestGoldenB5AxialModeHasOneNodeAtMidLengthAndIsConstantInY(t *testing.T) {
	r := reference.Room()
	f := field(t, modal.FieldRequest{NX: 1, PlaneZM: modal.Plane(0), GridW: 65, GridH: 33})

	// Constant in y: every row identical to the first.
	for yi := 1; yi < f.GridH; yi++ {
		for xi := 0; xi < f.GridW; xi++ {
			if math.Abs(f.Values[yi][xi]-f.Values[0][xi]) > 1e-12 {
				t.Fatalf("mode (1,0,0) varies in y at (%d,%d): %v vs %v",
					xi, yi, f.Values[yi][xi], f.Values[0][xi])
			}
		}
	}

	// Exactly one sign change along x, located at Lx/2.
	row := f.Values[0]
	changes := 0
	var crossingX float64
	for xi := 1; xi < len(row); xi++ {
		prev, cur := row[xi-1], row[xi]
		if prev == 0 || cur == 0 || (prev > 0) == (cur > 0) {
			if cur == 0 {
				changes++
				crossingX = float64(xi) * r.Lx / float64(f.GridW-1)
			}
			continue
		}
		changes++
		crossingX = float64(xi) * r.Lx / float64(f.GridW-1)
	}
	if changes != 1 {
		t.Fatalf("mode (1,0,0) has %d nodes along x, want exactly 1", changes)
	}
	if want := r.Lx / 2; math.Abs(crossingX-want) > r.Lx/float64(f.GridW-1)+1e-12 {
		t.Errorf("the node is at x = %v, want %v", crossingX, want)
	}
}

// PRD B5: the (0,0,1) mode is a uniform maximum at z = 0 and ~0 at z = Lz/2.
//
// The second half is the part that must not be "fixed": the default cut plane
// lands on a node of that axis, so the field is genuinely flat zero there. See
// ADR 0012.
func TestGoldenB5ZAxialIsUniformAtTheFloorAndVanishesAtHalfHeight(t *testing.T) {
	atFloor := field(t, modal.FieldRequest{NZ: 1, PlaneZM: modal.Plane(0)})
	for yi, row := range atFloor.Values {
		for xi, v := range row {
			if math.Abs(v-1) > 1e-12 {
				t.Fatalf("(0,0,1) at z=0: p(%d,%d) = %v, want a uniform 1", xi, yi, v)
			}
		}
	}

	atMid := field(t, modal.FieldRequest{NZ: 1}) // default plane is Lz/2
	for yi, row := range atMid.Values {
		for xi, v := range row {
			if math.Abs(v) > 1e-12 {
				t.Fatalf("(0,0,1) at z=Lz/2: p(%d,%d) = %v, want ~0 (the plane is a node)", xi, yi, v)
			}
		}
	}
	if !atMid.OnNodalPlane {
		t.Error("a field that vanishes everywhere must be flagged as lying on a nodal plane, " +
			"so a client does not read a correct flat field as a bug")
	}
	if atFloor.OnNodalPlane {
		t.Error("the z=0 field is a uniform maximum and must not be flagged as nodal")
	}
}

// The field must NOT be rescaled to fill [-1,1]: doing so would turn the
// physically meaningful near-zero field of a nodal plane into full-scale
// contrast, inventing structure that is not there (ADR 0012).
func TestFieldIsNotRescaledToFillTheRange(t *testing.T) {
	r := reference.Room()
	// At z = Lz/3 the (0,0,1) factor is cos(pi/3) = 0.5, so every value must be
	// exactly half of what the same mode gives at the floor.
	f := field(t, modal.FieldRequest{NZ: 1, PlaneZM: modal.Plane(r.Lz / 3), GridW: 8, GridH: 8})
	for _, row := range f.Values {
		for _, v := range row {
			if math.Abs(v-0.5) > 1e-12 {
				t.Fatalf("p = %v, want exactly 0.5: the field must not be rescaled", v)
			}
		}
	}
	if math.Abs(f.MaxValue-0.5) > 1e-12 {
		t.Errorf("MaxValue = %v, want 0.5", f.MaxValue)
	}
}
