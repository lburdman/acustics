package geom_test

import (
	"errors"
	"math"
	"testing"

	"github.com/mburdman/acustics/internal/geom"
	"github.com/mburdman/acustics/internal/golden"
	"github.com/mburdman/acustics/internal/reference"
)

// The PRD §8 end-to-end fixture: 3.0 x 2.7 x 2.63 m with a wooden door on wall
// A and a single-glazed window on wall B. It lives in internal/reference so the
// test suite and cmd/validate assert against the same room.
func referenceRoom() geom.Room            { return reference.Room() }
func referenceApertures() []geom.Aperture { return reference.Apertures() }

func referenceGeometry(t *testing.T) geom.Geometry {
	t.Helper()
	g, err := geom.New(referenceRoom(), referenceApertures())
	if err != nil {
		t.Fatalf("building reference geometry: %v", err)
	}
	return g
}

// --- Room primitives -------------------------------------------------------

func TestRoomVolume(t *testing.T) {
	if got, want := referenceRoom().Volume(), 21.303; math.Abs(got-want) > 1e-9 {
		t.Fatalf("Volume() = %v, want %v", got, want)
	}
}

func TestRoomFloorAndCeilingAreEqual(t *testing.T) {
	r := referenceRoom()
	if got, want := r.FloorArea(), 8.1; math.Abs(got-want) > 1e-9 {
		t.Errorf("FloorArea() = %v, want %v", got, want)
	}
	if r.FloorArea() != r.CeilingArea() {
		t.Errorf("floor %v and ceiling %v must be equal in a shoebox", r.FloorArea(), r.CeilingArea())
	}
}

func TestRoomPerimeter(t *testing.T) {
	if got, want := referenceRoom().Perimeter(), 11.4; math.Abs(got-want) > 1e-9 {
		t.Fatalf("Perimeter() = %v, want %v", got, want)
	}
}

func TestRoomGrossWallArea(t *testing.T) {
	// 2*(3.0*2.63) + 2*(2.7*2.63) = 15.78 + 14.202
	if got, want := referenceRoom().GrossWallArea(), 29.982; math.Abs(got-want) > 1e-9 {
		t.Fatalf("GrossWallArea() = %v, want %v", got, want)
	}
}

func TestWallGrossAreasPairUpByAxis(t *testing.T) {
	r := referenceRoom()
	cases := []struct {
		wall geom.SurfaceID
		want float64
	}{
		{geom.WallA, 3.0 * 2.63},
		{geom.WallC, 3.0 * 2.63},
		{geom.WallB, 2.7 * 2.63},
		{geom.WallD, 2.7 * 2.63},
	}
	for _, c := range cases {
		got, err := r.WallGrossArea(c.wall)
		if err != nil {
			t.Fatalf("WallGrossArea(%s): %v", c.wall, err)
		}
		if math.Abs(got-c.want) > 1e-9 {
			t.Errorf("WallGrossArea(%s) = %v, want %v", c.wall, got, c.want)
		}
	}
}

func TestWallGrossAreaRejectsNonWallSurface(t *testing.T) {
	if _, err := referenceRoom().WallGrossArea(geom.Floor); err == nil {
		t.Fatal("WallGrossArea(FLOOR) = nil error, want a typed error")
	}
}

// --- Speed of sound --------------------------------------------------------

func TestSpeedOfSoundDefaultsTo343(t *testing.T) {
	// The default is the PRD's flat 343.0, not the 20 C value of the formula
	// (343.21). The modal goldens are stated at c = 343 exactly.
	if got, want := referenceRoom().SpeedOfSound(), 343.0; got != want {
		t.Fatalf("SpeedOfSound() = %v, want exactly %v", got, want)
	}
}

func TestSpeedOfSoundFollowsTemperatureWhenGiven(t *testing.T) {
	r := referenceRoom()
	r.TemperatureC = geom.Temp(20)
	want := 331.3 * math.Sqrt(1+20/273.15)
	if got := r.SpeedOfSound(); math.Abs(got-want) > 1e-9 {
		t.Fatalf("SpeedOfSound(20C) = %v, want %v", got, want)
	}
	if math.Abs(r.SpeedOfSound()-343.0) < 1e-6 {
		t.Error("the 20 C formula value should be distinguishable from the flat 343 default")
	}
}

func TestSpeedOfSoundAtZeroCelsius(t *testing.T) {
	r := referenceRoom()
	r.TemperatureC = geom.Temp(0)
	if got, want := r.SpeedOfSound(), 331.3; math.Abs(got-want) > 1e-9 {
		t.Fatalf("SpeedOfSound(0C) = %v, want %v", got, want)
	}
}

// --- Validation ------------------------------------------------------------

func TestRoomRejectsNonPositiveDimensions(t *testing.T) {
	for _, bad := range []geom.Room{
		{Lx: 0, Ly: 2.7, Lz: 2.63},
		{Lx: 3, Ly: -1, Lz: 2.63},
		{Lx: 3, Ly: 2.7, Lz: 0},
	} {
		err := bad.Validate()
		if err == nil {
			t.Errorf("Validate(%+v) = nil, want a dimension error", bad)
			continue
		}
		var de *geom.DimensionError
		if !errors.As(err, &de) {
			t.Errorf("Validate(%+v) returned %T, want *geom.DimensionError", bad, err)
		}
	}
}

func TestRoomRejectsNonFiniteDimensions(t *testing.T) {
	bad := geom.Room{Lx: math.NaN(), Ly: 2.7, Lz: 2.63}
	if err := bad.Validate(); err == nil {
		t.Fatal("a NaN dimension must be rejected")
	}
}

func TestApertureExceedingItsWallIsRejected(t *testing.T) {
	// Wall B is 2.7 x 2.63 = 7.101 m2; ask for 8 m2 of window.
	_, err := geom.New(referenceRoom(), []geom.Aperture{
		{Kind: geom.WindowKind, WidthM: 4.0, HeightM: 2.0, OnWall: geom.WallB},
	})
	if err == nil {
		t.Fatal("an aperture larger than its wall must be rejected")
	}
	var oe *geom.ApertureOverflowError
	if !errors.As(err, &oe) {
		t.Fatalf("got %T, want *geom.ApertureOverflowError", err)
	}
	if oe.Wall != geom.WallB {
		t.Errorf("error names wall %s, want %s", oe.Wall, geom.WallB)
	}
}

func TestApertureOverflowIsCheckedPerWallNotGlobally(t *testing.T) {
	// Each aperture fits its own wall, but their sum exceeds wall B alone.
	// Placing both on B must fail; splitting them across B and D must not.
	half := geom.Aperture{Kind: geom.WindowKind, WidthM: 2.0, HeightM: 1.9, OnWall: geom.WallB} // 3.8 m2
	if _, err := geom.New(referenceRoom(), []geom.Aperture{half, half}); err == nil {
		t.Error("two 3.8 m2 apertures on the same 7.101 m2 wall must overflow")
	}
	other := half
	other.OnWall = geom.WallD
	if _, err := geom.New(referenceRoom(), []geom.Aperture{half, other}); err != nil {
		t.Errorf("the same apertures split across two walls must be accepted, got %v", err)
	}
}

// Area is not fit. A 5.0 x 0.5 m window is 2.5 m2 and passes the wall's 7.101 m2
// area check outright, yet it is nearly twice as wide as the 2.7 m wall it was
// placed on, so each dimension has to be checked as well.
func TestApertureMustFitTheWallsDimensions(t *testing.T) {
	cases := []struct {
		name      string
		aperture  geom.Aperture
		dimension string // "" means the aperture is expected to be accepted
		limit     float64
	}{
		{
			name:      "too wide for wall B, but well inside its area",
			aperture:  geom.Aperture{Kind: geom.WindowKind, WidthM: 5.0, HeightM: 0.5, OnWall: geom.WallB},
			dimension: "widthM",
			limit:     2.7,
		},
		{
			name:      "too wide for wall A, but well inside its area",
			aperture:  geom.Aperture{Kind: geom.WindowKind, WidthM: 4.0, HeightM: 0.5, OnWall: geom.WallA},
			dimension: "widthM",
			limit:     3.0,
		},
		{
			name:      "taller than the room, but well inside the wall's area",
			aperture:  geom.Aperture{Kind: geom.DoorKind, WidthM: 0.8, HeightM: 3.0, OnWall: geom.WallA},
			dimension: "heightM",
			limit:     2.63,
		},
		{
			name:     "fills wall B exactly",
			aperture: geom.Aperture{Kind: geom.WindowKind, WidthM: 2.7, HeightM: 2.63, OnWall: geom.WallB},
		},
		{
			name:     "the reference room's window",
			aperture: geom.Aperture{Kind: geom.WindowKind, WidthM: 1.82, HeightM: 1.2, OnWall: geom.WallB},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := geom.New(referenceRoom(), []geom.Aperture{c.aperture})
			if c.dimension == "" {
				if err != nil {
					t.Fatalf("aperture %+v must be accepted, got %v", c.aperture, err)
				}
				return
			}
			var fe *geom.ApertureFitError
			if !errors.As(err, &fe) {
				t.Fatalf("got %T (%v), want *geom.ApertureFitError", err, err)
			}
			if fe.Dimension != c.dimension {
				t.Errorf("error names dimension %q, want %q", fe.Dimension, c.dimension)
			}
			if math.Abs(fe.LimitM-c.limit) > 1e-9 {
				t.Errorf("error reports a limit of %v m, want %v m", fe.LimitM, c.limit)
			}
			if fe.Wall != c.aperture.OnWall {
				t.Errorf("error names wall %s, want %s", fe.Wall, c.aperture.OnWall)
			}
		})
	}
}

// The B1 goldens all rest on this fixture, so the new dimension check must not
// touch it: the door is 0.62 x 2.0 on a 3.0 m wall and the window 1.82 x 1.2 on
// a 2.7 m one, both inside the room's 2.63 m height.
func TestTheReferenceRoomsAperturesStillFit(t *testing.T) {
	if _, err := geom.New(referenceRoom(), referenceApertures()); err != nil {
		t.Fatalf("the PRD reference room is no longer constructible: %v", err)
	}
}

func TestApertureRejectsNonPositiveSize(t *testing.T) {
	for _, bad := range []geom.Aperture{
		{Kind: geom.DoorKind, WidthM: 0, HeightM: 2, OnWall: geom.WallA},
		{Kind: geom.DoorKind, WidthM: 1, HeightM: -2, OnWall: geom.WallA},
	} {
		if _, err := geom.New(referenceRoom(), []geom.Aperture{bad}); err == nil {
			t.Errorf("aperture %+v must be rejected", bad)
		}
	}
}

func TestApertureRejectsUnknownWall(t *testing.T) {
	_, err := geom.New(referenceRoom(), []geom.Aperture{
		{Kind: geom.DoorKind, WidthM: 0.62, HeightM: 2, OnWall: geom.SurfaceID("WALL_Z")},
	})
	if err == nil {
		t.Fatal("an aperture on an unknown wall must be rejected")
	}
}

func TestApertureRejectsUnknownKind(t *testing.T) {
	// Kind decides which default absorption the opening gets (ADR 0008), so an
	// unset kind cannot be silently defaulted.
	_, err := geom.New(referenceRoom(), []geom.Aperture{
		{WidthM: 0.62, HeightM: 2, OnWall: geom.WallA},
	})
	if err == nil {
		t.Fatal("an aperture with no kind must be rejected, not defaulted")
	}
}

// --- Surfaces --------------------------------------------------------------

func TestSurfacesSubtractAperturesFromTheirOwnWall(t *testing.T) {
	g := referenceGeometry(t)
	want := map[geom.SurfaceID]float64{
		geom.Floor:   8.1,
		geom.Ceiling: 8.1,
		geom.WallA:   3.0*2.63 - 0.62*2.0, // door removed
		geom.WallB:   2.7*2.63 - 1.82*1.2, // window removed
		geom.WallC:   3.0 * 2.63,          // untouched
		geom.WallD:   2.7 * 2.63,          // untouched
		geom.Door:    0.62 * 2.0,
		geom.Window:  1.82 * 1.2,
	}
	for id, w := range want {
		got, ok := g.SurfaceArea(id)
		if !ok {
			t.Errorf("surface %s missing from geometry", id)
			continue
		}
		if math.Abs(got-w) > 1e-9 {
			t.Errorf("area(%s) = %v, want %v", id, got, w)
		}
	}
}

func TestSurfacesAreReturnedInStableOrder(t *testing.T) {
	g := referenceGeometry(t)
	first := g.Surfaces()
	second := g.Surfaces()
	if len(first) != len(second) {
		t.Fatalf("unstable length: %d vs %d", len(first), len(second))
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("Surfaces() is not deterministic at index %d: %+v vs %+v", i, first[i], second[i])
		}
	}
}

func TestSurfacesSliceIsNotAliasedToInternalState(t *testing.T) {
	g := referenceGeometry(t)
	s := g.Surfaces()
	s[0].AreaM2 = -999
	if again := g.Surfaces(); again[0].AreaM2 == -999 {
		t.Fatal("Surfaces() hands out the internal slice; a caller can corrupt the geometry")
	}
}

func TestGeometryOmitsApertureSurfacesThatDoNotExist(t *testing.T) {
	g, err := geom.New(referenceRoom(), nil)
	if err != nil {
		t.Fatalf("geometry with no apertures: %v", err)
	}
	if _, ok := g.SurfaceArea(geom.Door); ok {
		t.Error("a room with no door must not expose a DOOR surface")
	}
	if _, ok := g.SurfaceArea(geom.Window); ok {
		t.Error("a room with no window must not expose a WINDOW surface")
	}
	// Total area must then be the plain enclosure.
	want := 2*8.1 + 29.982
	if math.Abs(g.TotalArea()-want) > 1e-9 {
		t.Errorf("TotalArea() = %v, want %v", g.TotalArea(), want)
	}
}

func TestMultipleAperturesOfTheSameKindAggregate(t *testing.T) {
	g, err := geom.New(referenceRoom(), []geom.Aperture{
		{Kind: geom.WindowKind, WidthM: 1.0, HeightM: 1.0, OnWall: geom.WallB},
		{Kind: geom.WindowKind, WidthM: 0.5, HeightM: 1.0, OnWall: geom.WallD},
	})
	if err != nil {
		t.Fatalf("two windows: %v", err)
	}
	got, _ := g.SurfaceArea(geom.Window)
	if want := 1.5; math.Abs(got-want) > 1e-9 {
		t.Fatalf("aggregated WINDOW area = %v, want %v", got, want)
	}
}

// TotalArea must equal the true enclosing area: apertures are relocated out of
// their wall, never added on top of it.
func TestTotalAreaIsConserved(t *testing.T) {
	g := referenceGeometry(t)
	bare := 2*8.1 + 29.982
	if math.Abs(g.TotalArea()-bare) > 1e-9 {
		t.Fatalf("TotalArea() = %v, want %v: apertures must move area, not create it", g.TotalArea(), bare)
	}
	sum := 0.0
	for _, s := range g.Surfaces() {
		sum += s.AreaM2
	}
	if math.Abs(sum-g.TotalArea()) > 1e-9 {
		t.Fatalf("sum of surfaces %v != TotalArea() %v", sum, g.TotalArea())
	}
}

func TestGeometryVolumeMatchesRoom(t *testing.T) {
	g := referenceGeometry(t)
	if g.Volume() != referenceRoom().Volume() {
		t.Fatalf("Geometry.Volume() = %v, want %v", g.Volume(), referenceRoom().Volume())
	}
}

// --- B1 golden check -------------------------------------------------------

// PRD B1: V=21.303, S_total~=46.18, floor=ceiling=8.10, net_walls~=26.56,
// tolerance +/-0.5%.
func TestGoldenB1ReferenceRoomGeometry(t *testing.T) {
	var want struct {
		Name      string  `json:"name"`
		Lx        float64 `json:"lx"`
		Ly        float64 `json:"ly"`
		Lz        float64 `json:"lz"`
		VolumeM3  float64 `json:"volumeM3"`
		TotalArea float64 `json:"totalAreaM2"`
		FloorArea float64 `json:"floorAreaM2"`
		NetWalls  float64 `json:"netWallAreaM2"`
		DoorArea  float64 `json:"doorAreaM2"`
		WindowAre float64 `json:"windowAreaM2"`
	}
	golden.Load(t, "reference_room_geometry.json", &want)

	g := referenceGeometry(t)
	tol := golden.RelPct(0.5)

	if err := tol.Check(want.VolumeM3, g.Volume()); err != nil {
		t.Errorf("volume: %v", err)
	}
	if err := tol.Check(want.TotalArea, g.TotalArea()); err != nil {
		t.Errorf("total area: %v", err)
	}
	floor, _ := g.SurfaceArea(geom.Floor)
	if err := tol.Check(want.FloorArea, floor); err != nil {
		t.Errorf("floor area: %v", err)
	}
	if err := tol.Check(want.NetWalls, g.NetWallArea()); err != nil {
		t.Errorf("net wall area: %v", err)
	}
	door, _ := g.SurfaceArea(geom.Door)
	if err := tol.Check(want.DoorArea, door); err != nil {
		t.Errorf("door area: %v", err)
	}
	win, _ := g.SurfaceArea(geom.Window)
	if err := tol.Check(want.WindowAre, win); err != nil {
		t.Errorf("window area: %v", err)
	}
}
