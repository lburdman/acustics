package reference

import (
	"math"
	"reflect"
	"testing"

	"github.com/mburdman/acustics/internal/geom"
)

func TestRoomIsThePRDReferenceRoom(t *testing.T) {
	r := Room()
	for _, c := range []struct {
		name      string
		got, want float64
	}{
		{"Lx", r.Lx, 3.0},
		{"Ly", r.Ly, 2.7},
		{"Lz", r.Lz, 2.63},
	} {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
}

func TestAperturesAreTheDoorAndTheWindow(t *testing.T) {
	want := []geom.Aperture{
		{Kind: geom.DoorKind, WidthM: 0.62, HeightM: 2.0, OnWall: geom.WallA},
		{Kind: geom.WindowKind, WidthM: 1.82, HeightM: 1.2, OnWall: geom.WallB},
	}
	if got := Apertures(); !reflect.DeepEqual(got, want) {
		t.Errorf("Apertures() = %+v, want %+v", got, want)
	}
}

func TestAperturesReturnsAFreshSliceEachCall(t *testing.T) {
	a := Apertures()
	a[0].WidthM = 99
	if got := Apertures()[0].WidthM; got != 0.62 {
		t.Errorf("mutating a returned slice leaked into the fixture: door width %v", got)
	}
}

func TestGeometryIsConsistentWithRoomAndApertures(t *testing.T) {
	g := Geometry() // must not panic

	if got, want := g.Room(), Room(); !reflect.DeepEqual(got, want) {
		t.Errorf("Geometry().Room() = %+v, want %+v", got, want)
	}
	if got, want := g.Apertures(), Apertures(); !reflect.DeepEqual(got, want) {
		t.Errorf("Geometry().Apertures() = %+v, want %+v", got, want)
	}
	if got, want := g.Volume(), 3.0*2.7*2.63; math.Abs(got-want) > 1e-12 {
		t.Errorf("Volume() = %v, want %v", got, want)
	}

	// Net areas: the door comes off wall A, the window off wall B.
	r := Room()
	for _, c := range []struct {
		id   geom.SurfaceID
		want float64
	}{
		{geom.Floor, r.Lx * r.Ly},
		{geom.Ceiling, r.Lx * r.Ly},
		{geom.WallA, r.Lx*r.Lz - 0.62*2.0},
		{geom.WallB, r.Ly*r.Lz - 1.82*1.2},
		{geom.WallC, r.Lx * r.Lz},
		{geom.WallD, r.Ly * r.Lz},
		{geom.Door, 0.62 * 2.0},
		{geom.Window, 1.82 * 1.2},
	} {
		got, ok := g.SurfaceArea(c.id)
		if !ok {
			t.Errorf("SurfaceArea(%s) not found", c.id)
			continue
		}
		if math.Abs(got-c.want) > 1e-9 {
			t.Errorf("SurfaceArea(%s) = %v, want %v", c.id, got, c.want)
		}
	}
}

func TestGeometryCanBeCalledRepeatedly(t *testing.T) {
	a, b := Geometry(), Geometry()
	if a.Volume() != b.Volume() || a.TotalArea() != b.TotalArea() {
		t.Error("two Geometry() calls disagree")
	}
}

// The fixture exists to put the Y and Z axial modes close together; that is a
// property of the dimensions, so pin it independently of the exact values.
func TestYAndZDimensionsAreWithinThreePercent(t *testing.T) {
	r := Room()
	diff := math.Abs(r.Ly-r.Lz) / math.Max(r.Ly, r.Lz)
	if diff > 0.03 {
		t.Errorf("Ly=%v and Lz=%v differ by %.2f%%, want within ~3%%", r.Ly, r.Lz, diff*100)
	}
	if diff == 0 {
		t.Error("Ly and Lz are identical; the fixture needs them close but distinct")
	}
}
