package geom_test

import (
	"errors"
	"math"
	"testing"

	"github.com/mburdman/acustics/internal/geom"
)

// The frame is a convention, so the test is a transcription of it. Walls A and C
// span Lx and face each other across Ly; walls B and D span Ly. Which of each
// pair sits at the low end of its axis had never been written down, because
// nothing needed it until a rectangle on a surface had to become a rectangle in
// the room.
func TestEachSurfaceKnowsWhichAxesItSpans(t *testing.T) {
	r := geom.Room{Lx: 3.0, Ly: 2.7, Lz: 2.63}
	cases := []struct {
		surface        geom.SurfaceID
		normal         geom.Axis
		atFarEnd       bool
		u, v           geom.Axis
		uSpan, vSpan   float64
		wantAreaM2     float64
		wantAreaReason string
	}{
		{geom.Floor, geom.AxisZ, false, geom.AxisX, geom.AxisY, 3.0, 2.7, 8.1, "Lx*Ly"},
		{geom.Ceiling, geom.AxisZ, true, geom.AxisX, geom.AxisY, 3.0, 2.7, 8.1, "Lx*Ly"},
		{geom.WallA, geom.AxisY, false, geom.AxisX, geom.AxisZ, 3.0, 2.63, 7.89, "Lx*Lz"},
		{geom.WallC, geom.AxisY, true, geom.AxisX, geom.AxisZ, 3.0, 2.63, 7.89, "Lx*Lz"},
		{geom.WallB, geom.AxisX, false, geom.AxisY, geom.AxisZ, 2.7, 2.63, 7.101, "Ly*Lz"},
		{geom.WallD, geom.AxisX, true, geom.AxisY, geom.AxisZ, 2.7, 2.63, 7.101, "Ly*Lz"},
	}
	for _, tc := range cases {
		t.Run(string(tc.surface), func(t *testing.T) {
			f, err := r.Frame(tc.surface)
			if err != nil {
				t.Fatalf("Frame(%s): %v", tc.surface, err)
			}
			if f.Normal != tc.normal || f.AtFarEnd != tc.atFarEnd {
				t.Errorf("faces %v at far end %v, want %v / %v", f.Normal, f.AtFarEnd, tc.normal, tc.atFarEnd)
			}
			if f.U != tc.u || f.V != tc.v {
				t.Errorf("u,v = %v,%v, want %v,%v", f.U, f.V, tc.u, tc.v)
			}
			if f.USpanM != tc.uSpan || f.VSpanM != tc.vSpan {
				t.Errorf("spans = %v x %v, want %v x %v", f.USpanM, f.VSpanM, tc.uSpan, tc.vSpan)
			}
			if math.Abs(f.AreaM2()-tc.wantAreaM2) > 1e-12 {
				t.Errorf("AreaM2 = %v, want %v (%s)", f.AreaM2(), tc.wantAreaM2, tc.wantAreaReason)
			}
		})
	}
}

// The six frames must tile the box: the gross area of the six faces is the
// room's enclosing area, which is the same invariant internal/geom is built
// around one level up. This is what makes "spread over the surface" add up to
// "spread over the room".
func TestTheSixFramesCoverTheWholeBox(t *testing.T) {
	r := geom.Room{Lx: 4.2, Ly: 3.1, Lz: 2.55}
	sum := 0.0
	for _, id := range []geom.SurfaceID{
		geom.Floor, geom.Ceiling, geom.WallA, geom.WallB, geom.WallC, geom.WallD,
	} {
		f, err := r.Frame(id)
		if err != nil {
			t.Fatal(err)
		}
		sum += f.AreaM2()
	}
	want := 2 * (r.Lx*r.Ly + r.Ly*r.Lz + r.Lz*r.Lx)
	if math.Abs(sum-want) > 1e-12 {
		t.Errorf("the six faces total %v m2, the box is %v m2", sum, want)
	}
}

// An opening has no frame, and that is the point rather than an omission: its
// area was relocated out of a wall, and one DOOR surface can aggregate doors on
// several walls, so "the rectangle of the door surface" names nothing.
func TestOpeningsHaveNoFrameOfTheirOwn(t *testing.T) {
	r := geom.Room{Lx: 3, Ly: 3, Lz: 3}
	for _, id := range []geom.SurfaceID{geom.Door, geom.Window, "WALL_E", ""} {
		if _, err := r.Frame(id); err == nil {
			t.Errorf("Frame(%q) returned a frame", id)
		} else {
			var se *geom.SurfaceError
			if !errors.As(err, &se) {
				t.Errorf("Frame(%q) returned %T, want *geom.SurfaceError", id, err)
			}
		}
	}
}

func TestRectValidity(t *testing.T) {
	cases := []struct {
		name string
		rect geom.Rect
		want bool
	}{
		{"a plain rectangle", geom.Rect{OffsetM: 0.5, SillM: 1, WidthM: 0.6, HeightM: 1.2}, true},
		{"flush into the origin corner", geom.Rect{WidthM: 0.6, HeightM: 1.2}, true},
		{"no width", geom.Rect{WidthM: 0, HeightM: 1.2}, false},
		{"no height", geom.Rect{WidthM: 0.6, HeightM: 0}, false},
		{"negative width", geom.Rect{WidthM: -0.6, HeightM: 1.2}, false},
		{"a negative offset", geom.Rect{OffsetM: -0.1, WidthM: 0.6, HeightM: 1.2}, false},
		{"a negative sill", geom.Rect{SillM: -0.1, WidthM: 0.6, HeightM: 1.2}, false},
		{"a NaN offset", geom.Rect{OffsetM: math.NaN(), WidthM: 0.6, HeightM: 1.2}, false},
		{"an infinite height", geom.Rect{WidthM: 0.6, HeightM: math.Inf(1)}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.rect.Valid(); got != tc.want {
				t.Errorf("Valid() = %v, want %v", got, tc.want)
			}
		})
	}
}

// Containment carries the same nanometre of slack aperture offsets do, and for
// the same reason: a caller who computes "flush with the far edge" as
// span - width in float64 lands a few ulps either side of it.
func TestFrameContainmentToleratesFloatNoiseAndNothingElse(t *testing.T) {
	r := geom.Room{Lx: 3.0, Ly: 2.7, Lz: 2.63}
	floor, err := r.Frame(geom.Floor)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		rect geom.Rect
		want bool
	}{
		{"well inside", geom.Rect{OffsetM: 0.5, SillM: 0.5, WidthM: 1, HeightM: 1}, true},
		{"the whole floor", geom.Rect{WidthM: 3.0, HeightM: 2.7}, true},
		{"flush with the far edge", geom.Rect{OffsetM: 3.0 - 0.6, WidthM: 0.6, HeightM: 0.4}, true},
		{"half a nanometre over the far edge", geom.Rect{OffsetM: 2.4 + 5e-10, WidthM: 0.6, HeightM: 0.4}, true},
		{"a micrometre over the far edge", geom.Rect{OffsetM: 2.4 + 1e-6, WidthM: 0.6, HeightM: 0.4}, false},
		{"a metre over the far edge", geom.Rect{OffsetM: 3.0, WidthM: 0.6, HeightM: 0.4}, false},
		{"over the v edge", geom.Rect{WidthM: 0.6, HeightM: 2.8}, false},
		{"a degenerate rectangle is never contained", geom.Rect{WidthM: 0, HeightM: 0.4}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := floor.Contains(tc.rect); got != tc.want {
				t.Errorf("Contains(%+v) = %v, want %v", tc.rect, got, tc.want)
			}
		})
	}
}

func TestRectAreaIsWidthTimesHeight(t *testing.T) {
	r := geom.Rect{OffsetM: 1.4, SillM: 0.2, WidthM: 0.62, HeightM: 2.0}
	if got := r.AreaM2(); math.Abs(got-1.24) > 1e-12 {
		t.Errorf("AreaM2 = %v, want 1.24", got)
	}
}
